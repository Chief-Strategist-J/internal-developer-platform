/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES & RLS INTEGRATION TESTS (H-78, DC-70..76)

 1. Role:
    - Verifies static SQL migration invariants and live PostgreSQL RLS, fail-closed unset tenant GUC, ON DELETE RESTRICT, external_id_map dual uniqueness, and operation_ledger state constraints.
 2. Invariants:
    - Skips live PG tests only when Postgres/schema is absent locally; fails when SOURCE_CONTROL_REQUIRE_DB=1.
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
)

const sciDefaultDSN = "postgres://postgres@127.0.0.1:5432/idp_db?sslmode=disable"

func sciReadMigrationNamed(t *testing.T, base, suffix string) string {
	t.Helper()
	name := base + "." + suffix + ".sql"
	raw, err := os.ReadFile(filepath.Join("..", "database", "migrations", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

func sciReadMigration(t *testing.T, suffix string) string {
	t.Helper()
	return sciReadMigrationNamed(t, "20261214120000_create_source_control_integration_schema", suffix)
}

func TestSQLContract_SCIMigrationInvariants(t *testing.T) {
	up1 := sciReadMigration(t, "up")
	up2 := sciReadMigrationNamed(t, "20261214140000_add_local_git_execution_tables", "up")
	for _, up := range []string{up1, up2} {
		upper := strings.ToUpper(up)
		if strings.Contains(upper, "ON DELETE CASCADE") || strings.Contains(up, "idp_app") {
			t.Fatal("migration must not contain ON DELETE CASCADE or idp_app grants")
		}
		if strings.Contains(up, "current_setting('app.current_tenant_id', true)") {
			t.Fatal("migration must use fail-closed NULLIF(current_setting('app.current_tenant_id', false), '')")
		}
		if !strings.Contains(up, "SET search_path = pg_catalog, pg_temp") || !strings.Contains(up, "NULLIF(current_setting('app.current_tenant_id', false), '')") {
			t.Fatal("migration missing hardened search_path or fail-closed tenant GUC")
		}
	}
	for _, want := range []string{
		"version BIGINT NOT NULL DEFAULT 1",
		"NEW.correlation_id <> OLD.correlation_id",
		"'pending_confirmation'",
		"external_id_map (tenant_id, system_id, kind, external_id)",
		"external_id_map (tenant_id, owner_id, system_id, kind)",
	} {
		if !strings.Contains(up1, want) {
			t.Errorf("20261214120000 up.sql missing %q", want)
		}
	}
	for _, want := range []string{"local_workspaces", "execution_jobs", "execution_logs", "dead_lettered_at"} {
		if !strings.Contains(up2, want) {
			t.Errorf("20261214140000 up.sql missing %q", want)
		}
	}
	if matched, _ := regexp.MatchString(`(?i)webhook_inbox.*USING\s*\(\s*true\s*\)`, up1); matched {
		t.Fatal("webhook_inbox relay policy must not use USING (true)")
	}
}

func sciOpenPostgres(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		dsn = sciDefaultDSN
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if pingErr := pool.PingContext(ctx); pingErr != nil {
		if os.Getenv("SOURCE_CONTROL_REQUIRE_DB") == "1" {
			t.Fatalf("postgres unavailable: %v", pingErr)
		}
		t.Skipf("postgres unavailable: %v", pingErr)
	}
	return pool
}

var sciSchemaOnce sync.Once

func sciOpenReady(t *testing.T) *sql.DB {
	t.Helper()
	pool := sciOpenPostgres(t)
	sciSchemaOnce.Do(func() { sciApplySchema(t, pool) })
	return pool
}

func sciUniqueTenant(t *testing.T, prefix string) string {
	t.Helper()
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return prefix + "-" + strings.ReplaceAll(id, "-", "")[:12]
}

func sciApplySchema(t *testing.T, pool *sql.DB) {
	t.Helper()
	bases := []string{
		"20261214120000_create_source_control_integration_schema",
		"20261214140000_add_local_git_execution_tables",
		"20261217130000_relax_sci_webhook_inbox_relay_select",
		"20261217140000_widen_sci_operation_ledger_state",
		"20261222150000_relax_sci_outbox_relay_select",
	}
	for _, base := range bases {
		for _, suffix := range []string{"up", "check"} {
			sqlText := sciReadMigrationNamed(t, base, suffix)
			if suffix == "check" {
				var missing string
				err := pool.QueryRow(sqlText).Scan(&missing)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("%s check.sql failed: %v", base, err)
				}
				continue
			}
			if _, err := pool.Exec(sqlText); err != nil {
				t.Fatalf("%s up.sql failed: %v", base, err)
			}
		}
	}
}

func sciNewPrefixed(t *testing.T, prefix string) (string, string) {
	t.Helper()
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	pubSuffix, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return id, prefix + strings.ReplaceAll(pubSuffix, "-", "")
}

func TestPG_RLSFailClosedRestrictAndConstraints(t *testing.T) {
	pool := sciOpenPostgres(t)
	sciApplySchema(t, pool)
	pg := adapters.NewPostgresAdapter(pool)
	ctx := context.Background()
	id, pub := sciNewPrefixed(t, contracts.IDPrefixConnection)
	suffix := pub[len(pub)-8:]
	tenantA, tenantB := "sci-pg-a-"+suffix, "sci-pg-b-"+suffix
	if err := pg.EnsureTenantRef(ctx, tenantA); err != nil {
		t.Fatalf("EnsureTenantRef A: %v", err)
	}
	if err := pg.EnsureTenantRef(ctx, tenantB); err != nil {
		t.Fatalf("EnsureTenantRef B: %v", err)
	}
	now := time.Now().UTC()
	conn := contracts.Connection{ID: id, PublicID: pub, TenantID: tenantA, Provider: "github", Name: "pg-corp-" + suffix, BaseURL: "https://api.github.com", AuthScheme: "token", CredentialRefs: map[string]string{"token": "sec_1"}, State: contracts.ConnectionActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := pg.RunTenant(ctx, tenantA, func(ctx context.Context) error { return pg.InsertConnection(ctx, conn) }); err != nil {
		t.Fatalf("InsertConnection: %v", err)
	}
	if err := pg.RunTenant(ctx, tenantB, func(ctx context.Context) error {
		_, err := pg.GetConnection(ctx, tenantB, pub)
		return err
	}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected RLS ErrNotFound for tenantB, got %v", err)
	}
	sciAssertUnsetTenantFails(t, pool)
	sciAssertExternalIDAndLedgerConstraints(t, pg, tenantA, now)
	sciAssertLocalGitTablesRLSAndRestrict(t, pool, pg, tenantA, tenantB, pub, now)
	if _, err := pool.Exec("DELETE FROM source_control_integration.tenant_ref WHERE tenant_id = $1", tenantA); err == nil {
		t.Fatal("expected ON DELETE RESTRICT to reject deleting referenced tenant_ref")
	}
}

func sciAssertLocalGitTablesRLSAndRestrict(t *testing.T, pool *sql.DB, pg *adapters.PostgresAdapter, tenantA, tenantB, connPub string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	repoID, repoPub := sciNewPrefixed(t, contracts.IDPrefixRepository)
	wsID, wsPub := sciNewPrefixed(t, contracts.IDPrefixWorkspace)
	jobID, jobPub := sciNewPrefixed(t, contracts.IDPrefixJob)
	logID, logPub := sciNewPrefixed(t, contracts.IDPrefixLog)
	repo := contracts.Repository{
		ID: repoID, PublicID: repoPub,
		TenantID: tenantA, ConnectionID: connPub, Owner: "acme", Name: "svc-" + repoPub[4:10], DefaultBranch: "main",
		BranchPolicy: contracts.BranchPolicyPROnly, State: contracts.RepositoryActive, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	ws := contracts.LocalWorkspace{
		ID: wsID, PublicID: wsPub,
		TenantID: tenantA, RepositoryID: repo.PublicID, OwnerSubjectID: "alice", RelPath: tenantA + "/alice/" + repo.PublicID,
		State: contracts.WorkspaceReady, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	job := contracts.ExecutionJob{
		ID: jobID, PublicID: jobPub,
		TenantID: tenantA, WorkspaceID: ws.PublicID, RepositoryID: repo.PublicID, ActorSubjectID: "alice",
		Operation: contracts.LocalOpClone, Status: contracts.JobQueued, IdempotencyKey: "k-pg-" + jobPub,
		ParamsDigest: strings.Repeat("b", 64), Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	logRow := contracts.ExecutionLog{
		ID: logID, PublicID: logPub,
		TenantID: tenantA, JobID: job.PublicID, Seq: 0, Stream: contracts.StreamSystem, Chunk: "cloned", CreatedAt: now,
	}
	if err := pg.RunTenant(ctx, tenantA, func(ctx context.Context) error {
		if err := pg.InsertRepository(ctx, repo); err != nil {
			return err
		}
		if _, err := pg.UpsertWorkspace(ctx, ws); err != nil {
			return err
		}
		if err := pg.InsertJob(ctx, job); err != nil {
			return err
		}
		return pg.AppendLog(ctx, logRow)
	}); err != nil {
		t.Fatalf("seed local git pg rows: %v", err)
	}
	if err := pg.RunTenant(ctx, tenantB, func(ctx context.Context) error {
		_, err := pg.GetWorkspace(ctx, tenantB, ws.PublicID)
		return err
	}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected RLS ErrNotFound on local_workspaces for tenantB, got %v", err)
	}
	if err := pg.RunTenant(ctx, tenantB, func(ctx context.Context) error {
		_, err := pg.GetJob(ctx, tenantB, job.PublicID)
		return err
	}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected RLS ErrNotFound on execution_jobs for tenantB, got %v", err)
	}
	if err := pg.RunTenant(ctx, tenantB, func(ctx context.Context) error {
		logs, err := pg.ListJobLogs(ctx, tenantB, job.PublicID)
		if err != nil {
			return err
		}
		if len(logs) != 0 {
			return errors.New("expected 0 logs for tenantB")
		}
		return nil
	}); err != nil {
		t.Fatalf("expected RLS empty execution_logs for tenantB, got %v", err)
	}
	for _, tbl := range []string{"local_workspaces", "execution_jobs", "execution_logs"} {
		sciAssertUnsetTenantFailsOnTable(t, pool, tbl)
	}
	if _, err := pool.Exec("DELETE FROM source_control_integration.local_workspaces WHERE tenant_id = $1 AND public_id = $2", tenantA, ws.PublicID); err == nil {
		t.Fatal("expected RESTRICT / trigger to block deleting referenced local_workspaces")
	}
}

func sciAssertUnsetTenantFails(t *testing.T, pool *sql.DB) {
	t.Helper()
	sciAssertUnsetTenantFailsOnTable(t, pool, "connections")
}

func sciAssertUnsetTenantFailsOnTable(t *testing.T, pool *sql.DB, table string) {
	t.Helper()
	tx, err := pool.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("SET LOCAL ROLE svc_source_control_integration"); err != nil {
		t.Fatal(err)
	}
	var cnt int
	if err := tx.QueryRow("SELECT COUNT(*) FROM source_control_integration." + table).Scan(&cnt); err == nil && cnt != 0 {
		t.Fatalf("expected unset app.current_tenant_id to fail closed on %s, got %d rows", table, cnt)
	}
}

func sciAssertExternalIDAndLedgerConstraints(t *testing.T, pg *adapters.PostgresAdapter, tenant string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	ids := contracts.DefaultRuntime().IDs
	extID1, err := ids.NewID()
	if err != nil {
		t.Fatal(err)
	}
	extID2, err := ids.NewID()
	if err != nil {
		t.Fatal(err)
	}
	opID, err := ids.NewID()
	if err != nil {
		t.Fatal(err)
	}
	ext := contracts.ExternalID{ID: extID1, TenantID: tenant, OwnerKind: contracts.OwnerConnection, OwnerID: "scn_1", System: "github", Kind: contracts.ExternalInstall, ExternalID: "9001-" + tenant, CreatedAt: now}
	if err := pg.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if err := pg.PutExternalID(ctx, ext); err != nil {
			return err
		}
		dup := ext
		dup.ID = extID2
		dup.OwnerID = "scn_2"
		return pg.PutExternalID(ctx, dup)
	}); !errors.Is(err, contracts.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate on external_id_map conflict, got %v", err)
	}
	if err := pg.RunTenant(ctx, tenant, func(ctx context.Context) error {
		_, _, err := pg.ReserveOperation(ctx, contracts.Operation{ID: opID, TenantID: tenant, Key: "op:1", IntegrationID: "github", Ordinal: 1, ParamsDigest: strings.Repeat("a", 64), State: "BAD_STATE", CreatedAt: now, UpdatedAt: now})
		return err
	}); !errors.Is(err, contracts.ErrInvalid) {
		t.Fatalf("expected ErrInvalid on bad operation_ledger state, got %v", err)
	}
}
