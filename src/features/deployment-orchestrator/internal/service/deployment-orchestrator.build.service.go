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
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type BuildSettings struct {
	ServerEnabled         bool
	ServerExecutor        string
	CIAllowed             bool
	ImageRepositoryPrefix string
	KeepImages            bool
	AllowedRegistries     []string
	BatchSize             int
	ClaimLease            time.Duration
	CIPollInterval        time.Duration
	StageTimeout          time.Duration
	TotalDeadline         time.Duration
	RolloutPollInterval   time.Duration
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
	prefix, _ := s.effectiveImagePrefix(ctx, tenantID)
	policy := rules.BuildPolicy{ServerEnabled: s.build.settings.ServerEnabled && s.build.builder != nil && prefix != "", ProtectedNamespaces: s.appCfg.ProtectedNamespaces}
	if mode == contracts.BuildModeCI && s.build.ci != nil && s.build.entitle != nil {
		allowed, err := s.build.entitle.Allow(ctx, tenantID, mode)
		recovered(ctx, "build_entitlement_denied", err)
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
	runes := []rune(msg)
	return string(runes[len(runes)-contracts.MaxStageMessageLen:])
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

func (s *DeploymentOrchestratorService) saveProgress(ctx context.Context, run *contracts.DeploymentRun) error {
	queue, ok := s.repo.(ports.BuildQueuePort)
	if !ok {
		return s.repo.UpdateRun(ctx, *run)
	}
	renewed := time.Now().UTC().Truncate(time.Microsecond)
	if err := queue.SaveBuildProgress(ctx, *run, renewed); err != nil {
		return err
	}
	run.BuildClaimedAt = renewed
	return nil
}

func (s *DeploymentOrchestratorService) markStage(ctx context.Context, run *contracts.DeploymentRun, stage string, msg string) error {
	started := time.Now().UTC()
	if prev, ok := stageOf(*run, stage); ok && !prev.StartedAt.IsZero() {
		started = prev.StartedAt
	}
	putStage(run, contracts.StageResult{Stage: stage, Status: contracts.StageStatusRunning, Message: bound(msg), StartedAt: started})
	run.UpdatedAt = time.Now().UTC()
	return s.saveProgress(ctx, run)
}

func (s *DeploymentOrchestratorService) runStage(ctx context.Context, run *contracts.DeploymentRun, stage string, fn func(context.Context) (string, error)) error {
	return instrument.Span(ctx, "deployment-orchestrator.build.stage", func(ctx context.Context) error {
		instrument.SetAttrs(ctx, attribute.String("tenant.id", run.TenantID), attribute.String("deployment.run_id", run.ID),
			attribute.String("build.mode", run.BuildMode), attribute.String("build.stage", stage))
		if err := s.markStage(ctx, run, stage, ""); err != nil {
			return err
		}
		started, _ := stageOf(*run, stage)
		begin := time.Now()
		sctx, cancel := context.WithTimeout(ctx, s.build.settings.StageTimeout)
		defer cancel()
		msg, err := fn(sctx)
		res := contracts.StageResult{Stage: stage, Status: contracts.StageStatusPassed, Message: bound(msg), StartedAt: started.StartedAt, FinishedAt: time.Now().UTC(), DurationMs: time.Since(begin).Milliseconds()}
		if err != nil {
			failStage(&res, msg, err)
		}
		putStage(run, res)
		run.UpdatedAt = res.FinishedAt
		if saveErr := s.saveProgress(context.WithoutCancel(ctx), run); saveErr != nil {
			return saveErr
		}
		return err
	})
}

func failStage(res *contracts.StageResult, msg string, err error) {
	res.Status = contracts.StageStatusFailed
	res.Message = bound(strings.TrimSpace(msg + " " + err.Error()))
	var withReasons *contracts.ReasonsError
	if errors.As(err, &withReasons) {
		res.Reasons = withReasons.Reasons
	}
}

func (s *DeploymentOrchestratorService) ClaimPendingBuilds(ctx context.Context, limit int) ([]contracts.DeploymentRun, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.claim_pending_builds.service", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		queue, ok := s.repo.(ports.BuildQueuePort)
		if !ok || s.build.settings.BatchSize <= 0 || limit <= 0 {
			return nil, nil
		}
		reclaim := time.Now().UTC().Add(-s.build.settings.ClaimLease)
		runs, err := queue.ListRunsAwaitingBuild(ctx, reclaim, min(limit, s.build.settings.BatchSize))
		if err != nil {
			return nil, err
		}
		claimed := make([]contracts.DeploymentRun, 0, len(runs))
		var errs []error
		for _, run := range runs {
			at := time.Now().UTC().Truncate(time.Microsecond)
			won, claimErr := queue.ClaimBuild(ctx, run.TenantID, run.ID, at, reclaim)
			errs = append(errs, claimErr)
			if claimErr == nil && won {
				run.BuildClaimedAt = at
				claimed = append(claimed, run)
			}
		}
		return claimed, errors.Join(errs...)
	})
}

func (s *DeploymentOrchestratorService) ProcessPendingBuilds(ctx context.Context) (int, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.process_pending_builds.service", func(ctx context.Context) (int, error) {
		runs, err := s.ClaimPendingBuilds(ctx, s.build.settings.BatchSize)
		errs := []error{err}
		for _, run := range runs {
			errs = append(errs, s.AdvanceBuild(ctx, run))
		}
		return len(runs), errors.Join(errs...)
	})
}

func (s *DeploymentOrchestratorService) AdvanceBuild(ctx context.Context, run contracts.DeploymentRun) error {
	return instrument.Span(ctx, "deployment-orchestrator.advance_build.service", func(ctx context.Context) error {
		queue, ok := s.repo.(ports.BuildQueuePort)
		if !ok {
			return nil
		}
		return s.advanceBuild(ctx, queue, run)
	})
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
		return s.finishBuild(ctx, queue, &run, instrument.NewError(contracts.RuleBuildTimeout, contracts.MsgBuildStalled))
	}
	done, err := s.advanceWithinDeadline(ctx, &run)
	if err != nil {
		return s.handleBuildError(ctx, queue, &run, err)
	}
	if !done {
		return s.releaseForPoll(ctx, queue, run)
	}
	if err := s.finishBuild(ctx, queue, &run, nil); err != nil {
		return err
	}
	return s.continueDeployment(ctx, run, req)
}

func (s *DeploymentOrchestratorService) advanceWithinDeadline(ctx context.Context, run *contracts.DeploymentRun) (bool, error) {
	dctx, cancel := context.WithDeadline(ctx, run.CreatedAt.Add(s.build.settings.TotalDeadline))
	defer cancel()
	done, err := s.advanceByMode(dctx, run)
	if err != nil && ctx.Err() == nil && errors.Is(dctx.Err(), context.DeadlineExceeded) {
		err = instrument.NewError(contracts.RuleBuildTimeout, contracts.MsgBuildDeadline, err)
	}
	return done, err
}

func (s *DeploymentOrchestratorService) handleBuildError(ctx context.Context, queue ports.BuildQueuePort, run *contracts.DeploymentRun, cause error) error {
	switch {
	case errors.Is(cause, contracts.ErrBuildClaimLost):
		return cause
	case ctx.Err() != nil:
		return s.releaseTo(ctx, queue, *run, time.Now().UTC().Add(-s.build.settings.ClaimLease))
	case transientBuildError(run.BuildMode, cause):
		return s.releaseForPoll(ctx, queue, *run)
	}
	return s.finishBuild(ctx, queue, run, cause)
}

func transientBuildError(mode string, err error) bool {
	if errors.Is(err, contracts.ErrBuildTransient) {
		return true
	}
	var appErr *sharedErrors.ApplicationError
	if errors.As(err, &appErr) {
		return appErr.Retryable && mode == contracts.BuildModeCI
	}
	return mode == contracts.BuildModeCI && !strings.HasPrefix(err.Error(), contracts.RuleBuildPrefix)
}

func (s *DeploymentOrchestratorService) advanceByMode(ctx context.Context, run *contracts.DeploymentRun) (bool, error) {
	if run.BuildMode == contracts.BuildModeCI {
		return s.advanceCI(ctx, run)
	}
	return true, s.buildOnServer(ctx, run)
}

func (s *DeploymentOrchestratorService) releaseForPoll(ctx context.Context, queue ports.BuildQueuePort, run contracts.DeploymentRun) error {
	return s.releaseTo(ctx, queue, run, time.Now().UTC().Add(-s.build.settings.ClaimLease+s.build.settings.CIPollInterval))
}

func (s *DeploymentOrchestratorService) releaseTo(ctx context.Context, queue ports.BuildQueuePort, run contracts.DeploymentRun, earliest time.Time) error {
	releaser, ok := queue.(ports.BuildReleasePort)
	if !ok {
		return nil
	}
	rctx, cancel := s.finalizeCtx(ctx)
	defer cancel()
	return releaser.ReleaseBuild(rctx, run.TenantID, run.ID, run.BuildClaimedAt, earliest)
}

func requestFromRun(run contracts.DeploymentRun) (contracts.DeployRequest, error) {
	var req contracts.DeployRequest
	if err := json.Unmarshal([]byte(run.BuildRequest), &req); err != nil || req.TenantID != run.TenantID {
		return req, instrument.NewError(contracts.RuleBuildFailed, contracts.MsgBuildRequest, err)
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
		if err := transition(ctx, run, contracts.RunStatusFailed); err != nil {
			return err
		}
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
