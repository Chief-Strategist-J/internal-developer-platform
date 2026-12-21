/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT DATABASE PORT ERROR AND I-152 TESTS (H-30, H-31, I-152, T2, T3)

 1. Role:
    - Verifies PostgresProvisioner sanitize(err), wire-level failure mapping, REST leaseProblem PortError mapping, and I-152 orphaned revocation recording.
 2. Invariants:
    - No real Postgres required for adapter sanitization and REST handler tests; integration tests still skip cleanly if DB is absent.
    - Credentials, DSNs, and SQL statements never appear in returned errors.
    - Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	restv1 "internal-developer-platform/src/features/secrets-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/secrets-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type smtTimeoutErr struct{}

func (smtTimeoutErr) Error() string   { return "read timeout" }
func (smtTimeoutErr) Timeout() bool   { return true }
func (smtTimeoutErr) Temporary() bool { return true }

func smtRequirePortError(t *testing.T, err error, wantKind kernel.PortErrorKind, wantRetryable bool, secrets ...string) *kernel.PortError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error of kind %s, got nil", wantKind)
	}
	if errors.Is(err, contracts.ErrUpstream) && wantKind != kernel.PortErrorUnavailable {
		t.Fatalf("error collapsed to ErrUpstream for kind %s: %v", wantKind, err)
	}
	var port *kernel.PortError
	if !errors.As(err, &port) {
		t.Fatalf("expected *kernel.PortError, got %T (%v)", err, err)
	}
	if port.Kind != wantKind {
		t.Fatalf("kind = %s, want %s (err=%v)", port.Kind, wantKind, err)
	}
	if port.Retryable != wantRetryable {
		t.Fatalf("kind %s retryable = %v, want %v", port.Kind, port.Retryable, wantRetryable)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked %q: %v", secret, err)
		}
	}
	return port
}

func TestH30_SanitizeDatabaseErrorMappings(t *testing.T) {
	cases := []struct {
		name          string
		err           error
		wantKind      kernel.PortErrorKind
		wantRetryable bool
	}{
		{"28P01 auth failure", &pq.Error{Code: "28P01", Message: "secret-password-msg"}, kernel.PortErrorCredential, false},
		{"28000 auth specification", &pq.Error{Code: "28000", Message: "secret-hba-msg"}, kernel.PortErrorCredential, false},
		{"22001 string truncation", &pq.Error{Code: "22001", Message: "secret-data-msg"}, kernel.PortErrorInvalid, false},
		{"22P02 invalid text", &pq.Error{Code: "22P02", Message: "secret-data-msg"}, kernel.PortErrorInvalid, false},
		{"23505 unique constraint", &pq.Error{Code: "23505", Message: "secret-constraint-msg"}, kernel.PortErrorInvalid, false},
		{"42601 syntax error", &pq.Error{Code: "42601", Message: "secret-sql-msg"}, kernel.PortErrorInvalid, false},
		{"42501 insufficient privilege", &pq.Error{Code: "42501", Message: "secret-priv-msg"}, kernel.PortErrorInvalid, false},
		{"57014 query canceled", &pq.Error{Code: "57014", Message: "statement timeout"}, kernel.PortErrorUnknown, true},
		{"08006 connection failure", &pq.Error{Code: "08006", Message: "connection dropped"}, kernel.PortErrorUnavailable, true},
		{"post-send deadline exceeded", context.DeadlineExceeded, kernel.PortErrorUnknown, true},
		{"post-send net timeout", &net.OpError{Op: "read", Net: "tcp", Err: smtTimeoutErr{}}, kernel.PortErrorUnknown, true},
		{"pre-send dial timeout", &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}, kernel.PortErrorUnavailable, true},
		{"other connectivity error", errors.New("postgres://admin:supersecret@db.internal/app EOF"), kernel.PortErrorUnavailable, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := adapters.SanitizeDatabaseError(tc.err)
			smtRequirePortError(t, got, tc.wantKind, tc.wantRetryable, "supersecret", "secret-password-msg", "secret-sql-msg")
		})
	}
	if adapters.SanitizeDatabaseError(nil) != nil {
		t.Fatal("nil must stay nil")
	}
	if !errors.Is(adapters.SanitizeDatabaseError(contracts.ErrTargetRejected), contracts.ErrTargetRejected) {
		t.Fatal("domain errors must pass through unchanged")
	}
	existing := kernel.NewPortError(kernel.PortErrorCredential, "already mapped", nil)
	if !errors.Is(adapters.SanitizeDatabaseError(existing), existing) {
		t.Fatal("PortError must pass through unchanged")
	}
}

func smtPGErrorPacket(code, msg string) []byte {
	var body bytes.Buffer
	body.WriteByte('S')
	body.WriteString("FATAL\x00")
	body.WriteByte('C')
	body.WriteString(code + "\x00")
	body.WriteByte('M')
	body.WriteString(msg + "\x00")
	body.WriteByte(0)
	pkt := make([]byte, 5+body.Len())
	pkt[0] = 'E'
	binary.BigEndian.PutUint32(pkt[1:5], uint32(4+body.Len()))
	copy(pkt[5:], body.Bytes())
	return pkt
}

func smtReadStartup(conn net.Conn) error {
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint32(hdr)) - 4
	if n <= 0 || n > 4096 {
		return errors.New("bad startup packet")
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(conn, buf)
	return err
}

func smtPGReadyPackets() []byte {
	var buf bytes.Buffer
	auth := make([]byte, 9)
	auth[0] = 'R'
	binary.BigEndian.PutUint32(auth[1:5], 8)
	binary.BigEndian.PutUint32(auth[5:9], 0)
	buf.Write(auth)
	ready := []byte{'Z', 0, 0, 0, 5, 'I'}
	buf.Write(ready)
	return buf.Bytes()
}

func smtReadQuery(conn net.Conn) error {
	hdr := make([]byte, 5)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint32(hdr[1:5])) - 4
	if n <= 0 || n > 8192 {
		return nil
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(conn, buf)
	return err
}

func TestH30_ProvisionerWireErrors(t *testing.T) {
	t.Run("wire auth failure maps to credential without leaking password", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		smtMust(t, err)
		defer func() { _ = ln.Close() }()
		go func() {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_ = smtReadStartup(conn)
			_, _ = conn.Write(smtPGErrorPacket("28P01", "password failed for supersecret"))
		}()
		p := adapters.NewPostgresProvisionerWithEnv(2, "test")
		dsn := contracts.NewSecretValue([]byte("postgres://admin:supersecret@" + ln.Addr().String() + "/app?sslmode=disable"))
		got := p.Revoke(context.Background(), dsn, contracts.UsernamePrefix+"0123456789abcdef0123456789abcdef")
		smtRequirePortError(t, got, kernel.PortErrorCredential, false, "supersecret", "password failed")
	})
	t.Run("post-send stall timeout maps to unknown", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		smtMust(t, err)
		defer func() { _ = ln.Close() }()
		release := make(chan struct{})
		defer close(release)
		go func() {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_ = smtReadStartup(conn)
			_, _ = conn.Write(smtPGReadyPackets())
			_ = smtReadQuery(conn)
			<-release
		}()
		p := adapters.NewPostgresProvisionerWithEnv(1, "test")
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		dsn := contracts.NewSecretValue([]byte("postgres://admin:supersecret@" + ln.Addr().String() + "/app?sslmode=disable"))
		got := p.Revoke(ctx, dsn, contracts.UsernamePrefix+"0123456789abcdef0123456789abcdef")
		smtRequirePortError(t, got, kernel.PortErrorUnknown, true, "supersecret")
	})
	t.Run("pre-expired context maps to unavailable", func(t *testing.T) {
		p := adapters.NewPostgresProvisionerWithEnv(1, "test")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		dsn := contracts.NewSecretValue([]byte("postgres://admin:supersecret@127.0.0.1:5432/app?sslmode=disable"))
		got := p.Revoke(ctx, dsn, contracts.UsernamePrefix+"0123456789abcdef0123456789abcdef")
		smtRequirePortError(t, got, kernel.PortErrorUnavailable, true, "supersecret")
	})
}

type smtMockLeasesPort struct {
	err error
}

func (m smtMockLeasesPort) RegisterTenantKey(context.Context, contracts.KeyCommand) error { return nil }
func (m smtMockLeasesPort) CreateSecret(context.Context, contracts.WriteCommand) (contracts.Secret, error) {
	return contracts.Secret{}, nil
}
func (m smtMockLeasesPort) PutVersion(context.Context, contracts.WriteCommand) (contracts.Secret, error) {
	return contracts.Secret{}, nil
}
func (m smtMockLeasesPort) RevokeSecret(context.Context, contracts.SecretRef) error { return nil }
func (m smtMockLeasesPort) ListSecrets(context.Context, contracts.ListQuery) ([]contracts.Secret, error) {
	return nil, nil
}
func (m smtMockLeasesPort) CreateDatabaseRole(context.Context, contracts.RoleCommand) (contracts.DatabaseRole, error) {
	return contracts.DatabaseRole{}, nil
}
func (m smtMockLeasesPort) IssueLease(context.Context, contracts.IssueCommand) (contracts.IssuedLease, error) {
	return contracts.IssuedLease{}, m.err
}
func (m smtMockLeasesPort) RetrievePassword(context.Context, contracts.RetrieveCommand) (contracts.SecretValue, error) {
	return contracts.SecretValue{}, nil
}
func (m smtMockLeasesPort) RenewLease(context.Context, contracts.LeaseRef) (contracts.Lease, error) {
	return contracts.Lease{}, m.err
}
func (m smtMockLeasesPort) RevokeLease(context.Context, contracts.LeaseRef) (contracts.Lease, error) {
	return contracts.Lease{}, m.err
}
func (m smtMockLeasesPort) ListLeases(context.Context, contracts.LeaseQuery) ([]contracts.Lease, error) {
	return nil, nil
}

func TestH31_LeaseHandlerMapsPortErrors(t *testing.T) {
	cases := []struct {
		kind       kernel.PortErrorKind
		wantStatus int
	}{
		{kernel.PortErrorCredential, http.StatusServiceUnavailable},
		{kernel.PortErrorUnknown, http.StatusServiceUnavailable},
		{kernel.PortErrorUnavailable, http.StatusServiceUnavailable},
		{kernel.PortErrorInvalid, http.StatusBadRequest},
		{kernel.PortErrorThrottled, http.StatusTooManyRequests},
		{kernel.PortErrorRejected, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			h := restv1.NewSecretsHandler(smtMockLeasesPort{err: kernel.NewPortError(tc.kind, "upstream error", nil)}, 100)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/leases", strings.NewReader(`{"role":"reader"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "k-1")
			subject := &authz.SubjectContext{ID: "admin-1", TenantID: "t-1"}
			req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, subject))
			rec := httptest.NewRecorder()
			h.HandleIssueLease(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("kind %s: status = %d, want %d (body=%s)", tc.kind, rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestH30_ContractsErrorCodeAndTypeForPortError(t *testing.T) {
	if got := contracts.ErrorCode(kernel.NewPortError(kernel.PortErrorCredential, "bad auth", nil)); got != string(kernel.PortErrorCredential) {
		t.Fatalf("ErrorCode = %q, want %q", got, kernel.PortErrorCredential)
	}
	if got := contracts.ErrorType(kernel.NewPortError(kernel.PortErrorUnknown, "timeout", nil)); got != string(kernel.PortErrorUnknown) {
		t.Fatalf("ErrorType = %q, want %q", got, kernel.PortErrorUnknown)
	}
	if got := contracts.ErrorType(kernel.NewPortError(kernel.PortErrorInvalid, "sql", nil)); got != "validation" {
		t.Fatalf("ErrorType = %q, want validation", got)
	}
}

type smtUnitLeaseRepo struct {
	ports.Repository
	lease   contracts.Lease
	secret  contracts.Secret
	ver     contracts.SecretVersion
	events  []contracts.OutboxEvent
	orphans map[string]contracts.OrphanLeaseResolution
}

func (r *smtUnitLeaseRepo) RunTenant(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *smtUnitLeaseRepo) RunRelay(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *smtUnitLeaseRepo) GetSecret(context.Context, string, string) (contracts.Secret, error) {
	return r.secret, nil
}

func (r *smtUnitLeaseRepo) ListVersions(context.Context, string, string) ([]contracts.SecretVersion, error) {
	return []contracts.SecretVersion{r.ver}, nil
}

func (r *smtUnitLeaseRepo) LockLease(context.Context, string, string) (contracts.Lease, error) {
	return r.lease, nil
}

func (r *smtUnitLeaseRepo) UpdateLease(_ context.Context, l contracts.Lease) error {
	r.lease = l
	return nil
}

func (r *smtUnitLeaseRepo) DueLeases(_ context.Context, now time.Time, _ int) ([]contracts.LeaseKey, error) {
	if r.lease.DueAt != nil && !r.lease.DueAt.After(now) {
		return []contracts.LeaseKey{{TenantID: r.lease.TenantID, PublicID: r.lease.PublicID}}, nil
	}
	return nil, nil
}

func (r *smtUnitLeaseRepo) AppendEvent(_ context.Context, ev contracts.OutboxEvent) error {
	r.events = append(r.events, ev)
	return nil
}

func (r *smtUnitLeaseRepo) UpsertOrphanResolution(_ context.Context, item contracts.OrphanLeaseResolution) error {
	if r.orphans == nil {
		r.orphans = map[string]contracts.OrphanLeaseResolution{}
	}
	if _, exists := r.orphans[item.LeaseID]; !exists {
		r.orphans[item.LeaseID] = item
	}
	return nil
}

func (r *smtUnitLeaseRepo) ResolveOrphanResolution(_ context.Context, _, leaseID, resolvedBy string, resolvedAt time.Time) error {
	if item, exists := r.orphans[leaseID]; exists && item.Status == contracts.OrphanResolutionOpen {
		item.Status, item.ResolvedBy, item.ResolvedAt = contracts.OrphanResolutionResolved, resolvedBy, &resolvedAt
		r.orphans[leaseID] = item
	}
	return nil
}

type smtUnitKeyWrap struct{ dsn string }

func (k smtUnitKeyWrap) Seal(context.Context, string, contracts.SecretValue, ports.Binding) (contracts.Envelope, error) {
	return contracts.Envelope{}, nil
}

func (k smtUnitKeyWrap) Open(context.Context, contracts.Envelope, ports.Binding) (contracts.SecretValue, error) {
	return contracts.NewSecretValue([]byte(k.dsn)), nil
}

type smtUnitProvisioner struct {
	*adapters.PostgresProvisioner
	err error
}

func (p *smtUnitProvisioner) Revoke(context.Context, contracts.SecretValue, string) error {
	return p.err
}

func TestI152_OrphanedRevocationRecordsPortErrorCodeAndOutboxEvent(t *testing.T) {
	clock := &smtClock{}
	now := clock.Now()
	due := now.Add(contracts.Seconds(smtHour))
	repo := &smtUnitLeaseRepo{
		secret: contracts.Secret{ID: "sec-1", TenantID: "t-1", Path: "db/admin", State: contracts.StateActive, CurrentVersion: 1},
		ver:    contracts.SecretVersion{ID: "ver-1", TenantID: "t-1", SecretID: "sec-1", Version: 1, State: contracts.StateActive},
		lease: contracts.Lease{
			ID: "l-1", PublicID: "lease_1", TenantID: "t-1", RoleName: "reader", ConnectionPath: "db/admin",
			Username: contracts.UsernamePrefix + "0123456789abcdef0123456789abcdef", Target: "db.internal:5432/app",
			State: contracts.LeaseActive, Version: 1, IssuedAt: now, ExpiresAt: due, MaxExpiresAt: due, DueAt: &due,
		},
	}
	prov := &smtUnitProvisioner{
		PostgresProvisioner: adapters.NewPostgresProvisioner(1),
		err:                 kernel.NewPortError(kernel.PortErrorCredential, "target database sqlstate 28P01", nil),
	}
	svc := service.NewSecretsService(service.Deps{
		Repo: repo, Keys: smtUnitKeyWrap{dsn: smtAdminDSN}, Databases: prov,
		Runtime: contracts.Runtime{IDs: contracts.DefaultRuntime().IDs, Clock: clock},
		Config:  contracts.Config{AllowedDatabaseHosts: []string{"db.internal"}},
	})
	cfg := contracts.Config{}.WithDefaults()
	_, err := svc.RevokeLease(context.Background(), contracts.LeaseRef{TenantID: "t-1", Actor: "admin", PublicID: "lease_1", ExpectedVersion: 1})
	smtMust(t, err)
	for round := 1; round <= cfg.MaxRevokeAttempts; round++ {
		clock.offset = round * smtHour
		_, err = svc.SweepLeases(context.Background(), smtSweepLimit)
		smtMust(t, err)
	}
	if repo.lease.State != contracts.LeaseOrphaned || repo.lease.DueAt != nil {
		t.Fatalf("expected orphaned lease with nil DueAt, got state=%s due=%v", repo.lease.State, repo.lease.DueAt)
	}
	if repo.lease.LastErrorCode != string(kernel.PortErrorCredential) {
		t.Fatalf("LastErrorCode = %q, want %q", repo.lease.LastErrorCode, kernel.PortErrorCredential)
	}
	if last := repo.events[len(repo.events)-1]; last.Type != contracts.EventLeaseOrphaned || last.Payload.Outcome != contracts.OutcomeSuccess {
		t.Fatalf("expected EventLeaseOrphaned in outbox, got %+v", last)
	}
	if item := repo.orphans[repo.lease.ID]; item.Status != contracts.OrphanResolutionOpen || item.LastErrorCode != string(kernel.PortErrorCredential) {
		t.Fatalf("expected durable open orphan resolution item, got %+v", item)
	}
	prov.err = nil
	done, err := svc.RevokeLease(context.Background(), contracts.LeaseRef{TenantID: "t-1", Actor: "admin", PublicID: "lease_1", ExpectedVersion: repo.lease.Version})
	smtMust(t, err)
	if done.State != contracts.LeaseRevoked || done.LastErrorCode != "" {
		t.Fatalf("expected manual recovery to LeaseRevoked with cleared error code, got %+v", done)
	}
	if item := repo.orphans[repo.lease.ID]; item.Status != contracts.OrphanResolutionResolved || item.ResolvedAt == nil {
		t.Fatalf("expected orphan resolution item resolved after manual recovery, got %+v", item)
	}
}
