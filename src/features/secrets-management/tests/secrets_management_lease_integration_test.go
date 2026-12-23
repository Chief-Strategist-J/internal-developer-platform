package tests

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
)

func smtTargetServer(t *testing.T) (*sql.DB, *url.URL) {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = smtDefaultDSN
	}
	pool, err := sql.Open("postgres", dsn)
	smtMust(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	if err = pool.Ping(); err != nil {
		if os.Getenv("SECRETS_MANAGEMENT_REQUIRE_DB") == "1" {
			t.Fatal(err)
		}
		t.Skipf("postgres not available: %v", err)
	}
	u, err := url.Parse(dsn)
	smtMust(t, err)
	return pool, u
}

func smtTargetAdmin(t *testing.T) (contracts.SecretValue, string, *url.URL) {
	t.Helper()
	root, u := smtTargetServer(t)
	suffix := strings.TrimPrefix(smtUnique(t, "x"), "x-")[:12]
	admin, group := "smt_admin_"+suffix, "smt_group_"+suffix
	for _, stmt := range []string{
		"CREATE ROLE " + admin + " LOGIN CREATEROLE PASSWORD 'smt-admin-pass'",
		"CREATE ROLE " + group + " NOLOGIN",
		"GRANT " + group + " TO " + admin + " WITH ADMIN OPTION",
	} {
		_, err := root.Exec(stmt)
		smtMust(t, err)
	}
	t.Cleanup(func() {
		_, _ = root.Exec("DROP ROLE IF EXISTS " + group)
		_, _ = root.Exec("DROP ROLE IF EXISTS " + admin)
	})
	u.User = url.UserPassword(admin, "smt-admin-pass")
	allowed := *u
	query := allowed.Query()
	query.Set("grant_roles", group+",pg_monitor")
	allowed.RawQuery = query.Encode()
	return contracts.NewSecretValue([]byte(allowed.String())), group, u
}

func smtLogin(u *url.URL, username, password string) error {
	login := *u
	login.User = url.UserPassword(username, password)
	pool, err := sql.Open("postgres", login.String())
	if err != nil {
		return err
	}
	defer func() { _ = pool.Close() }()
	return pool.Ping()
}

func TestTS01_EphemeralRoleLifecycleOnRealPostgres(t *testing.T) {
	dsn, group, u := smtTargetAdmin(t)
	p, ctx := adapters.NewPostgresProvisionerWithEnv(10, "test"), context.Background()
	id := smtUnique(t, "x")
	username, password := contracts.UsernamePrefix+strings.TrimPrefix(id, "x-"), "smt-ephemeral-pass"
	account := ports.DatabaseAccount{
		Username: username, Password: contracts.NewSecretValue([]byte(password)),
		ValidUntil: contracts.DefaultRuntime().Clock.Now().Add(contracts.Seconds(smtHour)), GrantRoles: []string{group},
	}
	smtMust(t, p.Create(ctx, dsn, account))
	t.Cleanup(func() { _ = p.Revoke(context.Background(), dsn, username) })
	smtMust(t, smtLogin(u, username, password))
	smtMust(t, p.Extend(ctx, dsn, username, account.ValidUntil.Add(contracts.Seconds(smtHour))))
	smtMust(t, p.Revoke(ctx, dsn, username))
	smtMust(t, p.Revoke(ctx, dsn, username))
	if err := smtLogin(u, username, password); err == nil {
		t.Fatal("revoked account can still log in")
	}
	account.GrantRoles = []string{"pg_monitor"}
	if err := p.Create(ctx, dsn, account); err == nil {
		t.Fatal("built-in role was granted")
	}
}
