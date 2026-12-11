package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
)

func patSkipOrFail(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("PLATFORM_AUDIT_TRAIL_REQUIRE_DB") == "1" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

func patOpenDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		patSkipOrFail(t, "DATABASE_URL is not set")
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		patSkipOrFail(t, "postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var ready bool
	row := pool.QueryRowContext(ctx, "SELECT to_regclass('platform_audit_trail.audit_events') IS NOT NULL AND EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_audit_trail')")
	if err = row.Scan(&ready); err != nil || !ready {
		patSkipOrFail(t, "platform_audit_trail schema or role not migrated: %v", err)
	}
	return pool
}

func TestTS01_PostgresRelayIdempotencyAndTenantIsolation(t *testing.T) {
	patConformRelayAndIsolation(t, patPostgresBackend(patOpenDB(t)))
}

func patExecAsApp(t *testing.T, pool *sql.DB, stmt string) error {
	t.Helper()
	b := patPostgresBackend(pool)
	tx, finish := b.begin(t, "tenant-guard")
	defer finish(false)
	_, err := tx.Exec(stmt)
	return err
}

func TestDC65_PostgresLedgerRejectsMutation(t *testing.T) {
	pool := patOpenDB(t)
	b := patPostgresBackend(pool)
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	if err := patRecord(t, svc, b, patValidEvent(t, "tenant-guard")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		"UPDATE platform_audit_trail.audit_events SET source = 'x'",
		"DELETE FROM platform_audit_trail.audit_events",
		"TRUNCATE platform_audit_trail.audit_events",
		"UPDATE platform_audit_trail.audit_outbox SET event_type = 'x'",
		"DELETE FROM platform_audit_trail.audit_outbox",
		"TRUNCATE platform_audit_trail.audit_outbox",
	}
	for _, stmt := range stmts {
		if err := patExecAsApp(t, pool, stmt); err == nil {
			t.Errorf("mutation was accepted: %s", stmt)
		}
	}
}

func TestDM102_PostgresTier0AtomicWithCallerTx(t *testing.T) {
	b := patPostgresBackend(patOpenDB(t))
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	ev := patValidEvent(t, "tenant-atomic")
	tx, finish := b.begin(t, ev.TenantID)
	if err := svc.Record(context.Background(), tx, ev); err != nil {
		t.Fatal(err)
	}
	finish(false)
	if err := patRecord(t, svc, b, ev); err != nil {
		t.Fatalf("rolled-back append must leave no row: %v", err)
	}
	if err := patRecord(t, svc, b, ev); !errors.Is(err, contracts.ErrDuplicateEvent) {
		t.Fatalf("committed append must exist exactly once: %v", err)
	}
}

const (
	patMigrationPasses  = 2
	patGUCTenant        = "tenant-leak"
	patSvcRole          = "svc_platform_audit_trail"
	patRLSViolationCode = "42501"
	patOutboxInsert     = "INSERT INTO platform_audit_trail.audit_outbox (id, tenant_id, aggregate_type, aggregate_id, event_type, schema_version, tier, payload, headers, occurred_at, occurred_at_ns) VALUES ($1, $2, 'agg', 'agg-1', $3, 'v1', $4, '{}'::jsonb, '{\"schema_version\":\"v1\"}'::jsonb, now(), 0)"
	patEventsInsert     = "INSERT INTO platform_audit_trail.audit_events (id, tenant_id, event_type, source, tier, actor_subject_id, action_verb, target_type, target_id, outcome_status, payload, headers, occurred_at, occurred_at_ns) VALUES ($1, $2, $3, 's', $4, 'a', 'v', 'tt', 'ti', $5, '{}'::jsonb, '{\"schema_version\":\"v1\"}'::jsonb, now(), 0)"
)

func TestTS20_MigrationsRunTwiceAreIdempotent(t *testing.T) {
	pool := patOpenDB(t)
	files, _ := filepath.Glob("../database/migrations/*.up.sql")
	sort.Strings(files)
	tx, err := pool.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for pass := 0; pass < patMigrationPasses; pass++ {
		for _, f := range files {
			raw, readErr := os.ReadFile(f)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if _, execErr := tx.Exec(string(raw)); execErr != nil {
				t.Fatalf("pass %d %s: %v", pass+1, f, execErr)
			}
		}
	}
}

func patInsertFails(t *testing.T, b patBackend, tenant, stmt string, args ...any) *pq.Error {
	t.Helper()
	tx, finish := b.begin(t, tenant)
	defer finish(false)
	_, err := tx.Exec(stmt, args...)
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		t.Fatalf("expected a postgres rejection, got %v", err)
	}
	return pqErr
}

func TestDC140_PostgresEachConstraintRejectsItsViolation(t *testing.T) {
	b := patPostgresBackend(patOpenDB(t))
	const tenant, evType = "tenant-ck", "x.audit.y.v1"
	cases := []struct {
		name, stmt, constraint, code string
		args                         []any
	}{
		{"outbox-id", patOutboxInsert, "audit_outbox_id_ck", "", []any{"", tenant, evType, 0}},
		{"outbox-type", patOutboxInsert, "audit_outbox_type_ck", "", []any{"i1", tenant, "", 0}},
		{"outbox-tier", patOutboxInsert, "audit_outbox_tier_ck", "", []any{"i1", tenant, evType, 2}},
		{"outbox-rls", patOutboxInsert, "", patRLSViolationCode, []any{"i1", "other-tenant", evType, 0}},
		{"events-id", patEventsInsert, "audit_events_id_ck", "", []any{"", tenant, evType, 0, contracts.OutcomeSuccess}},
		{"events-tier", patEventsInsert, "audit_events_tier_ck", "", []any{"i1", tenant, evType, 2, contracts.OutcomeSuccess}},
		{"events-outcome", patEventsInsert, "audit_events_outcome_ck", "", []any{"i1", tenant, evType, 0, "weird"}},
		{"events-rls", patEventsInsert, "", patRLSViolationCode, []any{"i1", "other-tenant", evType, 0, contracts.OutcomeSuccess}},
	}
	for _, c := range cases {
		got := patInsertFails(t, b, tenant, c.stmt, c.args...)
		if got.Constraint != c.constraint || (c.code != "" && string(got.Code) != c.code) {
			t.Errorf("%s: constraint=%q code=%s", c.name, got.Constraint, got.Code)
		}
	}
}

func TestDC140_PostgresPrimaryKeyRejectsDuplicate(t *testing.T) {
	b := patPostgresBackend(patOpenDB(t))
	tx, finish := b.begin(t, "tenant-pk")
	defer finish(false)
	args := []any{"pk1", "tenant-pk", "x.audit.y.v1", 0}
	if _, err := tx.Exec(patOutboxInsert, args...); err != nil {
		t.Fatal(err)
	}
	var pqErr *pq.Error
	if _, err := tx.Exec(patOutboxInsert, args...); !errors.As(err, &pqErr) || pqErr.Constraint != "audit_outbox_pk" {
		t.Fatalf("duplicate key must violate audit_outbox_pkey, got %v", err)
	}
}

func TestDC141_PostgresPooledConnectionDoesNotLeakTenantOrRole(t *testing.T) {
	pool := patOpenDB(t)
	pool.SetMaxOpenConns(1)
	b := patPostgresBackend(pool)
	_, finish := b.begin(t, patGUCTenant)
	finish(true)
	var tenant sql.NullString
	if err := pool.QueryRow("SELECT current_setting('app.current_tenant_id', true)").Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	if tenant.Valid && tenant.String != "" {
		t.Fatalf("tenant GUC leaked to the next borrower: %q", tenant.String)
	}
	var user string
	if err := pool.QueryRow("SELECT current_user").Scan(&user); err != nil || user == patSvcRole {
		t.Fatalf("service role leaked to the next borrower: %q %v", user, err)
	}
}
