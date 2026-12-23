package tests

import (
	"context"
	"errors"
	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/machines"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"

	"testing"
	"time"
)

const (
	smtAdminDSN   = "postgres://admin:admin-pass@db.internal:5432/app?grant_roles=app_read&sslmode=verify-full&sslrootcert=/etc/ssl/certs/ca.crt"
	smtSweepLimit = 1000
	smtHour       = 3600
	smtDueScan    = 100000
)

type smtClock struct{ offset int }

func (c *smtClock) Now() contracts.Instant {
	return contracts.DefaultRuntime().Clock.Now().Add(contracts.Seconds(c.offset))
}

type smtTenantScoped struct {
	ports.Repository
	tenant string
}

// shortcut: scans the first smtDueScan due leases across tenants, raise it if the shared database holds more.
func (r smtTenantScoped) DueLeases(ctx context.Context, now time.Time, limit int) ([]contracts.LeaseKey, error) {
	keys, err := r.Repository.DueLeases(ctx, now, smtDueScan)
	if err != nil {
		return nil, err
	}
	var own []contracts.LeaseKey
	for _, key := range keys {
		if key.TenantID == r.tenant && len(own) < limit {
			own = append(own, key)
		}
	}
	return own, nil
}

func TestDM91_LeaseMachine(t *testing.T) {
	states := []string{contracts.LeaseIssuing, contracts.LeaseActive, contracts.LeaseRevoking, contracts.LeaseRevoked, contracts.LeaseOrphaned}
	legal := map[string]bool{
		"issuing>active": true, "issuing>revoking": true, "active>revoking": true,
		"revoking>revoked": true, "revoking>orphaned": true, "orphaned>revoking": true,
	}
	for _, from := range states {
		for _, to := range states {
			if _, err := machines.TransitionLease(from, to); (err == nil) != legal[from+">"+to] {
				t.Errorf("%s>%s: %v", from, to, err)
			}
		}
	}
}

func TestP001_ProvisionerRefusesUnsafeTargets(t *testing.T) {
	p := adapters.NewPostgresProvisioner(1)
	for _, dsn := range []string{
		"host=db.internal user=a", "mysql://a@db.internal/x", "postgres://db.internal/x", "postgres://a@db.internal", "postgres://a@db.internal/x",
		"postgres://a@db.internal/x?host=other", "postgres://a@db.internal/x?sslrootcert=/etc/passwd", "postgres://a:p%zz@db.internal/x",
		"postgres://a:p@db.internal/x?sslmode=disable", "postgres://a:p@db.internal/x?sslmode=allow", "postgres://a:p@db.internal/x?sslmode=prefer", "postgres://a:p@localhost/x?sslmode=disable",
		"postgres://a:p@127.0.0.1/x?sslmode=disable", "postgres://a:p@db.internal/x?sslmode=verify-full", "postgres://a:p@db.internal/x?sslmode=verify-ca",
	} {
		if _, err := p.Target(contracts.NewSecretValue([]byte(dsn))); !errors.Is(err, contracts.ErrTargetRejected) {
			t.Errorf("fail-closed provisioner accepted %s: %v", dsn, err)
		}
	}
	for _, dsn := range []string{
		"postgres://a:p@db.internal/x?sslmode=verify-full&sslrootcert=/etc/ssl/certs/ca.crt",
		"postgres://a:p@db.internal/x?sslmode=verify-ca&sslrootcert=/etc/ssl/certs/ca.crt",
	} {
		if _, err := p.Target(contracts.NewSecretValue([]byte(dsn))); err != nil {
			t.Errorf("fail-closed provisioner rejected %s: %v", dsn, err)
		}
	}
	dev := adapters.NewPostgresProvisionerWithEnv(1, "test")
	for _, dsn := range []string{"postgres://a:p@127.0.0.1/x?sslmode=disable", "postgres://a:p@[::1]/x?sslmode=disable"} {
		if _, err := dev.Target(contracts.NewSecretValue([]byte(dsn))); err != nil {
			t.Errorf("test provisioner rejected loopback %s: %v", dsn, err)
		}
	}
	err := p.Revoke(context.Background(), contracts.NewSecretValue([]byte(smtAdminDSN)), `postgres"; DROP ROLE x; --`)
	if !errors.Is(err, contracts.ErrInvalid) {
		t.Errorf("only generated usernames may be dropped: %v", err)
	}
}

func TestDC100_GrantRolesAreStrict(t *testing.T) {
	for _, grant := range []string{"postgres", "pg_execute_server_program", `a"; DROP ROLE x; --`, "A", ""} {
		cmd := contracts.RoleCommand{TenantID: "t", Actor: "a", Name: "r", ConnectionPath: "db/admin", GrantRoles: []string{grant}}
		if _, err := contracts.NormalizeRole(cmd, contracts.Config{}.WithDefaults()); !errors.Is(err, contracts.ErrInvalid) {
			t.Errorf("grant %q accepted: %v", grant, err)
		}
	}
}
