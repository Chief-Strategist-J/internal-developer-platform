/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK POSTGRES RLS & CONSTRAINT TESTS (V.3 role 13, DC-72, DC-73, DC-171)

1. Purpose:
   - Verifies Row-Level Security (FORCE ROW LEVEL SECURITY), tenant isolation, least-privilege grants
     as svc_automated_rollback, immutability triggers, named CHECK constraints, and PostgresRepositoryAdapter round-trips.
2. Invariants:
   - Zero inline SQL literals inside test code; all queries come from internal/infrastructure/queries.
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

func openRollbackDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" && os.Getenv("AUTOMATED_ROLLBACK_REQUIRE_DB") == "1" {
		t.Fatalf("AUTOMATED_ROLLBACK_REQUIRE_DB=1 requires DATABASE_URL")
	}
	if dsn == "" {
		dsn = "postgres://postgres:postgres_dev_password_123@127.0.0.1:5432/idp_db?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		if os.Getenv("AUTOMATED_ROLLBACK_REQUIRE_DB") == "1" {
			t.Fatalf("open postgres: %v", err)
		}
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		if os.Getenv("AUTOMATED_ROLLBACK_REQUIRE_DB") == "1" {
			t.Fatalf("ping postgres: %v", err)
		}
		t.Skipf("postgres unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func pgConstraintName(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Constraint
	}
	return ""
}

func isPrivilegeViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "42501"
}

func TestPostgres_RowLevelSecurityTenantIsolationAndLeastPrivilege(t *testing.T) {
	db := openRollbackDB(t)
	ctx := context.Background()
	repo := adapters.NewPostgresRepositoryAdapter(db)
	fk := adapters.NewFakeControlPlaneAdapter()
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(), Wait: noWait, Spawn: runInline,
	})
	tenantA := "rb-rls-a-" + uuid.NewString()[:8]
	tenantB := "rb-rls-b-" + uuid.NewString()[:8]
	evA, err := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: tenantA, ServiceName: "svc-rls", RolloutID: "r-a",
		AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "rls check a",
	})
	if err != nil {
		t.Fatalf("trigger tenantA failed: %v", err)
	}
	evB, err := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: tenantB, ServiceName: "svc-rls", RolloutID: "r-b",
		AbortedSHA: "cccc3333", TargetSHA: "dddd4444", Mode: contracts.RollbackModeCanaryAbort, Reason: "rls check b",
	})
	if err != nil {
		t.Fatalf("trigger tenantB failed: %v", err)
	}
	if _, err := svc.GetRollback(ctx, tenantA, evB.PublicID); err == nil {
		t.Fatalf("tenantA must not read tenantB rollback %s", evB.PublicID)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.TestQuerySetServiceRole); err != nil {
		t.Fatalf("set service role failed: %v", err)
	}
	if _, err := tx.ExecContext(ctx, queries.TestQuerySetTenantSession, tenantA); err != nil {
		t.Fatalf("set tenant session failed: %v", err)
	}
	var countEvents, countFreezes, countOutbox int
	_ = tx.QueryRowContext(ctx, queries.TestQueryCountRollbackEvents).Scan(&countEvents)
	_ = tx.QueryRowContext(ctx, queries.TestQueryCountServiceFreezes).Scan(&countFreezes)
	_ = tx.QueryRowContext(ctx, queries.TestQueryCountOutboxEvents).Scan(&countOutbox)
	ledger := []contracts.LedgerEvent{contracts.LedgerEventInitiated, contracts.LedgerEventAborted, contracts.LedgerEventRevertPROpened}
	if countEvents != 1 || countFreezes != 1 || countOutbox != len(ledger) {
		t.Fatalf("RLS isolation failed for %s: events=%d freezes=%d outbox=%d want=%d", tenantA, countEvents, countFreezes, countOutbox, len(ledger))
	}
	if _, err := tx.ExecContext(ctx, queries.TestQueryDeleteRollbackEvent); !isPrivilegeViolation(err) {
		t.Fatalf("svc_automated_rollback must not have DELETE privilege, got %v", err)
	}
	if _, err := tx.ExecContext(ctx, queries.TestQueryUpdateEventPublicID, "rbevt_00000000000000000000000000", evA.ID); err == nil {
		t.Fatalf("expected immutability trigger to reject public_id update")
	}
	_ = evA
}

func TestPostgres_NamedConstraintsRejectInvalidData(t *testing.T) {
	db := openRollbackDB(t)
	ctx := context.Background()
	cases := []struct {
		name string
		pub  string
		mode string
		want string
	}{
		{"invalid public_id", "bad_id", "CANARY_ABORT", "rb_events_public_id_fmt_ck"},
		{"invalid mode", "rbevt_0123456789abcdef0123456789", "BAD_MODE", "rb_events_mode_ck"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			_, _ = tx.ExecContext(ctx, queries.TestQuerySetPlatformScope)
			tenant := "rb-ck-" + uuid.NewString()[:8]
			_, _ = tx.ExecContext(ctx, queries.QueryUpsertTenantRef, tenant)
			_, err = tx.ExecContext(ctx, queries.TestQueryInsertInvalidEvent,
				tenant, uuid.NewString(), tc.pub, "svc-ck", "r-1", "aaaa1111", "bbbb2222", tc.mode, "DETECTED", "test",
			)
			if got := pgConstraintName(err); got != tc.want {
				t.Fatalf("want constraint %q, got %q (err=%v)", tc.want, got, err)
			}
		})
	}
	_ = time.Second
}
