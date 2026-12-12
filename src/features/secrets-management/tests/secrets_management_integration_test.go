package tests

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
)

const smtDefaultDSN = "postgres://postgres:postgres_dev_password_123@127.0.0.1:5432/idp_db?sslmode=disable"

func smtOpenDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = smtDefaultDSN
	}
	pool, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var ready bool
	err = pool.QueryRowContext(ctx, "SELECT to_regclass('secrets_management.secrets_outbox') IS NOT NULL").Scan(&ready)
	if err != nil || !ready {
		if os.Getenv("SECRETS_MANAGEMENT_REQUIRE_DB") == "1" {
			t.Fatalf("secrets_management schema not available: %v", err)
		}
		t.Skipf("secrets_management schema not available: %v", err)
	}
	return pool
}

func TestTS02_PostgresConformance(t *testing.T) {
	smtConformance(t, adapters.NewPostgresAdapter(smtOpenDB(t)))
}

func smtExecAsTenant(t *testing.T, pool *sql.DB, tenant, stmt string) (int64, error) {
	t.Helper()
	tx, err := pool.Begin()
	smtMust(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("SET LOCAL ROLE svc_secrets_management")
	smtMust(t, err)
	_, err = tx.Exec("SELECT set_config('app.current_tenant_id', $1, true)", tenant)
	smtMust(t, err)
	res, err := tx.Exec(stmt)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func TestP001_PostgresStoresNoPlaintextAndRejectsMutation(t *testing.T) {
	pool := smtOpenDB(t)
	f := smtNewFixture(t, adapters.NewPostgresAdapter(pool))
	_, err := f.svc.CreateSecret(context.Background(), f.write("dump/check", smtPlain))
	smtMust(t, err)
	for _, table := range []string{"secrets", "secret_versions", "secrets_outbox", "tenant_keys", "secret_bindings", "database_roles", "leases"} {
		var dump string
		smtMust(t, pool.QueryRow("SELECT COALESCE(string_agg(r::text, ''), '') FROM secrets_management."+table+" r WHERE tenant_id = $1", f.tenant).Scan(&dump))
		if strings.Contains(dump, smtPlain) || strings.Contains(dump, "68756e74657232") {
			t.Errorf("P0-01: plaintext found in %s", table)
		}
	}
	for _, stmt := range []string{
		"UPDATE secrets_management.secret_versions SET ciphertext = ciphertext",
		"DELETE FROM secrets_management.secret_versions",
		"DELETE FROM secrets_management.secrets",
		"UPDATE secrets_management.secrets SET path = 'x'",
		"DELETE FROM secrets_management.secrets_outbox",
		"TRUNCATE secrets_management.secrets_outbox",
	} {
		if _, err := smtExecAsTenant(t, pool, f.tenant, stmt); err == nil {
			t.Errorf("mutation was accepted: %s", stmt)
		}
	}
	visible, err := smtExecAsTenant(t, pool, "someone-else", "SELECT id FROM secrets_management.secrets")
	if err != nil || visible != 0 {
		t.Errorf("RLS: foreign tenant sees %d rows (%v)", visible, err)
	}
}

func TestTS20_MigrationsRunTwiceAreIdempotent(t *testing.T) {
	pool := smtOpenDB(t)
	files, err := filepath.Glob("../database/migrations/*.up.sql")
	smtMust(t, err)
	sort.Strings(files)
	tx, err := pool.Begin()
	smtMust(t, err)
	defer func() { _ = tx.Rollback() }()
	for range 2 {
		for _, file := range files {
			raw, readErr := os.ReadFile(file)
			smtMust(t, readErr)
			if _, execErr := tx.Exec(string(raw)); execErr != nil {
				t.Fatalf("%s: %v", file, execErr)
			}
		}
	}
}
