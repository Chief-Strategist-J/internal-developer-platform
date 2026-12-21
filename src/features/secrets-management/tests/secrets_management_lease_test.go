package tests

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/domain/machines"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/secrets-management/internal/service"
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

type smtDatabase struct {
	*adapters.PostgresProvisioner
	accounts   map[string]string
	failCreate bool
	failRevoke bool
	revokes    int
	onRevoke   func()
}

func (d *smtDatabase) Create(_ context.Context, _ contracts.SecretValue, a ports.DatabaseAccount) error {
	if d.failCreate {
		return contracts.ErrUpstream
	}
	d.accounts[a.Username] = string(a.Password.Reveal())
	return nil
}

func (d *smtDatabase) Extend(context.Context, contracts.SecretValue, string, contracts.Instant) error {
	return nil
}

func (d *smtDatabase) Revoke(_ context.Context, _ contracts.SecretValue, username string) error {
	d.revokes++
	if d.onRevoke != nil {
		d.onRevoke()
	}
	if d.failRevoke {
		return contracts.ErrUpstream
	}
	delete(d.accounts, username)
	return nil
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

type smtLeases struct {
	svc    *service.SecretsService
	db     *smtDatabase
	clock  *smtClock
	tenant string
}

func smtLeaseFixture(t *testing.T, repo ports.Repository) smtLeases {
	t.Helper()
	ctx, tenant := context.Background(), smtUnique(t, "tenant")
	keyURI, kek, client := "projects/p/cryptoKeys/"+tenant, make([]byte, 32), newTestMemoryKMS()
	_, err := rand.Read(kek)
	smtMust(t, err)
	smtMust(t, client.RegisterKey(keyURI, kek))
	f := smtLeases{
		db:    &smtDatabase{PostgresProvisioner: adapters.NewPostgresProvisioner(1), accounts: map[string]string{}},
		clock: &smtClock{}, tenant: tenant,
	}
	f.svc = service.NewSecretsService(service.Deps{
		Repo: smtTenantScoped{Repository: repo, tenant: tenant}, Keys: adapters.NewKMSKeyWrap(client), Databases: f.db,
		Runtime: contracts.Runtime{IDs: contracts.DefaultRuntime().IDs, Clock: f.clock},
		Config:  contracts.Config{AllowedDatabaseHosts: []string{"db.internal"}},
	})
	smtMust(t, f.svc.RegisterTenantKey(ctx, contracts.KeyCommand{TenantID: tenant, KeyURI: keyURI, Actor: "admin"}))
	_, err = f.svc.CreateSecret(ctx, contracts.WriteCommand{SecretRef: f.ref("db/admin"), Value: contracts.NewSecretValue([]byte(smtAdminDSN))})
	smtMust(t, err)
	_, err = f.svc.CreateDatabaseRole(ctx, contracts.RoleCommand{
		TenantID: tenant, Actor: "admin", Name: "reader", ConnectionPath: "db/admin", GrantRoles: []string{"app_read"}, MaxTTLSeconds: 2 * smtHour,
	})
	smtMust(t, err)
	return f
}

func (f smtLeases) ref(path string) contracts.SecretRef {
	return contracts.SecretRef{TenantID: f.tenant, Path: path, Actor: "admin"}
}

func (f smtLeases) issue(key string) (contracts.IssuedLease, error) {
	return f.svc.IssueLease(context.Background(), contracts.IssueCommand{TenantID: f.tenant, Actor: "admin", Role: "reader", RequestKey: key})
}

func (f smtLeases) change(l contracts.Lease) contracts.LeaseRef {
	return contracts.LeaseRef{TenantID: f.tenant, Actor: "admin", PublicID: l.PublicID, ExpectedVersion: l.Version}
}

func (f smtLeases) only(t *testing.T) contracts.Lease {
	t.Helper()
	found, err := f.svc.ListLeases(context.Background(), contracts.LeaseQuery{TenantID: f.tenant})
	smtMust(t, err)
	if len(found) != 1 {
		t.Fatalf("want one lease, got %+v", found)
	}
	return found[0]
}

func (f smtLeases) sweepAt(t *testing.T, offset int) contracts.Lease {
	t.Helper()
	f.clock.offset = offset
	_, err := f.svc.SweepLeases(context.Background(), smtSweepLimit)
	smtMust(t, err)
	return f.only(t)
}

func smtWantState(t *testing.T, f smtLeases, l contracts.Lease, state string, accounts int) {
	t.Helper()
	if l.State != state || len(f.db.accounts) != accounts {
		t.Fatalf("state %s accounts %d, want %s %d", l.State, len(f.db.accounts), state, accounts)
	}
}

func smtLeaseIssueRenewExpire(t *testing.T, repo ports.Repository) {
	f, ctx := smtLeaseFixture(t, repo), context.Background()
	out, err := f.issue("k1")
	smtMust(t, err)
	retrieve := contracts.RetrieveCommand{TenantID: f.tenant, Actor: "admin", PublicID: out.Lease.PublicID, Token: out.RetrievalToken}
	other := retrieve
	other.Actor = "someone-else"
	if _, err := f.svc.RetrievePassword(context.Background(), other); err == nil {
		t.Fatal("another actor retrieved the password")
	}
	password, err := f.svc.RetrievePassword(context.Background(), retrieve)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RetrievePassword(context.Background(), retrieve); err == nil {
		t.Fatal("password retrieved twice")
	}
	if f.db.accounts[out.Lease.Username] != string(password.Reveal()) || password.Len() == 0 {
		t.Fatal("issued password does not match the account")
	}
	if _, err = f.issue("k1"); !errors.Is(err, contracts.ErrDuplicate) || len(f.db.accounts) != 1 {
		t.Fatalf("repeated request key must have one effect: %v", err)
	}
	changed := contracts.IssueCommand{TenantID: f.tenant, Actor: "admin", Role: "reader", RequestKey: "k1", TTLSeconds: out.Lease.TTLSeconds - 1}
	if _, err = f.svc.IssueLease(ctx, changed); !errors.Is(err, contracts.ErrKeyReused) || len(f.db.accounts) != 1 {
		t.Fatalf("request key reused for a different request: %v", err)
	}
	foreign := f.change(out.Lease)
	foreign.TenantID = smtUnique(t, "other")
	if _, err = f.svc.RevokeLease(ctx, foreign); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("foreign tenant: %v", err)
	}
	f.clock.offset = smtHour / 2
	renewed, err := f.svc.RenewLease(ctx, f.change(out.Lease))
	smtMust(t, err)
	if !renewed.ExpiresAt.After(out.Lease.ExpiresAt) || renewed.ExpiresAt.After(renewed.MaxExpiresAt) {
		t.Fatalf("renewal: %+v", renewed)
	}
	if _, err = f.svc.RenewLease(ctx, f.change(out.Lease)); !errors.Is(err, contracts.ErrVersionConflict) {
		t.Fatalf("stale version: %v", err)
	}
	smtWantState(t, f, f.sweepAt(t, 3*smtHour), contracts.LeaseRevoked, 0)
}

func smtLeaseOrphanAndRequeue(t *testing.T, repo ports.Repository) {
	f := smtLeaseFixture(t, repo)
	out, err := f.issue("k1")
	smtMust(t, err)
	f.db.failRevoke = true
	queued, err := f.svc.RevokeLease(context.Background(), f.change(out.Lease))
	smtMust(t, err)
	smtWantState(t, f, queued, contracts.LeaseRevoking, 1)
	lease := queued
	for attempt := 1; lease.State == contracts.LeaseRevoking && attempt < 20; attempt++ {
		lease = f.sweepAt(t, attempt*smtHour)
	}
	smtWantState(t, f, lease, contracts.LeaseOrphaned, 1)
	if lease.LastErrorCode != contracts.ErrorCode(contracts.ErrUpstream) {
		t.Fatalf("orphaned LastErrorCode = %q, want %q", lease.LastErrorCode, contracts.ErrorCode(contracts.ErrUpstream))
	}
	f.db.failRevoke = false
	done, err := f.svc.RevokeLease(context.Background(), f.change(lease))
	smtMust(t, err)
	smtWantState(t, f, done, contracts.LeaseRevoked, 0)
	if done.LastErrorCode != "" {
		t.Fatalf("revoked lease must clear LastErrorCode, got %q", done.LastErrorCode)
	}
}

func smtLeaseAbandonedIssue(t *testing.T, repo ports.Repository) {
	f := smtLeaseFixture(t, repo)
	f.db.failCreate = true
	if _, err := f.issue("k1"); !errors.Is(err, contracts.ErrUpstream) {
		t.Fatalf("create failure: %v", err)
	}
	smtWantState(t, f, f.sweepAt(t, 0), contracts.LeaseIssuing, 0)
	smtWantState(t, f, f.sweepAt(t, smtHour), contracts.LeaseRevoked, 0)
}

func smtLeaseKillSwitch(t *testing.T, repo ports.Repository) {
	f, ctx := smtLeaseFixture(t, repo), context.Background()
	_, err := f.issue("k1")
	smtMust(t, err)
	smtMust(t, f.svc.RevokeSecret(ctx, f.ref("db/admin")))
	smtWantState(t, f, f.only(t), contracts.LeaseRevoked, 0)
	if _, err = f.issue("k2"); !errors.Is(err, contracts.ErrRevoked) {
		t.Fatalf("issue through a revoked secret: %v", err)
	}
}

func smtConformLeases(t *testing.T, repo ports.Repository) {
	t.Run("issue-renew-expire", func(t *testing.T) { smtLeaseIssueRenewExpire(t, repo) })
	t.Run("orphan-requeue", func(t *testing.T) { smtLeaseOrphanAndRequeue(t, repo) })
	t.Run("abandoned-issue", func(t *testing.T) { smtLeaseAbandonedIssue(t, repo) })
	t.Run("kill-switch", func(t *testing.T) { smtLeaseKillSwitch(t, repo) })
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
