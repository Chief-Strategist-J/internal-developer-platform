package tests

import (
	"context"
	"database/sql"
	_ "github.com/lib/pq"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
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
