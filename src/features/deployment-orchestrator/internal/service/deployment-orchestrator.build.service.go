/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR PLATFORM BUILD SERVICE (V.3 role 07, O-30, SV-17)

 1. Role:
    - Admits server and ci builds, queues them durably on the run, and advances them stage by stage from a lifecycle worker before handing the produced digest to the existing deploy flow.
 2. Invariants:
    - Build state lives on the run row (stages, claim lease, request snapshot); crash recovery re-claims after the lease and repeats only unfinished stages.
    - Every terminal build outcome is written with its deployment.build.completed outbox event in one transaction, idempotent by run id.
    - Zero raw goroutines in the service layer (G-11); zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type BuildSettings struct {
	ServerEnabled     bool
	CIAllowed         bool
	AllowedRegistries []string
	BatchSize         int
	ClaimLease        time.Duration
	CIPollInterval    time.Duration
	StageTimeout      time.Duration
	TotalDeadline     time.Duration
}

type buildDeps struct {
	builder  ports.ImageBuilderPort
	ci       ports.CIBuildPort
	entitle  ports.BuildEntitlementPort
	gate     ports.ImageGatePort
	settings BuildSettings
}

func (s *DeploymentOrchestratorService) WithBuild(builder ports.ImageBuilderPort, ci ports.CIBuildPort, entitle ports.BuildEntitlementPort, gate ports.ImageGatePort, settings BuildSettings) *DeploymentOrchestratorService {
	s.build = buildDeps{builder: builder, ci: ci, entitle: entitle, gate: gate, settings: settings}
	return s
}

func (s *DeploymentOrchestratorService) buildPolicy(ctx context.Context, tenantID, mode string) rules.BuildPolicy {
	policy := rules.BuildPolicy{ServerEnabled: s.build.settings.ServerEnabled && s.build.builder != nil}
	if mode == contracts.BuildModeCI && s.build.ci != nil && s.build.entitle != nil {
		allowed, err := s.build.entitle.Allow(ctx, tenantID, mode)
		policy.CIAllowed = err == nil && allowed && s.build.settings.CIAllowed
	}
	return policy
}

func (s *DeploymentOrchestratorService) prepareBuildRun(run *contracts.DeploymentRun, req contracts.DeployRequest) error {
	if !rules.IsPlatformBuilt(req.BuildMode) {
		return nil
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	run.BuildRequest = string(raw)
	run.BuildProvider = contracts.BuildProviderDocker
	first := contracts.StageSourceFetch
	if req.BuildMode == contracts.BuildModeCI {
		run.BuildProvider, first = contracts.BuildProviderGitHubActions, contracts.StageCIDispatch
	}
	run.Stages = append(run.Stages, contracts.StageResult{Stage: first, Status: contracts.StageStatusQueued, Message: contracts.MsgBuildQueued})
	return nil
}

func bound(msg string) string {
	if utf8.RuneCountInString(msg) <= contracts.MaxStageMessageLen {
		return msg
	}
	return string([]rune(msg)[:contracts.MaxStageMessageLen])
}

func putStage(run *contracts.DeploymentRun, res contracts.StageResult) {
	for i := range run.Stages {
		if run.Stages[i].Stage == res.Stage {
			run.Stages[i] = res
			return
		}
	}
	run.Stages = append(run.Stages, res)
}

func stageOf(run contracts.DeploymentRun, stage string) (contracts.StageResult, bool) {
	for _, st := range run.Stages {
		if st.Stage == stage {
			return st, true
		}
	}
	return contracts.StageResult{}, false
}

func stagePassed(run contracts.DeploymentRun, stage string) bool {
	st, ok := stageOf(run, stage)
	return ok && st.Status == contracts.StageStatusPassed
}

func (s *DeploymentOrchestratorService) markStage(ctx context.Context, run *contracts.DeploymentRun, stage string, msg string) {
	started := time.Now().UTC()
	if prev, ok := stageOf(*run, stage); ok && !prev.StartedAt.IsZero() {
		started = prev.StartedAt
	}
	putStage(run, contracts.StageResult{Stage: stage, Status: contracts.StageStatusRunning, Message: bound(msg), StartedAt: started})
	run.UpdatedAt = time.Now().UTC()
	_ = s.repo.UpdateRun(ctx, *run)
}

func (s *DeploymentOrchestratorService) runStage(ctx context.Context, run *contracts.DeploymentRun, stage string, fn func(context.Context) (string, error)) error {
	return instrument.Span(ctx, "deployment-orchestrator.build.stage", func(ctx context.Context) error {
		instrument.SetAttrs(ctx, attribute.String("tenant.id", run.TenantID), attribute.String("deployment.run_id", run.ID),
			attribute.String("build.mode", run.BuildMode), attribute.String("build.stage", stage))
		s.markStage(ctx, run, stage, "")
		started, _ := stageOf(*run, stage)
		begin := time.Now()
		sctx, cancel := context.WithTimeout(ctx, s.build.settings.StageTimeout)
		defer cancel()
		msg, err := fn(sctx)
		res := contracts.StageResult{Stage: stage, Status: contracts.StageStatusPassed, Message: bound(msg), StartedAt: started.StartedAt, FinishedAt: time.Now().UTC(), DurationMs: time.Since(begin).Milliseconds()}
		if err != nil {
			res.Status = contracts.StageStatusFailed
			res.Message = bound(strings.TrimSpace(msg + " " + err.Error()))
		}
		putStage(run, res)
		run.UpdatedAt = res.FinishedAt
		_ = s.repo.UpdateRun(context.WithoutCancel(ctx), *run)
		return err
	})
}

func (s *DeploymentOrchestratorService) ProcessPendingBuilds(ctx context.Context) (int, error) {
	queue, ok := s.repo.(ports.BuildQueuePort)
	if !ok || s.build.settings.BatchSize <= 0 {
		return 0, nil
	}
	now := time.Now().UTC()
	reclaim := now.Add(-s.build.settings.ClaimLease)
	runs, err := queue.ListRunsAwaitingBuild(ctx, reclaim, s.build.settings.BatchSize)
	if err != nil {
		return 0, err
	}
	advanced := 0
	var errs []error
	for _, run := range runs {
		claimed, claimErr := queue.ClaimBuild(ctx, run.TenantID, run.ID, now, reclaim)
		if claimErr != nil {
			errs = append(errs, claimErr)
			continue
		}
		if claimed {
			advanced++
			errs = append(errs, s.advanceBuild(ctx, queue, run))
		}
	}
	return advanced, errors.Join(errs...)
}

func (s *DeploymentOrchestratorService) advanceBuild(ctx context.Context, queue ports.BuildQueuePort, run contracts.DeploymentRun) error {
	req, err := requestFromRun(run)
	if err != nil {
		return s.finishBuild(ctx, queue, &run, err)
	}
	if run.BuildStartedAt.IsZero() {
		run.BuildStartedAt = time.Now().UTC()
	}
	if time.Since(run.CreatedAt) > s.build.settings.TotalDeadline {
		return s.finishBuild(ctx, queue, &run, errors.New(contracts.RuleBuildTimeout+": "+contracts.MsgBuildDeadline))
	}
	done, err := s.advanceByMode(ctx, &run)
	if err != nil {
		return s.finishBuild(ctx, queue, &run, err)
	}
	if !done {
		return s.releaseForPoll(ctx, queue, run)
	}
	if err := s.finishBuild(ctx, queue, &run, nil); err != nil {
		return err
	}
	return s.continueDeployment(ctx, run, req)
}

func (s *DeploymentOrchestratorService) advanceByMode(ctx context.Context, run *contracts.DeploymentRun) (bool, error) {
	if run.BuildMode == contracts.BuildModeCI {
		return s.advanceCI(ctx, run)
	}
	return true, s.buildOnServer(ctx, run)
}

func (s *DeploymentOrchestratorService) releaseForPoll(ctx context.Context, queue ports.BuildQueuePort, run contracts.DeploymentRun) error {
	releaser, ok := queue.(ports.BuildReleasePort)
	if !ok {
		return nil
	}
	earliest := time.Now().UTC().Add(-s.build.settings.ClaimLease + s.build.settings.CIPollInterval)
	return releaser.ReleaseBuild(ctx, run.TenantID, run.ID, earliest)
}

func requestFromRun(run contracts.DeploymentRun) (contracts.DeployRequest, error) {
	var req contracts.DeployRequest
	if err := json.Unmarshal([]byte(run.BuildRequest), &req); err != nil || req.TenantID != run.TenantID {
		return req, errors.New(contracts.RuleBuildFailed + ": " + contracts.MsgBuildRequest)
	}
	return req, nil
}

func buildInput(run contracts.DeploymentRun) contracts.BuildInput {
	return contracts.BuildInput{
		Ref: run.Ref, ServiceName: run.ServiceName, TenantID: run.TenantID, RunID: run.ID, RepositoryID: run.RepositoryID,
		CommitSHA: run.CommitSHA, Dockerfile: run.DockerfilePath, ContextDir: run.ContextDir, Target: run.BuildTarget,
	}
}

func (s *DeploymentOrchestratorService) finishBuild(ctx context.Context, queue ports.BuildQueuePort, run *contracts.DeploymentRun, cause error) error {
	now := time.Now().UTC()
	run.BuildFinishedAt, run.UpdatedAt = now, now
	if !run.BuildStartedAt.IsZero() {
		run.BuildDurationMs = now.Sub(run.BuildStartedAt).Milliseconds()
	}
	outcome := contracts.BuildOutcomeSucceeded
	if cause != nil {
		outcome = contracts.BuildOutcomeFailed
		_ = machines.Transition(run, contracts.RunStatusFailed)
		run.FailureReason = bound(cause.Error())
	}
	event, err := buildCompletedEvent(*run, outcome, now)
	if err != nil {
		return err
	}
	fctx, cancel := s.finalizeCtx(ctx)
	defer cancel()
	return queue.SaveBuildResult(fctx, *run, event)
}

func buildCompletedEvent(run contracts.DeploymentRun, outcome string, at time.Time) (contracts.OutboxEventRecord, error) {
	payload, err := json.Marshal(contracts.BuildMeteringPayload{
		TenantID: run.TenantID, RunID: run.ID, BuildMode: run.BuildMode,
		Provider: run.BuildProvider, DurationMs: run.BuildDurationMs, Outcome: outcome,
	})
	return contracts.OutboxEventRecord{
		ID: "ev_" + run.ID + "_build_completed", TenantID: run.TenantID, AggregateID: run.ID,
		EventType: contracts.EventBuildCompleted, SchemaVersion: contracts.EventBuildSchemaVersion,
		Visibility: contracts.EventVisibilityInternal, PayloadJSON: payload, OccurredAt: at,
	}, err
}

func (s *DeploymentOrchestratorService) continueDeployment(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest) error {
	defer s.invalidateInventory(ctx, run.TenantID)
	req.ImageRepository, req.ImageDigest = run.ImageRepository, run.ImageDigest
	var err error
	if s.engine != nil {
		_, err = s.executeViaProcessEngine(ctx, run, req)
		return err
	}
	_, err = s.executeDeploymentPipeline(ctx, run, req)
	return err
}
