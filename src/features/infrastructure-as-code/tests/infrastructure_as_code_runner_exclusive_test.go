package tests

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/kernel"
)

const (
	runnerName     = "infrastructure-as-code.runner"
	runnerInterval = 1
	runnerWait     = 15 * time.Second
)

func runnerLifecycle(t *testing.T, pool *sql.DB) kernel.Lifecycle {
	t.Helper()
	cfg := &config.AppConfig{}
	cfg.IaC.Runtime.RunnerIntervalSeconds, cfg.IaC.Runtime.SweeperIntervalSeconds = runnerInterval, 3600
	cfg.IaC.Runtime.StepTimeoutSeconds, cfg.IaC.Runtime.ActiveScanLimit = 10, 10
	for _, l := range infrastructureascode.BuildModule(infrastructureascode.ModuleDeps{DB: pool, Config: cfg}).Lifecycles() {
		if l.Name() == runnerName {
			return l
		}
	}
	t.Fatal("runner lifecycle not built")
	return nil
}

func seedRequestedRun(t *testing.T, repo *adapters.PostgresRepositoryAdapter) contracts.Run {
	t.Helper()
	sfx := fmt.Sprint(time.Now().UnixNano())
	old := time.Unix(0, 0).UTC()
	run := contracts.Run{PublicID: "iacrun_" + sfx, TenantID: "tenant-runner-" + sfx, RequesterID: "u1", Cloud: "gcp", StackKey: "stack-" + sfx, Status: contracts.StatusRequested, IdempotencyKey: sfx, RequestHash: sfx, CreatedAt: old, UpdatedAt: old}
	ev := contracts.OutboxEvent{ID: "iacevt_" + sfx, TenantID: run.TenantID, AggregateID: run.PublicID, EventType: contracts.EventRunTransition, Payload: []byte(`{}`), OccurredAt: time.Now()}
	out, _, err := repo.CreateRun(context.Background(), run, ev)
	if err != nil {
		t.Fatalf("seed run: %v", err)
	}
	t.Cleanup(func() {
		last, gErr := repo.GetRun(context.Background(), out.TenantID, out.PublicID)
		if gErr == nil {
			last.Status = contracts.StatusCancelled
			_ = repo.SaveRun(context.Background(), last, nil)
		}
	})
	return out
}

func holdRunnerLock(t *testing.T, pool *sql.DB) (release func()) {
	t.Helper()
	held, free, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		db.NewExclusive(pool, runnerName).Run(context.Background(), func(context.Context) {
			close(held)
			<-free
		})
	}()
	select {
	case <-held:
	case <-done:
		t.Fatal("could not take the runner lock; is another runner using this database?")
	}
	return func() { close(free); <-done }
}

func runStatus(t *testing.T, repo *adapters.PostgresRepositoryAdapter, run contracts.Run) string {
	t.Helper()
	got, err := repo.GetRun(context.Background(), run.TenantID, run.PublicID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	return got.Status
}

func TestRunnerDrivesOnlyWhileHoldingLock(t *testing.T) {
	pool := tfpOpenDB(t)
	repo := adapters.NewPostgresRepositoryAdapter(pool)
	run := seedRequestedRun(t, repo)
	release := holdRunnerLock(t, pool)
	runner := runnerLifecycle(t, pool)
	if err := runner.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = runner.Stop(context.Background()) })
	time.Sleep(3 * runnerInterval * time.Second)
	if got := runStatus(t, repo, run); got != contracts.StatusRequested {
		t.Fatalf("run was driven while another replica held the lock: %s", got)
	}
	release()
	for deadline := time.Now().Add(runnerWait); runStatus(t, repo, run) == contracts.StatusRequested; time.Sleep(time.Second) {
		if time.Now().After(deadline) {
			t.Fatal("run was not driven after the lock was released")
		}
	}
}
