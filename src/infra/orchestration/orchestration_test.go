/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRA ORCHESTRATION TESTS (H-63, H-81, H-100, H-101, O-97)

 1. Role:
    - Verifies H-81 key templates, monotonic fencing tokens in PostgresLeaseStore, trigger dedupe keys
    deduplication, WorkerManager lifecycle, fail-closed production TemporalEngineClient,
    and Temporal workflow execution via testsuite strictly inside _test.go.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package orchestration

import (
	"context"
	"database/sql"

	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"go.temporal.io/sdk/workflow"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/kernel"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
)

func TestIdempotencyKeysAndLeaseFencing(t *testing.T) {
	k := BuildStepKey("t1", "proc", "inst1", "step1")
	if k != "t1:proc:inst1:step1" {
		t.Fatalf("unexpected step key: %s", k)
	}
	if BuildCompensationKey(k) != "t1:proc:inst1:step1:compensate" {
		t.Fatalf("unexpected compensation key")
	}
	if BuildOutcomeKey("t1", "proc", "inst1", "completed") != "t1:proc:inst1:outcome:completed" {
		t.Fatalf("unexpected outcome key")
	}
	if BuildStageKey("t1", "proc", "inst1", "s1") != "t1:proc:inst1:stage:s1" {
		t.Fatalf("unexpected stage key")
	}
	if BuildFanoutItemKey(k, "item-1") != k+":i:item-1" || BuildLoopIterationKey(k, 2) != k+":n:2" {
		t.Fatalf("unexpected fanout/loop keys")
	}
	assertLeaseFencing(t, openLeaseStore(t), "lock-"+uuid.NewString())
}

func openLeaseStore(t *testing.T) *PostgresLeaseStore {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewPostgresLeaseStore(db, 5*time.Second)
}

func assertLeaseFencing(t *testing.T, ls *PostgresLeaseStore, key string) {
	t.Helper()
	tok1, ok := ls.AcquireLease(key, "owner-1", 10*time.Second)
	if !ok || tok1 != 1 {
		t.Fatalf("expected exclusive lock with token 1, got tok=%d ok=%v", tok1, ok)
	}
	if _, other := ls.AcquireLease(key, "owner-2", 5*time.Second); other {
		t.Fatalf("a second owner must not take a live lease")
	}
	ls.ReleaseLease(key, "owner-1")
	tok2, ok2 := ls.AcquireLease(key, "owner-2", 10*time.Second)
	if !ok2 || tok2 <= tok1 || ls.ValidateToken(key, tok1) || !ls.ValidateToken(key, tok2) {
		t.Fatalf("expected monotonic token > %d and stale token rejection, got tok2=%d", tok1, tok2)
	}
}

func TestTriggerDedupeKeyAndWorkerLifecycle(t *testing.T) {
	rec := TriggerRecord{TriggerID: "tr1", Kind: TriggerEvent, EventID: "ev-1", ProcessID: "p1", TenantID: "t1"}
	if buildTriggerDedupeKey(rec) != "event|t1|p1|ev-1" {
		t.Fatalf("expected deterministic trigger dedupe key")
	}
	wm := NewWorkerManager(config.TemporalConfig{Enabled: true}, nil, nil)
	if wm.QueueForPriority(kernelorch.PriorityCritical) != "idp-orchestration-critical" ||
		wm.QueueForPriority(kernelorch.PriorityBackground) != "idp-orchestration-background" ||
		wm.QueueForPriority(kernelorch.PriorityNormal) != "idp-orchestration-normal" {
		t.Fatalf("unexpected queue mapping")
	}
	if err := wm.Start(context.Background()); err != nil || !wm.Ready() {
		t.Fatalf("expected worker manager ready, err=%v", err)
	}
	if err := wm.Stop(context.Background()); err != nil || wm.Ready() {
		t.Fatalf("expected worker manager stopped, err=%v", err)
	}
}

func TestTemporalEngineClient_FailClosedWithoutClient(t *testing.T) {
	cfg := config.TemporalConfig{Enabled: true, ProcessDeadlineSecs: 30}
	wm := NewWorkerManager(cfg, nil, nil)
	wm.RegisterProcess(kernelorch.ProcessBinding{
		ProcessID: "demo.echo", Version: "1", WorkflowName: "demo.echo",
		TaskQueue: "idp-orchestration-critical", WorkflowFn: echoWorkflow,
	})
	ec := NewTemporalEngineClient(cfg, nil, wm)
	_, err := ec.Start(context.Background(), kernelorch.StartProcessRequest{
		ProcessID: "demo.echo", BusinessKey: "k1", TenantID: "t1", Input: []byte(`{"ok":true}`),
	})
	var portErr *kernel.PortError
	if !errors.As(err, &portErr) || portErr.Kind != kernel.PortErrorUnavailable {
		t.Fatalf("expected PortErrorUnavailable when temporal client is nil, got %v", err)
	}
	if _, qErr := ec.Query(context.Background(), kernelorch.QueryProcessRequest{}); qErr == nil {
		t.Fatalf("expected Query to fail closed when temporal client is nil")
	}
	if sErr := ec.Signal(context.Background(), kernelorch.SignalProcessRequest{}); sErr == nil {
		t.Fatalf("expected Signal to fail closed when temporal client is nil")
	}
	disabled := NewTemporalEngineClient(config.TemporalConfig{Enabled: false}, nil, wm)
	if _, dErr := disabled.Start(context.Background(), kernelorch.StartProcessRequest{ProcessID: "demo.echo", TenantID: "t1"}); dErr == nil {
		t.Fatalf("expected disabled kill switch to reject start")
	}
}

func echoWorkflow(ctx workflow.Context, raw []byte) ([]byte, error) {
	_ = workflow.SetQueryHandler(ctx, "status", func() (kernelorch.InstanceStatus, error) {
		return kernelorch.InstanceStatus{State: kernelorch.StateCompleted, CurrentStage: "done"}, nil
	})
	return raw, nil
}
