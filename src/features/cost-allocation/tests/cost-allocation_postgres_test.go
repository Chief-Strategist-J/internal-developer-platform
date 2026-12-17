/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION POSTGRES TEST SUITE (V.3 role 14, Invariant F, D-01, D-02)

1. Purpose:
   - Real-database tests, no mocks: port conformance, a negative test per
     constraint asserting its NAME, the append-only and immutability triggers, row-level security and grants
     exercised as svc_cost_allocation, and machine-to-table transition parity.
2. Invariants:
   - Needs DATABASE_URL with the cost_allocation migration applied. Without it the tests skip locally; with
     COST_ALLOCATION_REQUIRE_DB=1 (CI) a missing database is a failure, never a skip.
   - Zero inline comments below this header.
*/

package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/machines"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/ports"
	"internal-developer-platform/src/features/cost-allocation/internal/service"
	"internal-developer-platform/src/shared/kernel"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		if os.Getenv("COST_ALLOCATION_REQUIRE_DB") == "1" {
			t.Fatal("DATABASE_URL is required when COST_ALLOCATION_REQUIRE_DB=1")
		}
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		if os.Getenv("COST_ALLOCATION_REQUIRE_DB") == "1" {
			t.Fatalf("database unreachable: %v", err)
		}
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func runFor(id string) contracts.Run {
	input := compliantInput()
	input.RunID = id
	allocation := rules.EvaluateAllocation(input)
	allocation.ResultHash = rules.EvaluateResultHash(allocation)
	return contracts.Run{Input: input, Result: allocation}
}

func portKind(err error) kernel.PortErrorKind {
	var portErr *kernel.PortError
	if errors.As(err, &portErr) {
		return portErr.Kind
	}
	return ""
}

func runRepositoryConformance(t *testing.T, repo ports.RepositoryPort, prefix string) {
	ctx := context.Background()
	run := runFor(prefix + "-conf")
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("save: %v", err)
	}
	stored, err := repo.GetRun(ctx, run.Input.RunID)
	if err != nil || stored.Result.ResultHash != run.Result.ResultHash || len(stored.Result.Lines) != len(run.Result.Lines) {
		t.Fatalf("roundtrip failed: err=%v", err)
	}
	if portKind(repo.SaveRun(ctx, run)) != kernel.PortErrorConflict {
		t.Fatal("duplicate save must be a conflict")
	}
	if _, err := repo.GetRun(ctx, prefix+"-missing"); portKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("missing run must be not_found, got %v", err)
	}
}

func runStateConformance(t *testing.T, repo ports.RepositoryPort, prefix string) {
	ctx := context.Background()
	run := runFor(prefix + "-state")
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateState(ctx, run.Input.RunID, contracts.StatementStateBlocked, contracts.StatementStatePublished); portKind(err) != kernel.PortErrorConflict {
		t.Fatalf("wrong expected state must conflict, got %v", err)
	}
	updated, err := repo.UpdateState(ctx, run.Input.RunID, contracts.StatementStateReconciled, contracts.StatementStatePublished)
	if err != nil || updated.Result.State != contracts.StatementStatePublished {
		t.Fatalf("compare-and-set failed: %v", err)
	}
	if _, err := repo.UpdateState(ctx, prefix+"-nope", contracts.StatementStateReconciled, contracts.StatementStatePublished); portKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("missing run must be not_found, got %v", err)
	}
}

func runBillingConformance(t *testing.T, repo ports.RepositoryPort, tenant string) {
	ctx := context.Background()
	if _, err := repo.ResolveTenantBillingAccount(ctx, tenant+"-absent"); portKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("absent billing must be not_found, got %v", err)
	}
	if err := repo.UpsertTenantBillingAccount(ctx, tenant, "012345-6789AB-CDEF01"); err != nil {
		t.Fatalf("upsert billing: %v", err)
	}
	got, err := repo.ResolveTenantBillingAccount(ctx, tenant)
	if err != nil || got != "012345-6789AB-CDEF01" {
		t.Fatalf("resolve billing mismatch: got=%q err=%v", got, err)
	}
	if err := repo.UpsertTenantBillingAccount(ctx, tenant, "012345-NEWNEW-999999"); err != nil {
		t.Fatalf("upsert update billing: %v", err)
	}
	got, err = repo.ResolveTenantBillingAccount(ctx, tenant)
	if err != nil || got != "012345-NEWNEW-999999" {
		t.Fatalf("updated billing mismatch: got=%q err=%v", got, err)
	}
}

func TestPortConformance_PostgresAdapter(t *testing.T) {
	db := openDatabase(t)
	repo := adapters.NewPostgresRepositoryAdapter(db)
	prefix := "pg" + randomSuffix()
	runRepositoryConformance(t, repo, prefix)
	runStateConformance(t, repo, prefix)
	runBillingConformance(t, repo, prefix+"-tenant")
}

func TestMachineTransitionsMatchDatabaseTable(t *testing.T) {
	db := openDatabase(t)
	states := []contracts.StatementState{contracts.StatementStateDraft, contracts.StatementStateReconciled,
		contracts.StatementStateProvisional, contracts.StatementStateBlocked, contracts.StatementStatePublished}
	for _, from := range states {
		for _, to := range states {
			var inTable bool
			err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM cost_allocation.statement_transition WHERE from_state=$1 AND to_state=$2)`, string(from), string(to)).Scan(&inTable)
			if err != nil {
				t.Fatal(err)
			}
			if inTable != (machines.EvaluateTransition(from, to) == nil) {
				t.Errorf("transition %s -> %s differs between machine and table", from, to)
			}
		}
	}
}

func constraintOf(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Constraint
	}
	return ""
}

func randomSuffix() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36) + strconv.FormatInt(atomic.AddInt64(&suffixCounter, 1), 36)
}

var suffixCounter int64

func uniqueInput() contracts.AllocationInput {
	input := compliantInput()
	input.RunID = "run-" + randomSuffix()
	return input
}

func newService(t *testing.T) *service.CostAllocationService {
	t.Helper()
	return service.NewCostAllocationService(adapters.NewPostgresRepositoryAdapter(openDatabase(t)))
}
