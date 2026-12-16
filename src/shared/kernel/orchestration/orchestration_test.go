/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KERNEL ORCHESTRATION UNIT TESTS (H-30, H-31, H-84)

 1. Role:
    - Verifies PortError harmonized kinds, retryability derivation, H-31 FailureClass/HTTP
    mapping, and pure deterministic RuleTable evaluation.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package orchestration_test

import (
	"testing"
	"time"

	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

func TestPortErrorHarmonizedKindsAndRetryability(t *testing.T) {
	retryKinds := []kernel.PortErrorKind{
		kernel.PortErrorUnavailable,
		kernel.PortErrorThrottled,
		kernel.PortErrorUnknown,
	}
	for _, k := range retryKinds {
		pe := kernel.NewPortError(k, "transient", nil)
		if !pe.Retryable || !kernel.IsKindRetryable(k) {
			t.Fatalf("expected kind %s to be retryable", k)
		}
	}
	nonRetryKinds := []kernel.PortErrorKind{
		kernel.PortErrorNotFound,
		kernel.PortErrorConflict,
		kernel.PortErrorCredential,
		kernel.PortErrorInvalid,
		kernel.PortErrorRejected,
		kernel.PortErrorInternal,
	}
	for _, k := range nonRetryKinds {
		pe := kernel.NewPortError(k, "non-retry", nil)
		if pe.Retryable || kernel.IsKindRetryable(k) {
			t.Fatalf("expected kind %s to NOT be retryable", k)
		}
	}
}

func TestPortErrorToFailureClassAndHTTPStatus(t *testing.T) {
	cases := []struct {
		kind   kernel.PortErrorKind
		class  orchestration.FailureClass
		status int
	}{
		{kernel.PortErrorNotFound, orchestration.ClassNotFound, 404},
		{kernel.PortErrorConflict, orchestration.ClassConflict, 409},
		{kernel.PortErrorUnavailable, orchestration.ClassTransient, 503},
		{kernel.PortErrorThrottled, orchestration.ClassThrottled, 429},
		{kernel.PortErrorUnknown, orchestration.ClassUnknown, 504},
		{kernel.PortErrorCredential, orchestration.ClassCredential, 502},
		{kernel.PortErrorInvalid, orchestration.ClassInvalid, 500},
		{kernel.PortErrorRejected, orchestration.ClassRejected, 422},
		{kernel.PortErrorInternal, orchestration.ClassInvalid, 500},
	}
	for _, tc := range cases {
		gotClass := orchestration.PortErrorToFailureClass(tc.kind)
		if gotClass != tc.class {
			t.Fatalf("kind %s: got class %s want %s", tc.kind, gotClass, tc.class)
		}
		if gotStatus := orchestration.FailureClassToHTTPStatus(gotClass); gotStatus != tc.status {
			t.Fatalf("class %s: got http %d want %d", gotClass, gotStatus, tc.status)
		}
	}
}

func TestRuleTableEvaluationPriorityAndDefaultClosed(t *testing.T) {
	tbl := orchestration.RuleTable[int, string]{
		Rows: []orchestration.RuleRow[int, string]{
			{ID: "low", Priority: 10, Match: func(v int, _ time.Time) bool { return v > 0 }, Result: "positive"},
			{ID: "high", Priority: 50, Match: func(v int, _ time.Time) bool { return v >= 10 }, Result: "large"},
		},
	}
	if res, id, ok := tbl.Evaluate(15, time.Unix(0, 0)); !ok || res != "large" || id != "high" {
		t.Fatalf("expected high priority match, got res=%s id=%s ok=%v", res, id, ok)
	}
	if _, _, ok := tbl.Evaluate(-1, time.Unix(0, 0)); ok {
		t.Fatalf("expected closed default (ok=false) when no row matches")
	}
}
