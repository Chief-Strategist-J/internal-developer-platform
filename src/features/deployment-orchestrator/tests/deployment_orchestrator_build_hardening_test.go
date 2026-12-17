/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD HARDENING TESTS (V.3, DO-BUILD-IMAGE-GATE-OFF, DO-BUILD-ARTIFACT, DO-BUILD-CLAIM-LOST, DO-BUILD-TRANSIENT, DO-BUILD-PROVENANCE)

 1. Role:
    - Verifies the image gate fail-closed path, ci artifact binding, claim-conditional writes, shutdown release, transient retry, panic recovery, tenant round-robin and provenance rejection over the Postgres repository with test doubles for the builder, CI, gates and rollout.
 2. Invariants:
    - Written but not run in the authoring session; zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	hgPrefix  = "registry.example/idp"
	hgService = "demo-app"
)

type hgEntitle struct{}

func (hgEntitle) Allow(context.Context, string, string) (bool, error) { return true, nil }

type hgCI struct {
	image     contracts.BuiltImage
	readErr   error
	findErrs  int
	findCalls int
}

func (c *hgCI) Dispatch(context.Context, contracts.BuildInput) error { return nil }

func (c *hgCI) FindRun(context.Context, contracts.BuildInput) (contracts.CIRunRef, bool, error) {
	c.findCalls++
	if c.findCalls <= c.findErrs {
		return contracts.CIRunRef{}, false, errors.New("github unreachable")
	}
	return contracts.CIRunRef{RunID: "42", State: contracts.CIStateSucceeded}, true, nil
}

func (c *hgCI) ReadImage(context.Context, contracts.BuildInput, string) (contracts.BuiltImage, error) {
	return c.image, c.readErr
}

func hgCIService(t *testing.T, ci *hgCI, gate pbGate, rollout *pbRollout) (*service.DeploymentOrchestratorService, *doEnv) {
	t.Helper()
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, rollout)
	svc.WithBuild(nil, ci, hgEntitle{}, gate, service.BuildSettings{
		CIAllowed: true, ImageRepositoryPrefix: hgPrefix, AllowedRegistries: []string{hgPrefix},
		BatchSize: 4, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour,
	})
	return svc, env
}

func hgRunCI(t *testing.T, ci *hgCI, gate pbGate) (*contracts.DeploymentRun, *pbRollout) {
	t.Helper()
	rollout := &pbRollout{}
	svc, env := hgCIService(t, ci, gate, rollout)
	tenantA := env.tenant("a")
	run, err := svc.StartDeployment(context.Background(), pbRequest(tenantA, contracts.BuildModeCI))
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, perr := svc.ProcessPendingBuilds(context.Background()); perr != nil {
		t.Logf("process: %v", perr)
	}
	got, _ := env.repo.GetRunByID(context.Background(), tenantA, run.ID)
	return got, rollout
}

func TestDOBuildImageGateNilFailsClosedDO_BUILD_IMAGE_GATE_OFF(t *testing.T) {
	builder, rollout := &fakeBuilder{}, &pbRollout{}
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, rollout)
	svc.WithBuild(builder, nil, nil, nil, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	run, _ := svc.StartDeployment(context.Background(), pbRequest(env.tenant("a"), contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	got, _ := env.repo.GetRunByID(context.Background(), env.tenant("a"), run.ID)
	if got.Status != contracts.RunStatusFailed || !strings.Contains(got.FailureReason, contracts.RuleBuildGateOff) || len(rollout.digests) != 0 {
		t.Fatalf("run = %+v rollout = %v", got, rollout.digests)
	}
}

func TestDOBuildImageGateDenialBlocksDeployDO_BUILD_IMAGE_GATE(t *testing.T) {
	builder, rollout := &fakeBuilder{}, &pbRollout{}
	svc, env := pbService(t, builder, rollout)
	svc.WithBuild(builder, nil, nil, pbGate{admit: false}, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	run, _ := svc.StartDeployment(context.Background(), pbRequest(env.tenant("a"), contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	got, _ := env.repo.GetRunByID(context.Background(), env.tenant("a"), run.ID)
	if got.Status != contracts.RunStatusFailed || !strings.Contains(got.FailureReason, contracts.RuleBuildGate) || len(rollout.digests) != 0 {
		t.Fatalf("run = %+v rollout = %v", got, rollout.digests)
	}
}

func TestDOBuildCIArtifactRepositoryBindingDO_BUILD_ARTIFACT(t *testing.T) {
	cases := map[string]string{
		"another tenant service": hgPrefix + "/other-tenant-app",
		"prefix without slash":   "registry.example/idpevil/" + hgService,
		"wrong service":          hgPrefix + "/" + hgService + "-x",
		"tag":                    hgPrefix + "/" + hgService + ":latest",
		"digest in repository":   hgPrefix + "/" + hgService + "@sha256:abc",
		"parent segment":         hgPrefix + "/../" + hgService,
		"whitespace":             hgPrefix + "/" + hgService + " ",
		"bare prefix":            hgPrefix,
	}
	for name, repository := range cases {
		got, rollout := hgRunCI(t, &hgCI{image: contracts.BuiltImage{Repository: repository, Digest: pbDigest}}, pbGate{admit: true})
		if got.Status != contracts.RunStatusFailed || !strings.Contains(got.FailureReason, contracts.RuleBuildArtifact) || len(rollout.digests) != 0 {
			t.Fatalf("%s: run = %+v rollout = %v", name, got, rollout.digests)
		}
	}
	good, rollout := hgRunCI(t, &hgCI{image: contracts.BuiltImage{Repository: hgPrefix + "/" + hgService, Digest: pbDigest}}, pbGate{admit: true})
	if good.Status == contracts.RunStatusFailed || len(rollout.digests) != 1 {
		t.Fatalf("exact repository rejected: %+v", good)
	}
}

func TestDOBuildRepositoryRulesDO_BUILD_ARTIFACT(t *testing.T) {
	if rules.RepositoryWithin("r/idpevil/x", "r/idp") || !rules.RepositoryWithin("r/idp/x", "r/idp") || !rules.RepositoryWithin("r/idp/x", "r/idp/") || rules.RepositoryWithin("r/idp", "r/idp") {
		t.Fatalf("repository boundary check wrong")
	}
	for _, bad := range []string{"", "r/x:tag", "r/x@sha256:1", "r/../x", "r/x y", "r/x\n", "r/"} {
		if rules.ValidImageRepository(bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if !rules.ValidImageRepository("registry:5000/idp/x") {
		t.Fatalf("registry port rejected")
	}
}

type hgBlockingBuilder struct {
	fakeBuilder
	cancel context.CancelFunc
}

func (b *hgBlockingBuilder) Build(ctx context.Context, _ contracts.BuildInput, _ string) (contracts.BuiltImage, string, error) {
	b.cancel()
	<-ctx.Done()
	return contracts.BuiltImage{}, "", ctx.Err()
}

func TestDOBuildShutdownReleasesRunInsteadOfFailingDO_BUILD_SHUTDOWN(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	builder, rollout := &hgBlockingBuilder{cancel: cancel}, &pbRollout{}
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, rollout)
	svc.WithBuild(builder, nil, nil, pbGate{admit: true}, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	run, _ := svc.StartDeployment(context.Background(), pbRequest(env.tenant("a"), contracts.BuildModeServer))
	_, _ = svc.ProcessPendingBuilds(ctx)
	got, _ := env.repo.GetRunByID(context.Background(), env.tenant("a"), run.ID)
	if got.Status != contracts.RunStatusPending || got.FailureReason != "" || len(rollout.digests) != 0 {
		t.Fatalf("shutdown failed the run: %+v", got)
	}
	again, err := svc.ClaimPendingBuilds(context.Background(), 1)
	if err != nil || len(again) != 1 || again[0].ID != run.ID {
		t.Fatalf("run not reclaimable by another replica: %v %v", again, err)
	}
}

func TestDOBuildTransientCIErrorReleasesRunDO_BUILD_TRANSIENT(t *testing.T) {
	ci := &hgCI{findErrs: 1, image: contracts.BuiltImage{Repository: hgPrefix + "/" + hgService, Digest: pbDigest}}
	rollout := &pbRollout{}
	svc, env := hgCIService(t, ci, pbGate{admit: true}, rollout)
	tenantA := env.tenant("a")
	svc.WithBuild(nil, ci, hgEntitle{}, pbGate{admit: true}, service.BuildSettings{
		CIAllowed: true, ImageRepositoryPrefix: hgPrefix, AllowedRegistries: []string{hgPrefix},
		BatchSize: 4, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour,
	})
	run, _ := svc.StartDeployment(context.Background(), pbRequest(tenantA, contracts.BuildModeCI))
	_, _ = svc.ProcessPendingBuilds(context.Background())
	got, _ := env.repo.GetRunByID(context.Background(), tenantA, run.ID)
	if got.Status != contracts.RunStatusPending || got.FailureReason != "" {
		t.Fatalf("transient error failed the run: %+v", got)
	}
	_, _ = svc.ProcessPendingBuilds(context.Background())
	done, _ := env.repo.GetRunByID(context.Background(), tenantA, run.ID)
	if done.Status == contracts.RunStatusFailed || len(rollout.digests) != 1 {
		t.Fatalf("retry did not complete: %+v", done)
	}
}

func hgPendingRun(env *doEnv, tenant string, n int, created time.Time) contracts.DeploymentRun {
	return env.run(tenant, n, contracts.RunStatusPending, func(r *contracts.DeploymentRun) {
		r.BuildMode, r.CreatedAt, r.UpdatedAt = contracts.BuildModeServer, created, created
	})
}

func TestDOBuildStaleClaimCannotOverwriteDO_BUILD_CLAIM_LOST(t *testing.T) {
	env := newEnv(t)
	repo, tenantA := env.repo, env.tenant("a")
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Microsecond)
	run := hgPendingRun(env, tenantA, 1, base)
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("save: %v", err)
	}
	first := base.Add(time.Second)
	if won, _ := repo.ClaimBuild(ctx, tenantA, run.ID, first, base); !won {
		t.Fatalf("first claim lost")
	}
	second := base.Add(time.Hour)
	if won, _ := repo.ClaimBuild(ctx, tenantA, run.ID, second, first.Add(time.Second)); !won {
		t.Fatalf("lease expiry did not allow reclaim")
	}
	stale, current := run, run
	stale.BuildClaimedAt, current.BuildClaimedAt = first, second
	event := contracts.OutboxEventRecord{
		ID: "ev-" + env.tag, TenantID: tenantA, AggregateID: run.ID, EventType: "deployment-orchestrator.build.completed.v1",
		SchemaVersion: "v1", Visibility: "internal", PayloadJSON: []byte("{}"), OccurredAt: base,
	}
	if err := repo.SaveBuildResult(ctx, stale, event); !errors.Is(err, contracts.ErrBuildClaimLost) {
		t.Fatalf("stale result err = %v", err)
	}
	if err := repo.SaveBuildProgress(ctx, stale, base.Add(2*time.Hour)); !errors.Is(err, contracts.ErrBuildClaimLost) {
		t.Fatalf("stale progress err = %v", err)
	}
	if err := repo.SaveBuildResult(ctx, current, event); err != nil {
		t.Fatalf("current holder rejected: %v", err)
	}
}

func TestDOBuildRoundRobinAcrossTenantsDO_BUILD_FAIRNESS(t *testing.T) {
	env := newEnv(t)
	repo, tenantA, tenantB := env.repo, env.tenant("a"), env.tenant("b")
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Microsecond)
	for i := 1; i <= 3; i++ {
		if err := repo.SaveRun(ctx, hgPendingRun(env, tenantA, i, base.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatalf("save a%d: %v", i, err)
		}
	}
	if err := repo.SaveRun(ctx, hgPendingRun(env, tenantB, 4, base.Add(time.Minute))); err != nil {
		t.Fatalf("save b1: %v", err)
	}
	runs, err := repo.ListRunsAwaitingBuild(ctx, base.Add(-time.Hour), 2)
	if err != nil || len(runs) != 2 || runs[0].TenantID == runs[1].TenantID {
		t.Fatalf("batch = %+v err = %v", runs, err)
	}
	if runs[0].ID != env.runID(1) || runs[1].ID != env.runID(4) {
		t.Fatalf("order = %s %s", runs[0].ID, runs[1].ID)
	}
}

type hgAdvancer struct {
	mu          sync.Mutex
	claimCalls  int
	advanced    []string
	panicClaim  bool
	panicAdvace bool
}

func (a *hgAdvancer) ClaimPendingBuilds(context.Context, int) ([]contracts.DeploymentRun, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.claimCalls++
	if a.panicClaim && a.claimCalls == 1 {
		panic("claim exploded")
	}
	return []contracts.DeploymentRun{{ID: "run-" + string(rune('0'+a.claimCalls)), TenantID: "tenant-a"}}, nil
}

func (a *hgAdvancer) AdvanceBuild(_ context.Context, run contracts.DeploymentRun) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.advanced = append(a.advanced, run.ID)
	if a.panicAdvace && len(a.advanced) == 1 {
		panic("advance exploded")
	}
	return nil
}

func hgWorker(adv *hgAdvancer) *lifecycle.BuildWorkerLifecycle {
	return lifecycle.NewBuildWorkerLifecycle(adv, lifecycle.BuildWorkerSettings{
		Interval: time.Hour, TickTimeout: time.Minute, MaxConcurrent: 1, ShutdownTimeout: time.Minute,
	})
}

func TestDOBuildWorkerSurvivesTickPanicDO_BUILD_PANIC(t *testing.T) {
	adv := &hgAdvancer{panicClaim: true}
	worker := hgWorker(adv)
	worker.RunOnce(context.Background())
	worker.RunOnce(context.Background())
	worker.Wait()
	if adv.claimCalls != 2 || len(adv.advanced) != 1 {
		t.Fatalf("claims = %d advanced = %v", adv.claimCalls, adv.advanced)
	}
}

func TestDOBuildWorkerSurvivesRunPanicAndFreesSlotDO_BUILD_PANIC(t *testing.T) {
	adv := &hgAdvancer{panicAdvace: true}
	worker := hgWorker(adv)
	worker.RunOnce(context.Background())
	worker.Wait()
	worker.RunOnce(context.Background())
	worker.Wait()
	if len(adv.advanced) != 2 {
		t.Fatalf("slot leaked after panic: advanced = %v", adv.advanced)
	}
}

func TestDOBuildProvenanceRejectedForPlatformBuildsDO_BUILD_PROVENANCE(t *testing.T) {
	policy := rules.BuildPolicy{ServerEnabled: true, CIAllowed: true}
	forged := map[string]func(*contracts.DeployRequest){
		"author":   func(r *contracts.DeployRequest) { r.CommitAuthor = "Mallory" },
		"message":  func(r *contracts.DeployRequest) { r.CommitMessage = "fake" },
		"duration": func(r *contracts.DeployRequest) { r.BuildDurationMs = 5 },
		"owner":    func(r *contracts.DeployRequest) { r.RepositoryOwner = "acme" },
		"name":     func(r *contracts.DeployRequest) { r.RepositoryName = "app" },
		"url":      func(r *contracts.DeployRequest) { r.RepositoryURL = "https://github.com/acme/app" },
	}
	for _, mode := range []string{contracts.BuildModeServer, contracts.BuildModeCI} {
		for name, mutate := range forged {
			req := pbRequest("tenant-a", mode)
			mutate(&req)
			_, err := rules.NormalizeAndValidateWith(req, policy)
			appErr, ok := sharedErrors.AsApplicationError(err)
			if !ok || len(appErr.Fields) != 1 || appErr.Fields[0].Rule != contracts.RuleBuildProvenance {
				t.Fatalf("%s/%s: err = %v", mode, name, err)
			}
		}
	}
	local := pbRequest("tenant-a", contracts.BuildModeLocal)
	local.ImageRepository, local.ImageDigest, local.CommitAuthor = "registry.example/app", pbDigest, "Jane"
	if _, err := rules.NormalizeAndValidateWith(local, policy); err != nil {
		t.Fatalf("local caller-asserted metadata rejected: %v", err)
	}
}

func TestDOBuildPathRejectsEmptySegmentsDO_BUILD_PATH(t *testing.T) {
	policy := rules.BuildPolicy{ServerEnabled: true}
	for _, bad := range []string{"a//b", "a/", "../x", "/abs", "a\\b"} {
		for _, field := range []string{"dockerfile", "context"} {
			req := pbRequest("tenant-a", contracts.BuildModeServer)
			if field == "dockerfile" {
				req.DockerfilePath = bad
			} else {
				req.ContextDir = bad
			}
			_, err := rules.NormalizeAndValidateWith(req, policy)
			appErr, ok := sharedErrors.AsApplicationError(err)
			if !ok || appErr.Fields[0].Rule != contracts.RuleBuildPath {
				t.Fatalf("%s %q: err = %v", field, bad, err)
			}
		}
	}
}
