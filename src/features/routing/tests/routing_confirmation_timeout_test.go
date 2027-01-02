/*
ALGORITHM & ARCHITECTURE BLUEPRINT: UNCONFIRMED CHANGE TIMEOUT TEST

  - Real Postgres (DATABASE_URL) and a real git clone of an unreachable host; skipped without the database.
*/
package tests

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/routing/internal/service"
)

func TestUnconfirmedChangeFailsAfterTimeout(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	t.Cleanup(func() {
		for _, statement := range []string{
			"DELETE FROM routing.platform_settings WHERE updated_by = 'timeout-test'",
			"DELETE FROM routing.gitops_allowed_hosts WHERE created_by = 'timeout-test'",
		} {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				t.Error(err)
			}
		}
	})
	clock := adapters.SystemClockAdapter{}
	repo := adapters.NewPostgresRoutingRepositoryAdapter(db)
	svc := service.NewRoutingService(service.Ports{
		Repository: repo, Clock: clock,
		Manifests: adapters.NewGitOpsManifestAdapter(adapters.GitOpsOptions{Timeout: 5}, clock),
	}, service.Settings{})
	scope := contracts.Scope{TenantID: uuid.NewString(), ActorID: "timeout-test", Platform: true}
	change := unconfirmedChange(ctx, t, svc, repo, scope)
	unconfirmedChange(ctx, t, svc, repo, contracts.Scope{TenantID: uuid.NewString(), ActorID: "timeout-test", Platform: true})
	first, err := repo.ClaimChanges(ctx, "claim-test", 0, nil)
	if err != nil || len(first) != 1 {
		t.Fatalf("want one change per claim, got %d, %v", len(first), err)
	}

	if err := svc.Tick(ctx, "timeout-test"); err != nil {
		t.Log(err)
	}
	if got := state(ctx, t, svc, scope, change); got != contracts.ChangeStatePendingConfirmation {
		t.Fatalf("before the timeout: state %s", got)
	}
	time.Sleep(2 * time.Second)
	if err := svc.Tick(ctx, "timeout-test"); err != nil {
		t.Log(err)
	}
	if got := state(ctx, t, svc, scope, change); got != contracts.ChangeStateFailed {
		t.Fatalf("after the timeout: state %s", got)
	}
}

func unconfirmedChange(ctx context.Context, t *testing.T, svc *service.RoutingService, repo *adapters.PostgresRoutingRepositoryAdapter, scope contracts.Scope) string {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	platform, err := svc.Platform(ctx, scope)
	must(err)
	if platform.ApplyLeaseSeconds == nil {
		lease := 30
		platform.ApplyLeaseSeconds = &lease
		_, err = svc.SavePlatform(ctx, scope, platform)
		must(err)
	}
	_, err = svc.AddGitHost(ctx, scope, "git.invalid")
	must(err)
	must(repo.SaveSettings(ctx, scope.TenantID, contracts.DeliverySettings{
		ClusterID: "default", GitRepositoryURL: "https://git.invalid/repo.git", GitRef: "main", ManifestPath: "mesh",
		ArgoApplicationName: "mesh", ChangeExpirySeconds: 3600, SyncTimeoutSeconds: 1, VerifyTimeoutSecs: 1,
		MaxErrorRatio: 0.5, MaxP99LatencyMs: 1, Version: 1,
	}))
	accepted, err := svc.Create(ctx, scope, contracts.ResourceKindServiceEntry, "default", []byte(
		`{"environment":"dev","namespace":"timeout","name":"external","hosts":["api.example.com"],"location":"MESH_EXTERNAL","resolution":"DNS","ports":[{"number":443,"name":"https","protocol":"HTTPS"}]}`))
	must(err)
	change, err := svc.Change(ctx, scope, accepted.ChangeID)
	must(err)
	_, err = svc.Apply(ctx, scope, change, change.PlanHash)
	must(err)
	change, err = svc.Change(ctx, scope, accepted.ChangeID)
	must(err)
	change.State = contracts.ChangeStatePendingConfirmation
	must(repo.SaveChange(ctx, scope.TenantID, change))
	return change.ID
}

func state(ctx context.Context, t *testing.T, svc *service.RoutingService, scope contracts.Scope, id string) string {
	t.Helper()
	change, err := svc.Change(ctx, scope, id)
	if err != nil {
		t.Fatal(err)
	}
	return change.State
}
