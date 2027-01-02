/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES DATA CONTRACT & CONSTRAINT TEST SUITE (DC-70..76, Part XIV)

 1. Role:
    - Static SQL contract tests always verify 20261209140000_create_service_templates_schema.{up,down}.sql
    for ENABLE/FORCE RLS, USING+WITH CHECK policies bound to app.current_tenant_id, zero platform bypass,
    tenant_ref ON DELETE RESTRICT FKs, composite (tenant_id, public_id) uniqueness, zero ON DELETE CASCADE,
    and least-privilege svc_service_templates grants.
    - Live PostgreSQL tests run inside rolled-back transactions against migrated schema to prove RLS isolation,
    least-privilege 42501 rejections, st_require_active_tenant_tg, named CHECK/FK/UK constraints, and
    outbox/version triggers.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 lines and <= 5 params per function.
    - Skips live PG tests only when DB/schema is absent locally; fails when SERVICE_TEMPLATES_REQUIRE_DB=1.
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

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/kernel"
)

var tenantScopedSTTables = []string{
	"tenant_ref",
	"service_templates",
	"template_instantiations",
	"template_lineage",
	"template_upgrade_prs",
	"template_outbox_events",
}

var tenantDataSTTables = []string{
	"service_templates",
	"template_instantiations",
	"template_lineage",
	"template_upgrade_prs",
	"template_outbox_events",
}

var publicIDSTTables = []string{
	"service_templates",
	"template_instantiations",
	"template_lineage",
	"template_upgrade_prs",
}

func readMigrationSQL(t *testing.T, suffix string) string {
	t.Helper()
	name := "20261209140000_create_service_templates_schema." + suffix + ".sql"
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
	code := stripSQLComments(readMigrationSQL(t, "up"))
	upper := strings.ToUpper(code)
	if strings.Contains(upper, "ON DELETE CASCADE") {
		t.Fatal("DC-18: migration contains forbidden ON DELETE CASCADE")
	}
	if strings.Contains(code, "app.statement_scope") || strings.Contains(code, "'platform'") {
		t.Fatal("DC-72: migration must not contain platform bypass in RLS policies")
	}
	for _, tbl := range tenantScopedSTTables {
		assertTableRLSPolicy(t, code, tbl)
	}
	down := stripSQLComments(readMigrationSQL(t, "down"))
	if !strings.Contains(down, "DROP SCHEMA IF EXISTS service_templates") {
		t.Fatal("DC-117: down migration missing DROP SCHEMA service_templates")
	}
}

func assertTableRLSPolicy(t *testing.T, code string, tbl string) {
	t.Helper()
	enableStmt := fmt.Sprintf("ALTER TABLE service_templates.%s ENABLE ROW LEVEL SECURITY", tbl)
	forceStmt := fmt.Sprintf("ALTER TABLE service_templates.%s FORCE ROW LEVEL SECURITY", tbl)
	if !strings.Contains(code, enableStmt) || !strings.Contains(code, forceStmt) {
		t.Fatalf("DC-72: table %s missing ENABLE/FORCE ROW LEVEL SECURITY", tbl)
	}
	pat := fmt.Sprintf(`(?is)CREATE\s+POLICY\s+\w+\s+ON\s+service_templates\.%s\s+USING\s*\([^;]*app\.current_tenant_id[^;]*\)\s+WITH\s+CHECK\s*\([^;]*app\.current_tenant_id[^;]*\)`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(pat).MatchString(code) {
		t.Fatalf("DC-72: table %s missing CREATE POLICY with USING and WITH CHECK bound to app.current_tenant_id", tbl)
	}
}

func TestSQLContract_KeysForeignKeysAndLeastPrivilege(t *testing.T) {
	code := stripSQLComments(readMigrationSQL(t, "up"))
	for _, tbl := range tenantDataSTTables {
		assertTableFKAndTrigger(t, code, tbl)
	}
	for _, tbl := range publicIDSTTables {
		if !strings.Contains(code, "UNIQUE (tenant_id, public_id)") {
			t.Fatalf("DC-22: %s missing composite UNIQUE (tenant_id, public_id)", tbl)
		}
		pat := fmt.Sprintf(`(?is)CREATE\s+TABLE[^;]*service_templates\.%s\s*\(.*?UNIQUE\s*\(\s*tenant_id\s*,\s*public_id\s*\)`, regexp.QuoteMeta(tbl))
		if !regexp.MustCompile(pat).MatchString(code) {
			t.Fatalf("DC-22: table %s missing UNIQUE (tenant_id, public_id)", tbl)
		}
	}
	assertRoleAndGrants(t, code)
}

func assertTableFKAndTrigger(t *testing.T, code string, tbl string) {
	t.Helper()
	fkPat := fmt.Sprintf(`(?is)CREATE\s+TABLE[^;]*service_templates\.%s\s*\(.*?PRIMARY\s+KEY\s*\(\s*tenant_id\s*,\s*id\s*\).*?FOREIGN\s+KEY\s*\(\s*tenant_id\s*\)\s+REFERENCES\s+service_templates\.tenant_ref\s*\(\s*tenant_id\s*\)\s+ON\s+DELETE\s+RESTRICT`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(fkPat).MatchString(code) {
		t.Fatalf("DC-71: table %s missing composite PK or tenant_ref FK ON DELETE RESTRICT", tbl)
	}
	tgPat := fmt.Sprintf(`(?is)CREATE\s+TRIGGER\s+st_require_active_tenant_tg\s+BEFORE\s+INSERT\s+OR\s+UPDATE\s+ON\s+service_templates\.%s`, regexp.QuoteMeta(tbl))
	if !regexp.MustCompile(tgPat).MatchString(code) {
		t.Fatalf("DC-71: table %s missing st_require_active_tenant_tg trigger", tbl)
	}
}

func TestSQLContract_RequiredCheckConstraintsDeclared(t *testing.T) {
	code := stripSQLComments(readMigrationSQL(t, "up"))
	required := []string{
		"st_templates_semver_ck", "st_templates_variant_ck", "st_templates_status_ck",
		"st_templates_spec_json_ck", "st_instantiations_dns_ck", "st_instantiations_req_by_ck",
		"st_instantiations_answers_json_ck", "st_lineage_digest_ck", "st_lineage_answers_json_ck",
		"st_upgrades_class_ck", "st_upgrades_status_ck", "st_upgrades_conflicts_json_ck",
		"st_outbox_payload_json_ck",
	}
	for _, name := range required {
		if !strings.Contains(code, "CONSTRAINT "+name+" CHECK") {
			t.Fatalf("DC-50: missing named CHECK constraint %s", name)
		}
	}
}

func assertRoleAndGrants(t *testing.T, code string) {
	t.Helper()
	if !regexp.MustCompile(`(?is)CREATE\s+ROLE\s+svc_service_templates\s+NOLOGIN\s+NOSUPERUSER\s+NOCREATEDB\s+NOCREATEROLE\s+NOBYPASSRLS`).MatchString(code) {
		t.Fatal("DC-74: svc_service_templates role must be NOLOGIN NOSUPERUSER NOBYPASSRLS")
	}
	if regexp.MustCompile(`(?i)\bGRANT\s+[^;]*\bDELETE\b[^;]*TO\s+svc_service_templates`).MatchString(code) {
		t.Fatal("DC-171: svc_service_templates must not hold DELETE privilege")
	}
	if !strings.Contains(code, "GRANT UPDATE (published_at) ON service_templates.template_outbox_events TO svc_service_templates") {
		t.Fatal("DC-65: outbox table must restrict UPDATE to published_at only")
	}
	if !regexp.MustCompile(`(?is)CREATE\s+TRIGGER\s+st_outbox_immutable_tg\s+BEFORE\s+UPDATE\s+OR\s+DELETE\s+ON\s+service_templates\.template_outbox_events`).MatchString(code) {
		t.Fatal("DC-65: missing st_outbox_immutable_tg trigger")
	}
}

func openServiceTemplatesDB(t *testing.T) *sql.DB {
	t.Helper()
	requireDB := os.Getenv("SERVICE_TEMPLATES_REQUIRE_DB") == "1"
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres@127.0.0.1:5432/idp_db?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		return skipOrFailDB(t, requireDB, "postgres unavailable: %v", err)
	}
	var reg sql.NullString
	if err := db.QueryRow(`SELECT to_regclass('service_templates.service_templates')`).Scan(&reg); err != nil || !reg.Valid {
		_ = db.Close()
		return skipOrFailDB(t, requireDB, "service_templates schema not migrated (err=%v)", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func skipOrFailDB(t *testing.T, requireDB bool, format string, args ...any) *sql.DB {
	t.Helper()
	if requireDB {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
	return nil
}

func beginTestTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func seedTenantFixtureTx(t *testing.T, tx *sql.Tx, tenant string, tag string) (string, string, string) {
	t.Helper()
	tplID := uuid.NewString()
	linID := uuid.NewString()
	outID := uuid.NewString()
	execMust(t, tx, `INSERT INTO service_templates.tenant_ref (tenant_id, status) VALUES ($1, 'ACTIVE')`, tenant)
	execMust(t, tx, `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, $2, $3, 'tpl-go', 'Go Svc', 'go-1.26', 'STATELESS', 'v1.0.0', 'abc123', 'sig', 'key-1', 'plat', 'https://git.internal/t.git', 'pol-1')`, tenant, tplID, "tpl_"+tag)
	execMust(t, tx, `INSERT INTO service_templates.template_instantiations (tenant_id, id, public_id, idempotency_key, template_version_id, template_id, template_semver, template_sha, service_name, namespace, owner_group, requested_by, cost_center) VALUES ($1, $2, $3, $4, $5, 'tpl-go', 'v1.0.0', 'abc123', $6, 'ns-1', 'grp', 'alice', 'cc-1')`, tenant, uuid.NewString(), "scaf_"+tag, "idem-"+tag, tplID, "svc-"+tag)
	execMust(t, tx, `INSERT INTO service_templates.template_lineage (tenant_id, id, public_id, service_name, namespace, owner_group, template_id, template_version_id, template_version, template_commit_sha, generator_version, parameters_digest, repo_url, scaffolded_at) VALUES ($1, $2, $3, $4, 'ns-1', 'grp', 'tpl-go', $5, 'v1.0.0', 'abc123', '1.18.0', $6, 'https://git.internal/s.git', NOW())`, tenant, linID, "lin_"+tag, "svc-"+tag, tplID, "sha256:"+strings.Repeat("a", 64))
	execMust(t, tx, `INSERT INTO service_templates.template_upgrade_prs (tenant_id, id, public_id, lineage_id, service_name, from_version, to_version, upgrade_class, sla_deadline, branch_name) VALUES ($1, $2, $3, $4, $5, 'v1.0.0', 'v1.1.0', 'ROUTINE', NOW(), 'chore/upg')`, tenant, uuid.NewString(), "upg_"+tag, linID, "svc-"+tag)
	execMust(t, tx, `INSERT INTO service_templates.template_outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1, $2, 'service_templates', $3, 'service-templates.template.published.v1', '{"subject":"tpl"}')`, tenant, outID, tplID)
	return tplID, linID, outID
}

func execMust(t *testing.T, tx *sql.Tx, query string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(query, args...); err != nil {
		t.Fatalf("exec failed: %v\nquery: %s", err, query)
	}
}

func isPGCode(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}

func pgConstraint(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Constraint
	}
	return ""
}

func TestPostgres_RLSTenantIsolationAndLeastPrivilege(t *testing.T) {
	db := openServiceTemplatesDB(t)
	tx := beginTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenantA, tenantB := "rls-a-"+suffix, "rls-b-"+suffix
	seedTenantFixtureTx(t, tx, tenantA, "a-"+suffix)
	tplB, _, outB := seedTenantFixtureTx(t, tx, tenantB, "b-"+suffix)
	execMust(t, tx, `SET LOCAL ROLE svc_service_templates`)
	assertUnsetTenantFailsClosed(t, tx, tenantA)
	execMust(t, tx, `SELECT set_config('app.current_tenant_id', $1, true)`, tenantA)
	assertTenantASeesOnlyOwnRows(t, tx)
	assertTenantBCrossWriteAndDeleteBlocked(t, tx, tenantB, tplB, outB)
}

// tryExec runs a statement expected to fail inside a savepoint so the transaction stays usable.
func tryExec(t *testing.T, tx *sql.Tx, query string, args ...any) error {
	t.Helper()
	execMust(t, tx, "SAVEPOINT try")
	_, err := tx.Exec(query, args...)
	if err != nil {
		execMust(t, tx, "ROLLBACK TO SAVEPOINT try")
	}
	return err
}

func tryCountQuery(t *testing.T, tx *sql.Tx, query string) (int, error) {
	t.Helper()
	execMust(t, tx, "SAVEPOINT try_count")
	var n int
	err := tx.QueryRow(query).Scan(&n)
	if err != nil {
		execMust(t, tx, "ROLLBACK TO SAVEPOINT try_count")
	}
	return n, err
}

func assertUnsetTenantFailsClosed(t *testing.T, tx *sql.Tx, tenantA string) {
	t.Helper()
	execMust(t, tx, `SELECT set_config('app.current_tenant_id', '', true)`)
	for _, tbl := range tenantScopedSTTables {
		n, err := tryCountQuery(t, tx, "SELECT count(*) FROM service_templates."+tbl)
		if err != nil && !isPGCode(err, "22023") && !isPGCode(err, "42704") {
			t.Fatalf("count %s without tenant: %v", tbl, err)
		}
		if err == nil && n != 0 {
			t.Fatalf("DC-73: unset tenant read %d rows from %s", n, tbl)
		}
	}
	err := tryExec(t, tx, `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, $2, $3, 't', 'n', 'go', 'STATELESS', 'v1.0.0', 's', 'sig', 'k', 'g', 'u', 'p')`, tenantA, uuid.NewString(), "pub_"+uuid.NewString()[:8])
	if !isPGCode(err, "42501") && !isPGCode(err, "P0001") && !isPGCode(err, "22023") && !isPGCode(err, "42704") {
		t.Fatalf("DC-73: expected rejection of unset tenant insert, got %v", err)
	}
}

func assertTenantASeesOnlyOwnRows(t *testing.T, tx *sql.Tx) {
	t.Helper()
	for _, tbl := range tenantScopedSTTables {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM service_templates." + tbl).Scan(&n); err != nil {
			t.Fatalf("count %s as tenantA: %v", tbl, err)
		}
		if n != 1 {
			t.Fatalf("DC-72: tenantA expected 1 row in %s, saw %d", tbl, n)
		}
	}
}

func assertTenantBCrossWriteAndDeleteBlocked(t *testing.T, tx *sql.Tx, tenantB string, tplB string, outB string) {
	t.Helper()
	err := tryExec(t, tx, `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, $2, $3, 't', 'n', 'go', 'STATELESS', 'v1.0.0', 's', 'sig', 'k', 'g', 'u', 'p')`, tenantB, uuid.NewString(), "pub_x_"+uuid.NewString()[:6])
	if !isPGCode(err, "42501") && !isPGCode(err, "P0001") {
		t.Fatalf("DC-72: cross-tenant insert must fail with 42501, got %v", err)
	}
	if err := tryExec(t, tx, `DELETE FROM service_templates.service_templates`); !isPGCode(err, "42501") {
		t.Fatalf("DC-171: svc_service_templates DELETE must fail with 42501, got %v", err)
	}
	if err := tryExec(t, tx, `UPDATE service_templates.template_outbox_events SET event_type = 'tampered'`); !isPGCode(err, "42501") {
		t.Fatalf("DC-65: outbox event_type update must fail with 42501, got %v", err)
	}
	_ = tplB
	_ = outB
}

func TestPostgres_TenantRefRestrictAndActiveGuard(t *testing.T) {
	db := openServiceTemplatesDB(t)
	tx := beginTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenant := "guard-" + suffix
	seedTenantFixtureTx(t, tx, tenant, suffix)
	// Several children restrict the delete; which one Postgres names first depends on how the schema was created.
	// PostgreSQL 18 reports RESTRICT as 23001, earlier versions as 23503.
	if err := tryExec(t, tx, `DELETE FROM service_templates.tenant_ref WHERE tenant_id = $1`, tenant); !(isPGCode(err, "23001") || isPGCode(err, "23503")) || !strings.HasSuffix(pgConstraint(err), "_tenant_fk") {
		t.Fatalf("DC-71: expected a tenant foreign key to restrict the tenant delete, got %q (%v)", pgConstraint(err), err)
	}
	execMust(t, tx, `UPDATE service_templates.tenant_ref SET status = 'SUSPENDED' WHERE tenant_id = $1`, tenant)
	err := tryExec(t, tx, `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, $2, $3, 'tpl-2', 'n', 'go', 'STATELESS', 'v2.0.0', 's', 'sig', 'k', 'g', 'u', 'p')`, tenant, uuid.NewString(), "pub_s_"+suffix)
	if err == nil || !strings.Contains(err.Error(), "is not ACTIVE") {
		t.Fatalf("DC-71: expected st_require_active_tenant_tg rejection for SUSPENDED tenant, got %v", err)
	}
	errMissing := tryExec(t, tx, `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, $2, $3, 'tpl-3', 'n', 'go', 'STATELESS', 'v3.0.0', 's', 'sig', 'k', 'g', 'u', 'p')`, "missing-"+suffix, uuid.NewString(), "pub_m_"+suffix)
	if errMissing == nil || !strings.Contains(errMissing.Error(), "MISSING") {
		t.Fatalf("DC-71: expected st_require_active_tenant_tg rejection for missing tenant, got %v", errMissing)
	}
}

func TestPostgres_NegativeConstraintChecks(t *testing.T) {
	db := openServiceTemplatesDB(t)
	runTemplateConstraintNegatives(t, db)
	runInstantiationAndLineageConstraintNegatives(t, db)
	runUpgradeAndOutboxConstraintNegatives(t, db)
}

func runTemplateConstraintNegatives(t *testing.T, db *sql.DB) {
	t.Helper()
	cases := []struct {
		name string
		sql  string
		want string
	}{
		{"tenant_ref blank id", `INSERT INTO service_templates.tenant_ref (tenant_id, status) VALUES (' ', 'ACTIVE')`, "st_tenant_ref_id_ck"},
		{"tenant_ref bad status", `INSERT INTO service_templates.tenant_ref (tenant_id, status) VALUES ('t-bad', 'BOGUS')`, "st_tenant_ref_status_ck"},
		{"bad semver", `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, 'id-1', 'pub-1', 'tpl-2', 'n', 'go', 'STATELESS', '1.0.0', 'sha', 'sig', 'k', 'g', 'u', 'p')`, "st_templates_semver_ck"},
		{"bad variant", `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha) VALUES ($1, 'id-2', 'pub-2', 'tpl-2', 'n', 'go', 'GPU', 'v1.0.0', 'sha', 'sig', 'k', 'g', 'u', 'p')`, "st_templates_variant_ck"},
		{"bad status", `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha, status) VALUES ($1, 'id-3', 'pub-3', 'tpl-2', 'n', 'go', 'STATELESS', 'v1.0.0', 'sha', 'sig', 'k', 'g', 'u', 'p', 'BOGUS')`, "st_templates_status_ck"},
		{"bad spec json", `INSERT INTO service_templates.service_templates (tenant_id, id, public_id, template_id, name, runtime, variant, semver, commit_sha, tag_signature, signed_by_key_id, owner_group, repo_url, policy_sha, spec_json) VALUES ($1, 'id-4', 'pub-4', 'tpl-2', 'n', 'go', 'STATELESS', 'v1.0.0', 'sha', 'sig', 'k', 'g', 'u', 'p', '[]'::jsonb)`, "st_templates_spec_json_ck"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := beginTestTx(t, db)
			tenant := "ck-" + uuid.NewString()[:8]
			if !strings.Contains(tc.sql, "tenant_ref") {
				seedTenantFixtureTx(t, tx, tenant, uuid.NewString()[:6])
				_, err := tx.Exec(tc.sql, tenant)
				assertConstraintMatch(t, tc.want, err)
				return
			}
			_, err := tx.Exec(tc.sql)
			assertConstraintMatch(t, tc.want, err)
		})
	}
}

type sqlNegCase struct {
	name string
	sql  string
	arg2 bool
	want string
}

func runInstantiationAndLineageConstraintNegatives(t *testing.T, db *sql.DB) {
	t.Helper()
	cases := []sqlNegCase{
		{"bad dns service_name", `INSERT INTO service_templates.template_instantiations (tenant_id, id, public_id, idempotency_key, template_version_id, template_id, template_semver, template_sha, service_name, namespace, owner_group, requested_by, cost_center) VALUES ($1, 'i1', 'p1', 'k1', $2, 'tpl', 'v1.0.0', 'sha', 'Bad_Svc!', 'ns', 'g', 'alice', 'cc')`, true, "st_instantiations_dns_ck"},
		{"bad answers jsonb", `INSERT INTO service_templates.template_instantiations (tenant_id, id, public_id, idempotency_key, template_version_id, template_id, template_semver, template_sha, service_name, namespace, owner_group, requested_by, cost_center, answers_json) VALUES ($1, 'i2', 'p2', 'k2', $2, 'tpl', 'v1.0.0', 'sha', 'good-svc', 'ns', 'g', 'alice', 'cc', '{}'::jsonb)`, true, "st_instantiations_answers_json_ck"},
		{"missing template fk", `INSERT INTO service_templates.template_instantiations (tenant_id, id, public_id, idempotency_key, template_version_id, template_id, template_semver, template_sha, service_name, namespace, owner_group, requested_by, cost_center) VALUES ($1, 'i3', 'p3', 'k3', 'no-such-tpl', 'tpl', 'v1.0.0', 'sha', 'good-svc', 'ns', 'g', 'alice', 'cc')`, false, "st_instantiations_tpl_fk"},
		{"bad lineage digest", `INSERT INTO service_templates.template_lineage (tenant_id, id, public_id, service_name, namespace, owner_group, template_id, template_version_id, template_version, template_commit_sha, generator_version, parameters_digest, repo_url, scaffolded_at) VALUES ($1, 'l1', 'lp1', 'svc-bad-dig', 'ns', 'g', 'tpl', $2, 'v1.0.0', 'sha', '1.0', 'md5:bad', 'https://git.internal/r.git', NOW())`, true, "st_lineage_digest_ck"},
		{"negative conflict streak", `INSERT INTO service_templates.template_lineage (tenant_id, id, public_id, service_name, namespace, owner_group, template_id, template_version_id, template_version, template_commit_sha, generator_version, parameters_digest, repo_url, conflict_streak, scaffolded_at) VALUES ($1, 'l2', 'lp2', 'svc-neg', 'ns', 'g', 'tpl', $2, 'v1.0.0', 'sha', '1.0', 'sha256:` + strings.Repeat("b", 64) + `', 'https://git.internal/r.git', -1, NOW())`, true, "st_lineage_streak_ck"},
	}
	for _, tc := range cases {
		runSQLNegCase(t, db, tc, true)
	}
}

func runUpgradeAndOutboxConstraintNegatives(t *testing.T, db *sql.DB) {
	t.Helper()
	cases := []sqlNegCase{
		{"bad upgrade class", `INSERT INTO service_templates.template_upgrade_prs (tenant_id, id, public_id, lineage_id, service_name, from_version, to_version, upgrade_class, sla_deadline, branch_name) VALUES ($1, 'u1', 'up1', $2, 'svc', 'v1.0.0', 'v1.1.0', 'HOTFIX', NOW(), 'chore/u')`, true, "st_upgrades_class_ck"},
		{"bad conflict files jsonb", `INSERT INTO service_templates.template_upgrade_prs (tenant_id, id, public_id, lineage_id, service_name, from_version, to_version, upgrade_class, sla_deadline, branch_name, conflict_files_json) VALUES ($1, 'u2', 'up2', $2, 'svc', 'v1.0.0', 'v1.1.0', 'ROUTINE', NOW(), 'chore/u', '{}'::jsonb)`, true, "st_upgrades_conflicts_json_ck"},
		{"bad outbox payload jsonb", `INSERT INTO service_templates.template_outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1, 'o1', 'service_templates', 'agg-1', 'evt', '[]'::jsonb)`, false, "st_outbox_payload_json_ck"},
		{"empty outbox aggregate_id", `INSERT INTO service_templates.template_outbox_events (tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json) VALUES ($1, 'o2', 'service_templates', '', 'evt', '{}'::jsonb)`, false, "st_outbox_agg_ck"},
	}
	for _, tc := range cases {
		runSQLNegCase(t, db, tc, false)
	}
}

func runSQLNegCase(t *testing.T, db *sql.DB, tc sqlNegCase, useTpl bool) {
	t.Helper()
	t.Run(tc.name, func(t *testing.T) {
		tx := beginTestTx(t, db)
		ten := "ck-" + uuid.NewString()[:8]
		tplID, linID, _ := seedTenantFixtureTx(t, tx, ten, uuid.NewString()[:6])
		refID := linID
		if useTpl {
			refID = tplID
		}
		var err error
		if tc.arg2 {
			_, err = tx.Exec(tc.sql, ten, refID)
		} else {
			_, err = tx.Exec(tc.sql, ten)
		}
		assertConstraintMatch(t, tc.want, err)
	})
}

func assertConstraintMatch(t *testing.T, want string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected constraint %q, but statement succeeded", want)
	}
	if got := pgConstraint(err); got != want {
		t.Fatalf("expected constraint %q, got %q (err=%v)", want, got, err)
	}
}

func TestPostgres_OutboxImmutabilityAndVersionTriggers(t *testing.T) {
	db := openServiceTemplatesDB(t)
	tx := beginTestTx(t, db)
	suffix := uuid.NewString()[:8]
	tenant := "trg-" + suffix
	tplID, _, outID := seedTenantFixtureTx(t, tx, tenant, suffix)
	if err := tryExec(t, tx, `DELETE FROM service_templates.template_outbox_events WHERE tenant_id = $1 AND id = $2`, tenant, outID); err == nil {
		t.Fatal("DC-65: DELETE on outbox must be rejected by st_outbox_immutable_tg")
	}
	if err := tryExec(t, tx, `UPDATE service_templates.template_outbox_events SET payload_json = '{"x":1}'::jsonb WHERE tenant_id = $1 AND id = $2`, tenant, outID); err == nil {
		t.Fatal("DC-65: mutating outbox payload_json must be rejected by st_outbox_immutable_tg")
	}
	execMust(t, tx, `UPDATE service_templates.template_outbox_events SET published_at = NOW() WHERE tenant_id = $1 AND id = $2`, tenant, outID)
	if err := tryExec(t, tx, `UPDATE service_templates.template_outbox_events SET published_at = NOW() WHERE tenant_id = $1 AND id = $2`, tenant, outID); err == nil {
		t.Fatal("DC-65: setting published_at twice must be rejected by st_outbox_immutable_tg")
	}
	if err := tryExec(t, tx, `UPDATE service_templates.service_templates SET status = 'ACTIVE', version = 99 WHERE tenant_id = $1 AND id = $2`, tenant, tplID); err == nil {
		t.Fatal("DC-62: stale version update must be rejected by st_templates_ver_tg")
	}
}

func TestPostgres_RepositoryAdapterRoundTripAndRLSIsolation(t *testing.T) {
	db := openServiceTemplatesDB(t)
	repo := adapters.NewPostgresTemplateRepositoryAdapter(db)
	ctx := context.Background()
	tenantA := "pg-repo-a-" + uuid.NewString()[:8]
	tenantB := "pg-repo-b-" + uuid.NewString()[:8]
	t.Cleanup(func() { cleanupAdapterTestTenants(db, tenantA, tenantB) })
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if err := repo.UpsertTenantRef(ctx, tenantA, "ACTIVE", now); err != nil {
		t.Fatalf("upsert tenant ref: %v", err)
	}
	tpl := compliantTemplateInput()
	tpl.Status = "DRAFT"
	tpl.TenantID, tpl.ID, tpl.PublicID = tenantA, uuid.NewString(), "tpl_"+uuid.NewString()[:8]
	tpl.CreatedAt, tpl.UpdatedAt, tpl.Version = now, now, 1
	evt := contracts.OutboxEvent{ID: uuid.NewString(), TenantID: tenantA, AggregateType: "service_templates", AggregateID: tpl.ID, AggregateVersion: 1, EventType: "service-templates.template.published.v1", SchemaVersion: "v1", PayloadJSON: `{"subject":"tpl"}`, OccurredAt: now}
	if err := repo.SaveTemplateVersionWithOutbox(ctx, tpl, evt); err != nil {
		t.Fatalf("save template with outbox: %v", err)
	}
	got, err := repo.GetTemplateVersionByID(ctx, tenantA, tpl.ID)
	if err != nil || got.PublicID != tpl.PublicID {
		t.Fatalf("get template roundtrip failed: got=%+v err=%v", got, err)
	}
	if _, err := repo.GetTemplateVersionByID(ctx, tenantB, tpl.ID); !isPortKindErr(err, kernel.PortErrorNotFound) {
		t.Fatalf("expected PortErrorNotFound for cross-tenant lookup, got %v", err)
	}
}

func isPortKindErr(err error, kind kernel.PortErrorKind) bool {
	var pe *kernel.PortError
	return errors.As(err, &pe) && pe.Kind == kind
}

func cleanupAdapterTestTenants(db *sql.DB, tenantA string, tenantB string) {
	_, _ = db.Exec(`DELETE FROM service_templates.template_outbox_events WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
	_, _ = db.Exec(`DELETE FROM service_templates.service_templates WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
	_, _ = db.Exec(`DELETE FROM service_templates.tenant_ref WHERE tenant_id IN ($1, $2)`, tenantA, tenantB)
}
