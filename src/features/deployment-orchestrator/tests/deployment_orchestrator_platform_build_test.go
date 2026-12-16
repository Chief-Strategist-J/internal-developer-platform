/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR PLATFORM BUILD TESTS (V.3, DO-BUILD-SERVER-DISABLED, DO-BUILD-MODE-PREMIUM, DO-BUILD-SOURCE)

 1. Role:
    - Verifies admission rules, the server and ci stage timelines, metering payload privacy, two-tenant isolation and failure cleanup using in-memory fakes.
 2. Invariants:
    - Written but not run in the authoring session (builds were frozen by the owner); zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	pbCommit   = "0123456789abcdef0123456789abcdef01234567"
	pbRegistry = "registry.example/"
	pbDigest   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	pbAuthor   = "Jane Doe"
	pbMessage  = "secret commit subject"
)

func pbRequest(tenant, mode string) contracts.DeployRequest {
	return contracts.DeployRequest{
		TenantID: tenant, ServiceName: "demo-app", Environment: "staging", BuildMode: mode,
		RepositoryID: "repo-1", CommitSHA: pbCommit, DockerfilePath: "Dockerfile", ContextDir: ".", Ref: "main",
	}
}

func TestDOBuildServerDisabledByDefaultDO_BUILD_SERVER_DISABLED(t *testing.T) {
	_, err := rules.NormalizeAndValidate(pbRequest("tenant-a", contracts.BuildModeServer))
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.RuleID != contracts.RuleBuildServerOff {
		t.Fatalf("err = %v, want %s", err, contracts.RuleBuildServerOff)
	}
}

func TestDOBuildModesAdmissionDO_BUILD_MODE(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		policy rules.BuildPolicy
		rule   string
	}{
		{"server on", contracts.BuildModeServer, rules.BuildPolicy{ServerEnabled: true}, ""},
		{"server off", contracts.BuildModeServer, rules.BuildPolicy{CIAllowed: true}, contracts.RuleBuildServerOff},
		{"ci entitled", contracts.BuildModeCI, rules.BuildPolicy{CIAllowed: true}, ""},
		{"ci denied", contracts.BuildModeCI, rules.BuildPolicy{ServerEnabled: true}, contracts.RuleBuildModePremium},
	}
	for _, tc := range cases {
		_, err := rules.NormalizeAndValidateWith(pbRequest("tenant-a", tc.mode), tc.policy)
		if tc.rule == "" && err != nil {
			t.Fatalf("%s: unexpected %v", tc.name, err)
		}
		if tc.rule != "" {
			appErr, ok := sharedErrors.AsApplicationError(err)
			if !ok || appErr.RuleID != tc.rule {
				t.Fatalf("%s: err = %v want %s", tc.name, err, tc.rule)
			}
		}
	}
}

func TestDOBuildSourceRequiredFieldsDO_BUILD_SOURCE(t *testing.T) {
	policy := rules.BuildPolicy{ServerEnabled: true, CIAllowed: true}
	mutations := map[string]func(*contracts.DeployRequest){
		"short sha":  func(r *contracts.DeployRequest) { r.CommitSHA = "abc123" },
		"no repo":    func(r *contracts.DeployRequest) { r.RepositoryID = "" },
		"no context": func(r *contracts.DeployRequest) { r.ContextDir = "" },
		"no file":    func(r *contracts.DeployRequest) { r.DockerfilePath = "" },
		"bad target": func(r *contracts.DeployRequest) { r.BuildTarget = "-x" },
	}
	for name, mutate := range mutations {
		req := pbRequest("tenant-a", contracts.BuildModeServer)
		mutate(&req)
		if _, err := rules.NormalizeAndValidateWith(req, policy); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
	local := pbRequest("tenant-a", contracts.BuildModeLocal)
	if _, err := rules.NormalizeAndValidateWith(local, policy); err == nil {
		t.Fatalf("local without digest must still be rejected")
	}
}

type fakeBuilder struct {
	steps      []string
	failBuild  bool
	cleaned    []string
	droppedImg bool
}

func (f *fakeBuilder) FetchSource(context.Context, contracts.BuildInput) (string, error) {
	f.steps = append(f.steps, "fetch")
	return "work-dir", nil
}

func (f *fakeBuilder) Build(context.Context, contracts.BuildInput, string) (contracts.BuiltImage, string, error) {
	f.steps = append(f.steps, "build")
	if f.failBuild {
		return contracts.BuiltImage{Repository: "r:t"}, "docker said no", errors.New("exit 1")
	}
	return contracts.BuiltImage{Repository: "r:t", Digest: pbDigest}, "ok", nil
}

func (f *fakeBuilder) Import(context.Context, contracts.BuiltImage) error {
	f.steps = append(f.steps, "import")
	return nil
}

func (f *fakeBuilder) Cleanup(_ context.Context, dir string, _ contracts.BuiltImage, drop bool) {
	f.cleaned = append(f.cleaned, dir)
	f.droppedImg = drop
}

type pbGates struct{}

func (pbGates) RunPreDeployGates(context.Context, string, contracts.DeployRequest) ([]contracts.StageResult, string, error) {
	return nil, "", nil
}

type pbRollout struct{ digests []string }

func (r *pbRollout) ProvisionAndDeploy(_ context.Context, req contracts.DeployRequest) (string, error) {
	r.digests = append(r.digests, req.ImageDigest)
	return "http://svc", nil
}

func pbService(b *fakeBuilder, ro *pbRollout) (*service.DeploymentOrchestratorService, *adapters.MemoryOrchestratorRepository) {
	repo := adapters.NewMemoryOrchestratorRepository()
	svc := service.NewDeploymentOrchestratorService(repo, pbGates{}, nil, ro)
	svc.WithBuild(b, nil, nil, pbGate{admit: true}, service.BuildSettings{
		ServerEnabled: true, BatchSize: 4, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour,
	})
	return svc, repo
}

type pbGate struct{ admit bool }

func (g pbGate) Assess(context.Context, string, contracts.BuiltImage) (bool, string, error) {
	return g.admit, "clean", nil
}

func TestDOBuildServerStageTimelineAndMeteringDO_BUILD_SERVER(t *testing.T) {
	builder, rollout := &fakeBuilder{}, &pbRollout{}
	svc, repo := pbService(builder, rollout)
	run, err := svc.StartDeployment(context.Background(), pbRequest("tenant-a", contracts.BuildModeServer))
	if err != nil || run.Status != contracts.RunStatusPending || run.ImageDigest != "" {
		t.Fatalf("start: run=%+v err=%v", run, err)
	}
	stored, _ := repo.GetRunByID(context.Background(), "tenant-a", run.ID)
	stored.CommitAuthor, stored.CommitMessage = pbAuthor, pbMessage
	if updErr := repo.UpdateRun(context.Background(), *stored); updErr != nil {
		t.Fatalf("seed commit metadata: %v", updErr)
	}
	if n, perr := svc.ProcessPendingBuilds(context.Background()); perr != nil || n != 1 {
		t.Fatalf("process: n=%d err=%v", n, perr)
	}
	got, _ := repo.GetRunByID(context.Background(), "tenant-a", run.ID)
	assertStages(t, got.Stages, contracts.StageSourceFetch, contracts.StageBuild, contracts.StageImageImport, contracts.StageImageGate)
	if got.ImageDigest != pbDigest || len(rollout.digests) != 1 || rollout.digests[0] != pbDigest {
		t.Fatalf("digest not carried into deploy: %+v %v", got, rollout.digests)
	}
	assertMeteringHasNoPersonalData(t, repo, "tenant-a", run.ID, contracts.BuildOutcomeSucceeded)
}

func assertStages(t *testing.T, got []contracts.StageResult, want ...string) {
	t.Helper()
	for i, name := range want {
		if i >= len(got) || got[i].Stage != name || got[i].Status != contracts.StageStatusPassed {
			t.Fatalf("stage %d = %+v, want passed %s", i, got, name)
		}
	}
}

func assertMeteringHasNoPersonalData(t *testing.T, repo *adapters.MemoryOrchestratorRepository, tenant, runID, outcome string) {
	t.Helper()
	events, _ := repo.ListOutboxEvents(context.Background(), tenant)
	for _, ev := range events {
		if ev.EventType != contracts.EventBuildCompleted {
			continue
		}
		raw := string(ev.PayloadJSON)
		var p contracts.BuildMeteringPayload
		if err := json.Unmarshal(ev.PayloadJSON, &p); err != nil || p.RunID != runID || p.Outcome != outcome || p.TenantID != tenant {
			t.Fatalf("payload = %s err = %v", raw, err)
		}
		if strings.Contains(raw, pbAuthor) || strings.Contains(raw, pbMessage) {
			t.Fatalf("metering payload leaks personal data: %s", raw)
		}
		return
	}
	t.Fatalf("no %s event for %s", contracts.EventBuildCompleted, runID)
}

func TestDOBuildFailureCleansUpAndFailsRunDO_BUILD_CLEANUP(t *testing.T) {
	builder, rollout := &fakeBuilder{failBuild: true}, &pbRollout{}
	svc, repo := pbService(builder, rollout)
	run, _ := svc.StartDeployment(context.Background(), pbRequest("tenant-a", contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	got, _ := repo.GetRunByID(context.Background(), "tenant-a", run.ID)
	if got.Status != contracts.RunStatusFailed || got.FailureReason == "" || len(rollout.digests) != 0 {
		t.Fatalf("run = %+v", got)
	}
	if len(builder.cleaned) != 1 || builder.cleaned[0] != "work-dir" || !builder.droppedImg {
		t.Fatalf("cleanup = %+v", builder)
	}
	last := got.Stages[len(got.Stages)-1]
	if last.Stage != contracts.StageBuild || last.Status != contracts.StageStatusFailed || len(last.Message) > contracts.MaxStageMessageLen {
		t.Fatalf("failed stage = %+v", last)
	}
}

func TestDOBuildTwoTenantsAreIsolatedDO_BUILD_TENANT(t *testing.T) {
	builder, rollout := &fakeBuilder{}, &pbRollout{}
	svc, repo := pbService(builder, rollout)
	a, _ := svc.StartDeployment(context.Background(), pbRequest("tenant-a", contracts.BuildModeServer))
	b, _ := svc.StartDeployment(context.Background(), pbRequest("tenant-b", contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	if got, _ := repo.GetRunByID(context.Background(), "tenant-b", a.ID); got != nil {
		t.Fatalf("tenant-b can read tenant-a run")
	}
	if got, _ := repo.GetRunByID(context.Background(), "tenant-a", b.ID); got != nil {
		t.Fatalf("tenant-a can read tenant-b run")
	}
	assertMeteringHasNoPersonalData(t, repo, "tenant-a", a.ID, contracts.BuildOutcomeSucceeded)
	assertMeteringHasNoPersonalData(t, repo, "tenant-b", b.ID, contracts.BuildOutcomeSucceeded)
}

func TestDOBuildClaimIsExclusiveDO_BUILD_CLAIM(t *testing.T) {
	repo := adapters.NewMemoryOrchestratorRepository()
	run := contracts.DeploymentRun{ID: "drun_x", TenantID: "tenant-a", BuildMode: contracts.BuildModeServer, Status: contracts.RunStatusPending}
	_ = repo.SaveRun(context.Background(), run)
	now := time.Now().UTC()
	first, _ := repo.ClaimBuild(context.Background(), "tenant-a", "drun_x", now, now.Add(-time.Hour))
	second, _ := repo.ClaimBuild(context.Background(), "tenant-a", "drun_x", now, now.Add(-time.Hour))
	if !first || second {
		t.Fatalf("claims = %v %v", first, second)
	}
}
