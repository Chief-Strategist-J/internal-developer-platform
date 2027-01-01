/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT DATA CONTRACT & CONSTRAINT TEST SUITE (DC-70..76)

 1. Role:
    - Static SQL contract tests verify 20261210120000_create_slo_management_schema.{up,down}.sql
    for ENABLE+FORCE RLS, USING+WITH CHECK policies bound to app.current_tenant_id, zero platform bypass,
    tenant_ref ON DELETE RESTRICT FKs, composite PK/UK, FK indexes, zero ON DELETE CASCADE,
    named CHECK constraints, immutable ledgers, and least-privilege svc_slo_management grants.
    - Live PostgreSQL tests run inside rolled-back transactions to prove RLS isolation, least-privilege 42501
    rejections, slo_require_active_tenant_tg, named CHECK/FK/UK constraints, ledger immutability, and outbox.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
    - Skips live PG tests only when DB/schema is absent locally; fails when SLO_MANAGEMENT_REQUIRE_DB=1.
*/
package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/kernel"
)

var tenantScopedSLOTables = []string{
	"tenant_ref",
	"slo_definitions",
	"slo_evaluations",
	"slo_alert_dispatches",
	"error_budget_freezes",
	"budget_overrides",
	"slo_monthly_scorecards",
	"slo_outbox_events",
	"processed_events",
}

var tenantDataSLOTables = []string{
	"slo_definitions",
	"slo_evaluations",
	"slo_alert_dispatches",
	"error_budget_freezes",
	"budget_overrides",
	"slo_monthly_scorecards",
	"slo_outbox_events",
	"processed_events",
}

var publicIDSLOTables = []string{
	"slo_definitions",
	"slo_evaluations",
	"slo_alert_dispatches",
	"error_budget_freezes",
	"budget_overrides",
	"slo_monthly_scorecards",
}

func readSLOMigrationSQL(t *testing.T, suffix string) string {
	t.Helper()
	name := "20261210120000_create_slo_management_schema." + suffix + ".sql"
	raw, err := os.ReadFile(filepath.Join("..", "database", "migrations", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

func stripSQLComments(sqlText string) string {
	noBlock := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(sqlText, "")
	return regexp.MustCompile(`--[^\n]*`).ReplaceAllString(noBlock, "")
}

func TestSQLContract_RLSAndNoCascade(t *testing.T) {
	code := stripSQLComments(readSLOMigrationSQL(t, "up"))
	if strings.Contains(strings.ToUpper(code), "ON DELETE CASCADE") {
		t.Fatal("DC-18: migration contains forbidden ON DELETE CASCADE")
	}
	if strings.Contains(code, "app.statement_scope") || strings.Contains(code, "'platform'") {
		t.Fatal("DC-72: migration must not contain platform bypass in RLS policies")
	}
	for _, tbl := range tenantScopedSLOTables {
		assertSLOTableRLSPolicy(t, code, tbl)
	}
	down := stripSQLComments(readSLOMigrationSQL(t, "down"))
	if !strings.Contains(down, "DROP SCHEMA IF EXISTS slo_management") {
		t.Fatal("DC-117: down migration missing DROP SCHEMA slo_management")
	}
}

func assertSLOTableRLSPolicy(t *testing.T, code string, tbl string) {
	t.Helper()
	enableStmt := fmt.Sprintf("ALTER TABLE slo_management.%s ENABLE ROW LEVEL SECURITY", tbl)
	forceStmt := fmt.Sprintf("ALTER TABLE slo_management.%s FORCE ROW LEVEL SECURITY", tbl)
	if !strings.Contains(code, enableStmt) || !strings.Contains(code, forceStmt) {
		t.Fatalf("DC-72: table %s missing ENABLE/FORCE ROW LEVEL SECURITY", tbl)
	}
	pat := fmt.Sprintf(`(?is)CREATE\s+POLICY\s+\w+\s+ON\s+slo_management\.%s\s+USING\s*\([^;]*app\.current_tenant_id[^;]*\)\s+WITH\s+CHECK\s*\([^;]*app\.current_tenant_id[^;]*\)`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(pat).MatchString(code) {
		t.Fatalf("DC-72: table %s missing CREATE POLICY with USING and WITH CHECK bound to app.current_tenant_id", tbl)
	}
}

func TestSQLContract_KeysForeignKeysIndexesAndLeastPrivilege(t *testing.T) {
	code := stripSQLComments(readSLOMigrationSQL(t, "up"))
	for _, tbl := range tenantDataSLOTables {
		assertSLOTableFKAndTrigger(t, code, tbl)
	}
	for _, tbl := range publicIDSLOTables {
		pat := fmt.Sprintf(`(?is)CREATE\s+TABLE[^;]*slo_management\.%s\s*\(.*?UNIQUE\s*\(\s*tenant_id\s*,\s*public_id\s*\)`, regexp.QuoteMeta(tbl))
		if !regexp.MustCompile(pat).MatchString(code) {
			t.Fatalf("DC-22: table %s missing UNIQUE (tenant_id, public_id)", tbl)
		}
	}
	assertSLOFKIndexesDeclared(t, code)
	assertSLORoleAndGrants(t, code)
}

func assertSLOTableFKAndTrigger(t *testing.T, code string, tbl string) {
	t.Helper()
	fkPat := fmt.Sprintf(`(?is)CREATE\s+TABLE[^;]*slo_management\.%s\s*\(.*?PRIMARY\s+KEY\s*\(\s*tenant_id\s*,\s*id\s*\).*?FOREIGN\s+KEY\s*\(\s*tenant_id\s*\)\s+REFERENCES\s+slo_management\.tenant_ref\s*\(\s*tenant_id\s*\)\s+ON\s+DELETE\s+RESTRICT`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(fkPat).MatchString(code) {
		t.Fatalf("DC-71: table %s missing composite PK or tenant_ref FK ON DELETE RESTRICT", tbl)
	}
	tgPat := fmt.Sprintf(`(?is)CREATE\s+TRIGGER\s+slo_require_active_tenant_tg\s+BEFORE\s+INSERT\s+OR\s+UPDATE\s+ON\s+slo_management\.%s`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(tgPat).MatchString(code) {
		t.Fatalf("DC-71: table %s missing slo_require_active_tenant_tg trigger", tbl)
	}
}

func assertSLOFKIndexesDeclared(t *testing.T, code string) {
	t.Helper()
	required := []string{
		"idx_slo_evals_slo_fk",
		"idx_slo_dispatches_slo_fk",
		"idx_slo_dispatches_eval_fk",
		"idx_slo_freezes_slo_fk",
		"idx_slo_overrides_slo_fk",
	}
	for _, idx := range required {
		if !strings.Contains(code, idx) {
			t.Fatalf("DC-70: missing FK index %s", idx)
		}
	}
}

func assertSLORoleAndGrants(t *testing.T, code string) {
	t.Helper()
	if !regexp.MustCompile(`(?is)CREATE\s+ROLE\s+svc_slo_management\s+NOLOGIN\s+NOSUPERUSER\s+NOCREATEDB\s+NOCREATEROLE\s+NOBYPASSRLS`).MatchString(code) {
		t.Fatal("DC-74: svc_slo_management role must be NOLOGIN NOSUPERUSER NOBYPASSRLS")
	}
	if regexp.MustCompile(`(?i)\bGRANT\s+[^;]*\bDELETE\b[^;]*TO\s+svc_slo_management`).MatchString(code) {
		t.Fatal("DC-171: svc_slo_management must not hold DELETE privilege")
	}
	if !strings.Contains(code, "GRANT SELECT, INSERT ON slo_management.slo_evaluations TO svc_slo_management") {
		t.Fatal("DC-65: slo_evaluations must grant SELECT, INSERT only")
	}
	if !strings.Contains(code, "GRANT UPDATE (published_at) ON slo_management.slo_outbox_events TO svc_slo_management") {
		t.Fatal("DC-65: outbox table must restrict UPDATE to published_at only")
	}
	if !regexp.MustCompile(`(?is)CREATE\s+TRIGGER\s+slo_outbox_immutable_tg\s+BEFORE\s+UPDATE\s+OR\s+DELETE\s+ON\s+slo_management\.slo_outbox_events`).MatchString(code) {
		t.Fatal("DC-65: missing slo_outbox_immutable_tg trigger")
	}
}

func TestSQLContract_RequiredCheckConstraintsDeclared(t *testing.T) {
	code := stripSQLComments(readSLOMigrationSQL(t, "up"))
	required := []string{
		"slo_tenant_ref_id_ck", "slo_tenant_ref_status_ck", "slo_defs_dns_ck",
		"slo_defs_kind_ck", "slo_defs_target_ppm_ck", "slo_defs_window_days_ck",
		"slo_defs_freeze_mode_ck", "slo_defs_crd_family_ck", "slo_defs_status_ck",
		"slo_evals_counts_ck", "slo_evals_sli_ppm_ck", "slo_evals_budget_state_ck",
		"slo_evals_burn_class_ck", "slo_dispatches_channel_ck", "slo_dispatches_status_ck",
		"slo_freezes_mode_ck", "slo_freezes_status_ck", "slo_overrides_hash_ck",
		"slo_overrides_role_ck", "slo_overrides_status_ck", "slo_scorecards_period_ck",
		"slo_scorecards_counts_ck", "slo_outbox_payload_json_ck",
	}
	for _, name := range required {
		if !strings.Contains(code, "CONSTRAINT "+name+" CHECK") {
			t.Fatalf("DC-50: missing named CHECK constraint %s", name)
		}
	}
}

func openSLOManagementDB(t *testing.T) *sql.DB {
	t.Helper()
	requireDB := os.Getenv("SLO_MANAGEMENT_REQUIRE_DB") == "1"
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres@127.0.0.1:5432/idp_db?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		return skipOrFailSLODB(t, requireDB, "postgres unavailable: %v", err)
	}
	var reg sql.NullString
	if err := db.QueryRow(`SELECT to_regclass('slo_management.slo_definitions')`).Scan(&reg); err != nil || !reg.Valid {
		_ = db.Close()
		return skipOrFailSLODB(t, requireDB, "slo_management schema not migrated (err=%v)", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func skipOrFailSLODB(t *testing.T, requireDB bool, format string, args ...any) *sql.DB {
	t.Helper()
	if requireDB {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
	return nil
}

func beginSLOTestTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

type sloFixtureSeed struct {
	tenant string
	tag    string
	sloID  string
	evalID string
	outID  string
}

func seedSLOTenantFixtureTx(t *testing.T, tx *sql.Tx, tenant string, tag string) (string, string, string) {
	t.Helper()
	f := sloFixtureSeed{tenant: tenant, tag: tag, sloID: uuid.NewString(), evalID: uuid.NewString(), outID: uuid.NewString()}
	execSLOMust(t, tx, `INSERT INTO slo_management.tenant_ref (tenant_id, status) VALUES ($1, 'ACTIVE')`, tenant)
	execSLOMust(t, tx, `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family, status) VALUES ($1, $2, $3, $4, 'ns-1', 'plat', 'avail', 'AVAILABILITY', 999000, 30, 'good_q', 'tot_q', 100, 5, 'ENFORCE', 'SLOTH', 'ACTIVE')`, tenant, f.sloID, "slo_"+tag, "svc-"+tag)
	execSLOMust(t, tx, `INSERT INTO slo_management.slo_evaluations (tenant_id, id, public_id, slo_id, service_name, total_requests, consumed_errors, allowable_errors, sli_ppm, remaining_budget_ppm, budget_state, burn_classification, evaluated_at) VALUES ($1, $2, $3, $4, $5, 10000, 1, 10, 999900, 900000, 'BUDGET_CALCULATED', 'OK', NOW())`, tenant, f.evalID, "eval_"+tag, f.sloID, "svc-"+tag)
	seedSLOChildRowsTx(t, tx, f)
	return f.sloID, f.evalID, f.outID
}

func seedSLOChildRowsTx(t *testing.T, tx *sql.Tx, f sloFixtureSeed) {
	t.Helper()
	execSLOMust(t, tx, `INSERT INTO slo_management.slo_alert_dispatches (tenant_id, id, public_id, slo_id, evaluation_id, idempotency_key, channel, severity, burn_rate_milli, sla_minutes, status) VALUES ($1, $2, $3, $4, $5, $6, 'PAGERDUTY', 'CRITICAL_BURN', 14400, 5, 'PENDING')`, f.tenant, uuid.NewString(), "dsp_"+f.tag, f.sloID, f.evalID, "idem-"+f.tag)
	execSLOMust(t, tx, `INSERT INTO slo_management.error_budget_freezes (tenant_id, id, public_id, slo_id, service_name, freeze_mode, remaining_budget_ppm, status, activated_at) VALUES ($1, $2, $3, $4, $5, 'ENFORCE', 0, 'ACTIVE', NOW())`, f.tenant, uuid.NewString(), "frz_"+f.tag, f.sloID, "svc-"+f.tag)
	execSLOMust(t, tx, `INSERT INTO slo_management.budget_overrides (tenant_id, id, public_id, slo_id, service_name, override_token_hash, approved_by, approver_role, justification, expires_at) VALUES ($1, $2, $3, $4, $5, $6, 'vp-alice', 'VP_ENGINEERING', 'emergency release', NOW() + interval '1 hour')`, f.tenant, uuid.NewString(), "ovr_"+f.tag, f.sloID, "svc-"+f.tag, strings.Repeat("a", 64))
	execSLOMust(t, tx, `INSERT INTO slo_management.slo_monthly_scorecards (tenant_id, id, public_id, period_month, service_count, met_count, breached_count, entries_json, generated_at) VALUES ($1, $2, $3, '2026-12', 1, 1, 0, '[]'::jsonb, NOW())`, f.tenant, uuid.NewString(), "sc_"+f.tag)
	execSLOMust(t, tx, `INSERT INTO slo_management.slo_outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1, $2, 'slo_definitions', $3, 'slo-management.slo.lifecycle.v1', '{"subject":"slo"}')`, f.tenant, f.outID, f.sloID)
	execSLOMust(t, tx, `INSERT INTO slo_management.processed_events (tenant_id, id, event_id, event_type) VALUES ($1, $2, $3, 'slo-management.slo.lifecycle.v1')`, f.tenant, uuid.NewString(), "evt-"+f.tag)
}

func execSLOMust(t *testing.T, tx *sql.Tx, query string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(query, args...); err != nil {
		t.Fatalf("exec failed: %v\nquery: %s", err, query)
	}
}

func trySLOExec(t *testing.T, tx *sql.Tx, query string, args ...any) error {
	t.Helper()
	execSLOMust(t, tx, "SAVEPOINT try")
	_, err := tx.Exec(query, args...)
	if err != nil {
		execSLOMust(t, tx, "ROLLBACK TO SAVEPOINT try")
	}
	return err
}

func isSLOPGCode(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}

func sloPGConstraint(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Constraint
	}
	return ""
}

func TestPostgres_RLSTenantIsolationAndLeastPrivilege(t *testing.T) {
	db := openSLOManagementDB(t)
	tx := beginSLOTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenantA, tenantB := "rls-a-"+suffix, "rls-b-"+suffix
	seedSLOTenantFixtureTx(t, tx, tenantA, "a-"+suffix)
	seedSLOTenantFixtureTx(t, tx, tenantB, "b-"+suffix)
	execSLOMust(t, tx, `SET LOCAL ROLE svc_slo_management`)
	assertSLOUnsetTenantFailsClosed(t, tx, tenantA)
	execSLOMust(t, tx, `SELECT set_config('app.current_tenant_id', $1, true)`, tenantA)
	assertSLOTenantASeesOnlyOwnRows(t, tx)
	assertSLOTenantBCrossWriteAndPrivilegesBlocked(t, tx, tenantB)
}

func trySLOCountQuery(t *testing.T, tx *sql.Tx, query string) (int, error) {
	t.Helper()
	execSLOMust(t, tx, "SAVEPOINT try_count")
	var n int
	err := tx.QueryRow(query).Scan(&n)
	if err != nil {
		execSLOMust(t, tx, "ROLLBACK TO SAVEPOINT try_count")
	}
	return n, err
}

func assertSLOUnsetTenantFailsClosed(t *testing.T, tx *sql.Tx, tenantA string) {
	t.Helper()
	execSLOMust(t, tx, `SELECT set_config('app.current_tenant_id', '', true)`)
	for _, tbl := range tenantScopedSLOTables {
		n, err := trySLOCountQuery(t, tx, "SELECT count(*) FROM slo_management."+tbl)
		if err != nil && !isSLOPGCode(err, "22023") && !isSLOPGCode(err, "42704") {
			t.Fatalf("count %s without tenant: %v", tbl, err)
		}
		if err == nil && n != 0 {
			t.Fatalf("DC-73: unset tenant read %d rows from %s", n, tbl)
		}
	}
	err := trySLOExec(t, tx, `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, $2, $3, 'svc-x', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, tenantA, uuid.NewString(), "pub_"+uuid.NewString()[:8])
	if !isSLOPGCode(err, "42501") && !isSLOPGCode(err, "P0001") && !isSLOPGCode(err, "22023") && !isSLOPGCode(err, "42704") {
		t.Fatalf("DC-73: expected rejection of unset tenant insert, got %v", err)
	}
}

func assertSLOTenantASeesOnlyOwnRows(t *testing.T, tx *sql.Tx) {
	t.Helper()
	for _, tbl := range tenantScopedSLOTables {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM slo_management." + tbl).Scan(&n); err != nil {
			t.Fatalf("count %s as tenantA: %v", tbl, err)
		}
		if n != 1 {
			t.Fatalf("DC-72: tenantA expected 1 row in %s, saw %d", tbl, n)
		}
	}
}

func assertSLOTenantBCrossWriteAndPrivilegesBlocked(t *testing.T, tx *sql.Tx, tenantB string) {
	t.Helper()
	err := trySLOExec(t, tx, `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, $2, $3, 'svc-y', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, tenantB, uuid.NewString(), "pub_x_"+uuid.NewString()[:6])
	if !isSLOPGCode(err, "42501") && !isSLOPGCode(err, "P0001") {
		t.Fatalf("DC-72: cross-tenant insert must fail with 42501, got %v", err)
	}
	if err := trySLOExec(t, tx, `DELETE FROM slo_management.slo_definitions`); !isSLOPGCode(err, "42501") {
		t.Fatalf("DC-171: svc_slo_management DELETE must fail with 42501, got %v", err)
	}
	if err := trySLOExec(t, tx, `UPDATE slo_management.slo_evaluations SET consumed_errors = 99`); !isSLOPGCode(err, "42501") {
		t.Fatalf("DC-65: svc_slo_management UPDATE on slo_evaluations must fail with 42501, got %v", err)
	}
	if err := trySLOExec(t, tx, `UPDATE slo_management.slo_outbox_events SET event_type = 'tampered'`); !isSLOPGCode(err, "42501") {
		t.Fatalf("DC-65: outbox event_type update must fail with 42501, got %v", err)
	}
}

func TestPostgres_TenantRefRestrictAndActiveGuard(t *testing.T) {
	db := openSLOManagementDB(t)
	tx := beginSLOTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenant := "guard-" + suffix
	seedSLOTenantFixtureTx(t, tx, tenant, suffix)
	if err := trySLOExec(t, tx, `DELETE FROM slo_management.tenant_ref WHERE tenant_id = $1`, tenant); sloPGConstraint(err) != "slo_defs_tenant_fk" {
		t.Fatalf("DC-71: expected slo_defs_tenant_fk on tenant delete, got %q (%v)", sloPGConstraint(err), err)
	}
	execSLOMust(t, tx, `UPDATE slo_management.tenant_ref SET status = 'SUSPENDED' WHERE tenant_id = $1`, tenant)
	err := trySLOExec(t, tx, `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, $2, $3, 'svc-2', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, tenant, uuid.NewString(), "pub_s_"+suffix)
	if err == nil || !strings.Contains(err.Error(), "is not ACTIVE") {
		t.Fatalf("DC-71: expected slo_require_active_tenant_tg rejection for SUSPENDED tenant, got %v", err)
	}
	errMissing := trySLOExec(t, tx, `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, $2, $3, 'svc-3', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, "missing-"+suffix, uuid.NewString(), "pub_m_"+suffix)
	if errMissing == nil || !strings.Contains(errMissing.Error(), "MISSING") {
		t.Fatalf("DC-71: expected slo_require_active_tenant_tg rejection for missing tenant, got %v", errMissing)
	}
}

type sloNegCase struct {
	name   string
	sql    string
	useSLO bool
	want   string
}

func TestPostgres_NegativeConstraintChecks(t *testing.T) {
	db := openSLOManagementDB(t)
	runSLODefConstraintNegatives(t, db)
	runSLOLedgerAndOverrideConstraintNegatives(t, db)
}

func runSLODefConstraintNegatives(t *testing.T, db *sql.DB) {
	t.Helper()
	cases := []sloNegCase{
		{"tenant_ref blank id", `INSERT INTO slo_management.tenant_ref (tenant_id, status) VALUES (' ', 'ACTIVE')`, false, "slo_tenant_ref_id_ck"},
		{"tenant_ref bad status", `INSERT INTO slo_management.tenant_ref (tenant_id, status) VALUES ('t-bad', 'BOGUS')`, false, "slo_tenant_ref_status_ck"},
		{"bad dns service_name", `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, 's1', 'sp1', 'Bad_Svc!', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, false, "slo_defs_dns_ck"},
		{"target_ppm out of bounds", `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, 's2', 'sp2', 'good-svc', 'ns', 'g', 'n', 'AVAILABILITY', 1000000, 30, 'g', 't', 100, 5, 'ENFORCE', 'SLOTH')`, false, "slo_defs_target_ppm_ck"},
		{"bad freeze mode", `INSERT INTO slo_management.slo_definitions (tenant_id, id, public_id, service_name, namespace, owner_group, name, sli_kind, target_ppm, window_days, good_events_query, total_events_query, min_traffic_floor, min_absolute_error_count, freeze_mode, crd_family) VALUES ($1, 's3', 'sp3', 'good-svc', 'ns', 'g', 'n', 'AVAILABILITY', 999000, 30, 'g', 't', 100, 5, 'BYPASS', 'SLOTH')`, false, "slo_defs_freeze_mode_ck"},
	}
	for _, tc := range cases {
		runSLONegCase(t, db, tc)
	}
}

func runSLOLedgerAndOverrideConstraintNegatives(t *testing.T, db *sql.DB) {
	t.Helper()
	cases := []sloNegCase{
		{"missing slo fk on eval", `INSERT INTO slo_management.slo_evaluations (tenant_id, id, public_id, slo_id, service_name, total_requests, consumed_errors, allowable_errors, sli_ppm, remaining_budget_ppm, budget_state, burn_classification, evaluated_at) VALUES ($1, 'e1', 'ep1', 'no-such-slo', 'svc', 10, 0, 1, 1000000, 1000000, 'BUDGET_CALCULATED', 'OK', NOW())`, false, "slo_evals_slo_fk"},
		{"bad dispatch status", `INSERT INTO slo_management.slo_alert_dispatches (tenant_id, id, public_id, slo_id, evaluation_id, idempotency_key, channel, severity, burn_rate_milli, status) VALUES ($1, 'd1', 'dp1', $2, 'no-eval', 'ik1', 'PAGERDUTY', 'CRITICAL_BURN', 14400, 'BOGUS')`, true, "slo_dispatches_status_ck"},
		{"bad override token hash", `INSERT INTO slo_management.budget_overrides (tenant_id, id, public_id, slo_id, service_name, override_token_hash, approved_by, approver_role, justification, expires_at) VALUES ($1, 'o1', 'op1', $2, 'svc', 'not-sha256-hex', 'vp', 'VP_ENGINEERING', 'why', NOW())`, true, "slo_overrides_hash_ck"},
		{"bad override role", `INSERT INTO slo_management.budget_overrides (tenant_id, id, public_id, slo_id, service_name, override_token_hash, approved_by, approver_role, justification, expires_at) VALUES ($1, 'o2', 'op2', $2, 'svc', '` + strings.Repeat("b", 64) + `', 'dev', 'DEVELOPER', 'why', NOW())`, true, "slo_overrides_role_ck"},
		{"scorecard sum mismatch", `INSERT INTO slo_management.slo_monthly_scorecards (tenant_id, id, public_id, period_month, service_count, met_count, breached_count, entries_json, generated_at) VALUES ($1, 'sc1', 'scp1', '2026-11', 2, 1, 0, '[]'::jsonb, NOW())`, false, "slo_scorecards_counts_ck"},
		{"outbox array json", `INSERT INTO slo_management.slo_outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1, 'ob1', 'slo_definitions', 'a1', 'evt', '[]'::jsonb)`, false, "slo_outbox_payload_json_ck"},
	}
	for _, tc := range cases {
		runSLONegCase(t, db, tc)
	}
}

func runSLONegCase(t *testing.T, db *sql.DB, tc sloNegCase) {
	t.Helper()
	t.Run(tc.name, func(t *testing.T) {
		tx := beginSLOTestTx(t, db)
		ten := "ck-" + uuid.NewString()[:8]
		if strings.Contains(tc.sql, "tenant_ref") {
			_, err := tx.Exec(tc.sql)
			assertSLOConstraintMatch(t, tc.want, err)
			return
		}
		sloID, _, _ := seedSLOTenantFixtureTx(t, tx, ten, uuid.NewString()[:6])
		var err error
		if tc.useSLO {
			_, err = tx.Exec(tc.sql, ten, sloID)
		} else {
			_, err = tx.Exec(tc.sql, ten)
		}
		assertSLOConstraintMatch(t, tc.want, err)
	})
}

func assertSLOConstraintMatch(t *testing.T, want string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected constraint %q, but statement succeeded", want)
	}
	if got := sloPGConstraint(err); got != want {
		t.Fatalf("expected constraint %q, got %q (err=%v)", want, got, err)
	}
}

func TestPostgres_LedgerOutboxImmutabilityAndVersionTriggers(t *testing.T) {
	db := openSLOManagementDB(t)
	tx := beginSLOTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenant := "trg-" + suffix
	sloID, evalID, outID := seedSLOTenantFixtureTx(t, tx, tenant, suffix)
	if err := trySLOExec(t, tx, `UPDATE slo_management.slo_evaluations SET consumed_errors = 999 WHERE tenant_id = $1 AND id = $2`, tenant, evalID); err == nil {
		t.Fatal("DC-65: UPDATE on slo_evaluations must be rejected by slo_evals_immutable_tg")
	}
	if err := trySLOExec(t, tx, `DELETE FROM slo_management.slo_outbox_events WHERE tenant_id = $1 AND id = $2`, tenant, outID); err == nil {
		t.Fatal("DC-65: DELETE on outbox must be rejected by slo_outbox_immutable_tg")
	}
	execSLOMust(t, tx, `UPDATE slo_management.slo_outbox_events SET published_at = NOW() WHERE tenant_id = $1 AND id = $2`, tenant, outID)
	if err := trySLOExec(t, tx, `UPDATE slo_management.slo_outbox_events SET published_at = NOW() WHERE tenant_id = $1 AND id = $2`, tenant, outID); err == nil {
		t.Fatal("DC-65: setting published_at twice must be rejected by slo_outbox_immutable_tg")
	}
	if err := trySLOExec(t, tx, `UPDATE slo_management.slo_definitions SET status = 'RETIRED', version = 99 WHERE tenant_id = $1 AND id = $2`, tenant, sloID); err == nil {
		t.Fatal("DC-62: stale version update must be rejected by slo_defs_ver_tg")
	}
}

func TestPostgres_RepositoryAdapterRoundTripAndRLSIsolation(t *testing.T) {
	db := openSLOManagementDB(t)
	repo := adapters.NewPostgresSLORepositoryAdapter(db)
	ctx := context.Background()
	tenantA, tenantB := "pg-slo-a-"+uuid.NewString()[:8], "pg-slo-b-"+uuid.NewString()[:8]
	t.Cleanup(func() { cleanupSLORepoTestTenants(db, tenantA, tenantB) })
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := repo.UpsertTenantRef(ctx, tenantA, "ACTIVE", now); err != nil {
		t.Fatalf("upsert tenant ref: %v", err)
	}
	slo := compliantSLODefinition()
	slo.TenantID, slo.ID, slo.PublicID = tenantA, uuid.NewString(), "slo_"+uuid.NewString()[:8]
	slo.Status, slo.Version, slo.CreatedAt, slo.UpdatedAt = contracts.SLOStatusDraft, 1, now, now
	evt := contracts.OutboxEvent{ID: uuid.NewString(), TenantID: tenantA, AggregateType: "slo_definitions", AggregateID: slo.ID, AggregateVersion: 1, EventType: "slo-management.slo.lifecycle.v1", SchemaVersion: "v1", PayloadJSON: `{"subject":"slo"}`, OccurredAt: now}
	if err := repo.CreateSLODefinitionWithOutbox(ctx, slo, evt); err != nil {
		t.Fatalf("create slo with outbox: %v", err)
	}
	got, err := repo.GetSLODefinitionByID(ctx, tenantA, slo.ID)
	if err != nil || got.PublicID != slo.PublicID {
		t.Fatalf("get slo roundtrip failed: got=%+v err=%v", got, err)
	}
	if _, err := repo.GetSLODefinitionByID(ctx, tenantB, slo.ID); !isSLOPortKindErr(err, kernel.PortErrorNotFound) {
		t.Fatalf("expected PortErrorNotFound for cross-tenant lookup, got %v", err)
	}
}

func TestBRSLO01_BaselineReadsAreEmptyNotErrors(t *testing.T) {
	repo := adapters.NewPostgresSLORepositoryAdapter(openSLOManagementDB(t))
	ctx, tenant := context.Background(), "pg-slo-c-"+uuid.NewString()[:8]
	before, err := repo.GetEvaluationBefore(ctx, tenant, uuid.NewString(), time.Now())
	if err != nil || before != nil {
		t.Fatalf("want no evaluation and no error, got %+v %v", before, err)
	}
	card, err := repo.GetScorecardByMonth(ctx, tenant, "2026-12")
	if err != nil || card != nil {
		t.Fatalf("want no scorecard and no error, got %+v %v", card, err)
	}
}

func isSLOPortKindErr(err error, kind kernel.PortErrorKind) bool {
	var pe *kernel.PortError
	return errors.As(err, &pe) && pe.Kind == kind
}

func cleanupSLORepoTestTenants(db *sql.DB, tenantA string, tenantB string) {
	_, _ = db.Exec(`DELETE FROM slo_management.slo_outbox_events WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
	_, _ = db.Exec(`DELETE FROM slo_management.slo_definitions WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
	_, _ = db.Exec(`DELETE FROM slo_management.tenant_ref WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
}
