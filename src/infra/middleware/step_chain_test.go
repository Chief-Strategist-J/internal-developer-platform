/*
ALGORITHM & ARCHITECTURE BLUEPRINT: M-04 STEP CHAIN TESTS (H-62, H-63)

 1. Role:
    - Verifies the 9-stage M-04 step task middleware chain order, every failure row,
    step_results idempotent replay, and access audit emission.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package middleware

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/shared/kernel/orchestration"
)

type stubStepStore struct {
	results map[string]orchestration.StepOutcome
}

func (s *stubStepStore) FindStepResult(_ context.Context, tenantID, stepKey string) (*orchestration.StepOutcome, error) {
	if out, ok := s.results[tenantID+"|"+stepKey]; ok {
		return &out, nil
	}
	return nil, nil
}

type stubFencing struct {
	minToken int64
}

func (f stubFencing) ValidateToken(_ string, token int64) bool {
	return token >= f.minToken
}

func validTestStepTask(now time.Time) orchestration.StepTask {
	return orchestration.StepTask{
		ProcessID:      "deployment-orchestrator.deploy-workload",
		ProcessVersion: "1",
		InstanceID:     "drun_01",
		TenantID:       "tenant-a",
		StepID:         "provision-workload",
		StepContract:   "deployment-orchestrator.provision-workload@v1",
		IdempotencyKey: "tenant-a:deployment-orchestrator.deploy-workload:drun_01:provision-workload",
		FencingToken:   2,
		Deadline:       now.Add(30 * time.Second),
		OnBehalfOf: orchestration.OnBehalfOfClaim{
			Actor:     "workload:idp-orchestration-engine",
			Subject:   "alice",
			TenantID:  "tenant-a",
			ExpiresAt: now.Add(30 * time.Second),
		},
	}
}

func TestStepChain_VerifyOrderAndAuditAndIdempotency(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	store := &stubStepStore{results: map[string]orchestration.StepOutcome{}}
	var audited []StepAuditRecord
	chain := NewStepChain(stubFencing{minToken: 2}, store).
		RegisterContracts("deployment-orchestrator.provision-workload@v1").
		WithClock(func() time.Time { return now }).
		WithAuditSink(func(_ context.Context, rec StepAuditRecord) { audited = append(audited, rec) })
	if err := chain.VerifyOrder(); err != nil {
		t.Fatalf("unexpected stage order error: %v", err)
	}
	if len(OrderedStepStageNames()) != 9 {
		t.Fatalf("expected 9 canonical M-04 stages")
	}
	calls := 0
	out, err := chain.Execute(context.Background(), validTestStepTask(now), func(_ context.Context, _ orchestration.StepTask) (orchestration.StepOutcome, error) {
		calls++
		return orchestration.StepOutcome{Succeeded: true}, nil
	})
	if err != nil || !out.Succeeded || calls != 1 || len(audited) != 1 {
		t.Fatalf("unexpected first execution: out=%+v err=%v calls=%d audited=%d", out, err, calls, len(audited))
	}
	store.results["tenant-a|"+validTestStepTask(now).IdempotencyKey] = orchestration.StepOutcome{Succeeded: true, Output: []byte(`{"cached":true}`)}
	out2, err2 := chain.Execute(context.Background(), validTestStepTask(now), func(_ context.Context, _ orchestration.StepTask) (orchestration.StepOutcome, error) {
		calls++
		return orchestration.StepOutcome{Succeeded: true}, nil
	})
	if err2 != nil || !out2.Succeeded || calls != 1 || string(out2.Output) != `{"cached":true}` {
		t.Fatalf("expected cached replay without invoking handler, got out=%+v calls=%d", out2, calls)
	}
}

func TestStepChain_FailureRows(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	chain := NewStepChain(stubFencing{minToken: 5}, nil).
		RegisterContracts("deployment-orchestrator.provision-workload@v1").
		WithClock(func() time.Time { return now })
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.Deadline = now.Add(-time.Second) }), orchestration.ClassDeadline)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.OnBehalfOf.Actor = "unknown" }), orchestration.ClassCredential)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.StepContract = "other@v9" }), orchestration.ClassInvalid)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.FencingToken = 2 }), orchestration.ClassLost)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.FencingToken = 5; tsk.OnBehalfOf.TenantID = "other" }), orchestration.ClassInvalid)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.FencingToken = 5; tsk.OnBehalfOf.Subject = "" }), orchestration.ClassCredential)
	assertStepFailureClass(t, chain, mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.FencingToken = 5; tsk.OnBehalfOf.StepKey = "wrong:key" }), orchestration.ClassInvalid)
	panicOut, err := chain.Execute(context.Background(), mutateTask(validTestStepTask(now), func(tsk *orchestration.StepTask) { tsk.FencingToken = 5 }), func(_ context.Context, _ orchestration.StepTask) (orchestration.StepOutcome, error) {
		panic("boom")
	})
	if err != nil || panicOut.Class != orchestration.ClassInvalid {
		t.Fatalf("expected panic recovered to ClassInvalid, got out=%+v err=%v", panicOut, err)
	}
}

func mutateTask(base orchestration.StepTask, fn func(*orchestration.StepTask)) orchestration.StepTask {
	fn(&base)
	return base
}

func assertStepFailureClass(t *testing.T, chain *StepChain, task orchestration.StepTask, want orchestration.FailureClass) {
	t.Helper()
	out, err := chain.Execute(context.Background(), task, func(_ context.Context, _ orchestration.StepTask) (orchestration.StepOutcome, error) {
		t.Fatalf("handler should not run when precondition fails for %s", want)
		return orchestration.StepOutcome{}, nil
	})
	if err != nil || out.Succeeded || out.Class != want {
		t.Fatalf("expected class %s, got out=%+v err=%v", want, out, err)
	}
}
