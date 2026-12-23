package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
)

const (
	activeScanAll = 100000
	activeDueAge  = time.Hour
)

func seedRun(t *testing.T, repo *adapters.PostgresRepositoryAdapter, status string) contracts.Run {
	t.Helper()
	sfx := fmt.Sprint(time.Now().UnixNano())
	now := time.Now().UTC()
	run := contracts.Run{PublicID: "iacrun_" + sfx, TenantID: "tenant-active-" + sfx, RequesterID: "u1", Cloud: "gcp", StackKey: "gcp/" + sfx, Status: status, IdempotencyKey: sfx, RequestHash: sfx, PlannedAt: now, CreatedAt: now, UpdatedAt: now}
	ev := contracts.OutboxEvent{ID: "iacevt_" + sfx, TenantID: run.TenantID, AggregateID: run.PublicID, EventType: contracts.EventRunTransition, Payload: []byte(`{}`), OccurredAt: now}
	out, _, err := repo.CreateRun(context.Background(), run, ev)
	if err != nil {
		t.Fatalf("seed run: %v", err)
	}
	t.Cleanup(func() {
		out.Status = contracts.StatusCancelled
		_ = repo.SaveRun(context.Background(), out, nil)
	})
	return out
}

func activeIDs(t *testing.T, repo *adapters.PostgresRepositoryAdapter, expiredBefore, staleBefore time.Time) map[string]bool {
	t.Helper()
	runs, err := repo.PlatformActiveRuns(context.Background(), expiredBefore, staleBefore, activeScanAll)
	if err != nil {
		t.Fatalf("active runs: %v", err)
	}
	ids := map[string]bool{}
	for _, r := range runs {
		ids[r.PublicID] = true
	}
	return ids
}

func TestPlatformActiveRunsSelectsOnlyDrivableRuns(t *testing.T) {
	repo := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t))
	waiting := seedRun(t, repo, contracts.StatusAwaitingApproval)
	free := seedRun(t, repo, contracts.StatusRequested)
	queued := seedRun(t, repo, contracts.StatusRequested)
	locked, err := repo.TryLock(context.Background(), queued.TenantID, queued.StackKey, waiting.PublicID, time.Now())
	if err != nil || !locked {
		t.Fatalf("lock stack: %v %v", locked, err)
	}
	t.Cleanup(func() {
		_ = repo.Unlock(context.Background(), queued.TenantID, queued.StackKey, waiting.PublicID)
	})
	past := time.Now().Add(-activeDueAge)
	got := activeIDs(t, repo, past, past)
	if got[waiting.PublicID] || got[queued.PublicID] || !got[free.PublicID] {
		t.Fatalf("not due waiting=%v blocked=%v free=%v", got[waiting.PublicID], got[queued.PublicID], got[free.PublicID])
	}
	future := time.Now().Add(activeDueAge)
	if !activeIDs(t, repo, past, future)[waiting.PublicID] || !activeIDs(t, repo, future, past)[waiting.PublicID] {
		t.Fatal("a stale or expired waiting run must be driven")
	}
}
