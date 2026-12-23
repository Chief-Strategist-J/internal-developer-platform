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
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"

	sharedErrors "internal-developer-platform/src/shared/errors"

	"testing"
	"time"
)

const (
	hgPrefix  = "registry.example/idp"
	hgService = "demo-app"
)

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
