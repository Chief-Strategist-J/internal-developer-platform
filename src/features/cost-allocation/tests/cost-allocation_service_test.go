/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION SERVICE TEST SUITE (V.3 role 14, CA-01, CA-02, CF-04)

1. Purpose:
   - Service behaviour against the real in-memory repository adapter: idempotent runs, conflicting inputs,
     replay reproducibility, the publish gate, not-found mapping and strict-parse rejection.
2. Invariants:
   - No mocks of the code under test. Zero inline comments below this header.
*/

package tests

import (
	"context"
	"testing"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/cost-allocation/internal/service"
	"internal-developer-platform/src/shared/errors"
)

func newService() *service.CostAllocationService {
	return service.NewCostAllocationService(adapters.NewMemoryRepositoryAdapter())
}

func statusOf(err error) int {
	if appErr, ok := err.(*errors.ApplicationError); ok {
		return appErr.StatusCode
	}
	return 0
}

func TestService_RunAllocationIsIdempotentByRunID(t *testing.T) {
	svc := newService()
	first, err := svc.RunAllocation(context.Background(), compliantInput())
	if err != nil || first.State != contracts.StatementStateReconciled {
		t.Fatalf("first run: err=%v alloc=%+v", err, first)
	}
	second, err := svc.RunAllocation(context.Background(), compliantInput())
	if err != nil || second.ResultHash != first.ResultHash {
		t.Fatalf("replayed identical request must return the stored result: err=%v", err)
	}
}

func TestService_SameRunIDWithDifferentInputsConflicts(t *testing.T) {
	svc := newService()
	if _, err := svc.RunAllocation(context.Background(), compliantInput()); err != nil {
		t.Fatal(err)
	}
	changed := compliantInput()
	changed.Lines[0].CostMinor = 10001
	changed.Invoice.NetMinor = 25301
	if _, err := svc.RunAllocation(context.Background(), changed); statusOf(err) != 409 {
		t.Fatalf("expected 409 conflict, got %v", err)
	}
}

func TestService_ReplayReproducesTheStoredResult(t *testing.T) {
	svc := newService()
	if _, err := svc.RunAllocation(context.Background(), compliantInput()); err != nil {
		t.Fatal(err)
	}
	report, err := svc.ReplayRun(context.Background(), "run-2026-10")
	if err != nil || !report.Reproduced || report.StoredHash != report.ReplayHash {
		t.Fatalf("replay must reproduce: err=%v report=%+v", err, report)
	}
}

func TestService_PublishOnlyReconciledAndThenTerminal(t *testing.T) {
	svc := newService()
	if _, err := svc.RunAllocation(context.Background(), compliantInput()); err != nil {
		t.Fatal(err)
	}
	published, err := svc.PublishStatement(context.Background(), "run-2026-10")
	if err != nil || published.State != contracts.StatementStatePublished {
		t.Fatalf("publish: err=%v alloc=%+v", err, published)
	}
	if _, err := svc.PublishStatement(context.Background(), "run-2026-10"); statusOf(err) != 409 {
		t.Fatalf("a published statement must not publish again, got %v", err)
	}
	replay, err := svc.ReplayRun(context.Background(), "run-2026-10")
	if err != nil || !replay.Reproduced {
		t.Fatalf("replay must still reproduce after publication (state excluded from hash): %v %+v", err, replay)
	}
}

func TestService_BlockedAndProvisionalStatementsCannotPublish(t *testing.T) {
	svc := newService()
	blocked := compliantInput()
	blocked.RunID, blocked.Invoice.NetMinor = "run-blocked", 1
	provisional := compliantInput()
	provisional.RunID, provisional.ExportGapDays = "run-prov", []string{"2026-10-14"}
	for _, input := range []contracts.AllocationInput{blocked, provisional} {
		if _, err := svc.RunAllocation(context.Background(), input); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PublishStatement(context.Background(), input.RunID); statusOf(err) != 409 {
			t.Fatalf("%s must not publish, got %v", input.RunID, err)
		}
	}
}

func TestService_UnknownRunIsNotFoundAndBadInputIs400(t *testing.T) {
	svc := newService()
	if _, err := svc.GetRun(context.Background(), "nope"); statusOf(err) != 404 {
		t.Fatalf("expected 404, got %v", err)
	}
	bad := compliantInput()
	bad.Lines[0].Currency = "EUR"
	if _, err := svc.RunAllocation(context.Background(), bad); statusOf(err) != 400 {
		t.Fatalf("mixed currency must be rejected with 400, got %v", err)
	}
}

func TestSchema_RejectsMalformedInputs(t *testing.T) {
	mutations := map[string]func(*contracts.AllocationInput){
		"empty run id":        func(i *contracts.AllocationInput) { i.RunID = " " },
		"run id with colon":   func(i *contracts.AllocationInput) { i.RunID = "a:b" },
		"bad month":           func(i *contracts.AllocationInput) { i.InvoiceMonth = "2026-13" },
		"unknown source":      func(i *contracts.AllocationInput) { i.Source = "GUESS" },
		"line other month":    func(i *contracts.AllocationInput) { i.Lines[0].InvoiceMonth = "2026-09" },
		"duplicate line":      func(i *contracts.AllocationInput) { i.Lines[1].ID = i.Lines[0].ID },
		"unknown cost type":   func(i *contracts.AllocationInput) { i.Lines[0].CostType = "MAGIC" },
		"negative weight":     func(i *contracts.AllocationInput) { i.Requests[0].Weight = -1 },
		"duplicate namespace": func(i *contracts.AllocationInput) { i.Requests[1].Namespace = i.Requests[0].Namespace },
		"no rule sets":        func(i *contracts.AllocationInput) { i.RuleSets = nil },
		"unsupported basis":   func(i *contracts.AllocationInput) { i.RuleSets[0].Basis = "USAGE" },
		"bad idle spread":     func(i *contracts.AllocationInput) { i.RuleSets[0].IdleSpread = "SPLIT" },
		"no platform center":  func(i *contracts.AllocationInput) { i.PlatformCostCenter = "" },
		"lowercase currency":  func(i *contracts.AllocationInput) { i.Invoice.Currency = "usd" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			input := compliantInput()
			mutate(&input)
			if err := contracts.EvaluateInputSchema(input); err == nil {
				t.Fatalf("expected rejection for %s", name)
			}
		})
	}
}

func TestService_TenantBillingAccountRoundtripAndFailClosed(t *testing.T) {
	svc := newService()
	ctx := context.Background()
	if _, err := svc.ResolveTenantBillingAccount(ctx, "tenant-missing"); err == nil {
		t.Fatal("expected error for unknown tenant billing account")
	}
	if err := svc.UpsertTenantBillingAccount(ctx, "", "012345-6789AB-CDEF01"); statusOf(err) != 400 {
		t.Fatalf("expected 400 for empty tenantID, got %v", err)
	}
	if err := svc.UpsertTenantBillingAccount(ctx, "tenant-a", "012345-6789AB-CDEF01"); err != nil {
		t.Fatalf("upsert failed: %v", err)
	}
	acct, err := svc.ResolveTenantBillingAccount(ctx, "tenant-a")
	if err != nil || acct != "012345-6789AB-CDEF01" {
		t.Fatalf("expected 012345-6789AB-CDEF01, got acct=%q err=%v", acct, err)
	}
}
