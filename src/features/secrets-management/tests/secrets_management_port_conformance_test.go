package tests

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"sync"
	"testing"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/secrets-management/internal/service"
)

const smtSubject = "payments/api"

type testMemoryKMS struct {
	mu   sync.RWMutex
	keys map[string][]byte
}

func newTestMemoryKMS() *testMemoryKMS {
	return &testMemoryKMS{keys: make(map[string][]byte)}
}

func (m *testMemoryKMS) RegisterKey(keyURI string, key []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys[keyURI] = key
	return nil
}

func (m *testMemoryKMS) Encrypt(_ context.Context, keyURI string, plaintext []byte) ([]byte, error) {
	m.mu.RLock()
	key, ok := m.keys[keyURI]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("kms key uri not found: " + keyURI)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, []byte(keyURI)), nil
}

func (m *testMemoryKMS) Decrypt(_ context.Context, keyURI string, ciphertext []byte) ([]byte, error) {
	m.mu.RLock()
	key, ok := m.keys[keyURI]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("kms key uri not found: " + keyURI)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	return gcm.Open(nil, ciphertext[:ns], ciphertext[ns:], []byte(keyURI))
}

type smtKMS struct {
	*testMemoryKMS
	calls int
	down  bool
}

func (k *smtKMS) Encrypt(ctx context.Context, uri string, in []byte) ([]byte, error) {
	k.calls++
	if k.down {
		return nil, errors.New("kms down")
	}
	return k.testMemoryKMS.Encrypt(ctx, uri, in)
}

type smtPublisher struct {
	events []contracts.OutboxEvent
	fail   bool
}

func (p *smtPublisher) Publish(_ context.Context, ev contracts.OutboxEvent) error {
	if p.fail {
		return errors.New("broker down")
	}
	p.events = append(p.events, ev)
	return nil
}

type smtFixture struct {
	svc    *service.SecretsService
	repo   ports.Repository
	kms    *smtKMS
	pub    *smtPublisher
	tenant string
	keyURI string
}

func smtUnique(t *testing.T, prefix string) string {
	t.Helper()
	id, err := contracts.DefaultRuntime().IDs.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return prefix + "-" + id
}

func smtNewFixture(t *testing.T, repo ports.Repository) smtFixture {
	t.Helper()
	f := smtFixture{repo: repo, kms: &smtKMS{testMemoryKMS: newTestMemoryKMS()}, pub: &smtPublisher{}, tenant: smtUnique(t, "tenant")}
	f.keyURI = "projects/p/locations/l/keyRings/r/cryptoKeys/" + f.tenant
	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		t.Fatal(err)
	}
	if err := f.kms.RegisterKey(f.keyURI, kek); err != nil {
		t.Fatal(err)
	}
	f.svc = service.NewSecretsService(service.Deps{Repo: repo, Keys: adapters.NewKMSKeyWrap(f.kms), Publisher: f.pub, Runtime: contracts.DefaultRuntime()})
	smtMust(t, f.svc.RegisterTenantKey(context.Background(), contracts.KeyCommand{TenantID: f.tenant, KeyURI: f.keyURI, Actor: "admin"}))
	return f
}

func smtMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f smtFixture) ref(path string) contracts.SecretRef {
	return contracts.SecretRef{TenantID: f.tenant, Path: path, Actor: "admin"}
}

func (f smtFixture) write(path, value string) contracts.WriteCommand {
	return contracts.WriteCommand{SecretRef: f.ref(path), Value: contracts.NewSecretValue([]byte(value))}
}

func (f smtFixture) access(path string) contracts.AccessCommand {
	return contracts.AccessCommand{SecretRef: f.ref(path), Subject: contracts.Subject{Kind: contracts.SubjectServiceAccount, Ref: smtSubject}}
}

func (f smtFixture) drain(t *testing.T) []string {
	t.Helper()
	for {
		n, err := f.svc.RelayPending(context.Background(), contracts.Config{}.WithDefaults().RelayBatchSize)
		smtMust(t, err)
		if n == 0 {
			break
		}
	}
	var types []string
	for _, ev := range f.pub.events {
		if ev.TenantID == f.tenant {
			types = append(types, ev.Type)
		}
	}
	return types
}

func smtWantRead(t *testing.T, f smtFixture, path, want string) {
	t.Helper()
	got, err := f.svc.ReadSecret(context.Background(), f.access(path))
	smtMust(t, err)
	if string(got.Reveal()) != want {
		t.Fatalf("read %s returned the wrong value", path)
	}
}

func smtConformLifecycle(t *testing.T, repo ports.Repository) {
	f, ctx := smtNewFixture(t, repo), context.Background()
	_, err := f.svc.CreateSecret(ctx, f.write("db/password", "v1-value"))
	smtMust(t, err)
	if _, err = f.svc.CreateSecret(ctx, f.write("db/password", "again")); !errors.Is(err, contracts.ErrDuplicate) {
		t.Fatalf("duplicate path: %v", err)
	}
	if _, err = f.svc.ReadSecret(ctx, f.access("db/password")); !errors.Is(err, contracts.ErrNotBound) {
		t.Fatalf("unbound read: %v", err)
	}
	smtMust(t, f.svc.BindSubject(ctx, f.access("db/password")))
	smtWantRead(t, f, "db/password", "v1-value")
	updated, err := f.svc.PutVersion(ctx, f.write("db/password", "v2-value"))
	smtMust(t, err)
	smtWantRead(t, f, "db/password", "v2-value")
	list, err := f.svc.ListSecrets(ctx, contracts.ListQuery{TenantID: f.tenant})
	smtMust(t, err)
	if updated.CurrentVersion != 2 || len(list) != 1 || list[0].CurrentVersion != 2 {
		t.Fatalf("versioning: %+v %+v", updated, list)
	}
	smtConformRevoke(t, f)
}

func smtConformRevoke(t *testing.T, f smtFixture) {
	ctx := context.Background()
	smtMust(t, f.svc.RevokeSecret(ctx, f.ref("db/password")))
	_, readErr := f.svc.ReadSecret(ctx, f.access("db/password"))
	_, putErr := f.svc.PutVersion(ctx, f.write("db/password", "v3"))
	for _, err := range []error{readErr, putErr, f.svc.RevokeSecret(ctx, f.ref("db/password"))} {
		if !errors.Is(err, contracts.ErrRevoked) {
			t.Fatalf("revoked must be terminal: %v", err)
		}
	}
	want := []string{
		contracts.EventTenantKeyAdded, contracts.EventSecretCreated, contracts.EventAccessDenied,
		contracts.EventSubjectBound, contracts.EventSecretAccessed, contracts.EventVersionAdded,
		contracts.EventSecretAccessed, contracts.EventSecretRevoked, contracts.EventAccessDenied,
	}
	got := f.drain(t)
	counts := map[string]int{}
	for _, e := range got {
		counts[e]++
	}
	for _, e := range want {
		counts[e]--
	}
	for e, n := range counts {
		if n != 0 {
			t.Errorf("audit event %s off by %d (got %v)", e, n, got)
		}
	}
}

func smtConformFailClosed(t *testing.T, repo ports.Repository) {
	f, ctx := smtNewFixture(t, repo), context.Background()
	f.kms.calls = 0
	big := f.write("big", string(make([]byte, contracts.Config{}.WithDefaults().MaxSecretBytes+1)))
	if _, err := f.svc.CreateSecret(ctx, big); !errors.Is(err, contracts.ErrPayloadTooLarge) || f.kms.calls != 0 {
		t.Fatalf("oversize must be rejected before KMS: %v calls=%d", err, f.kms.calls)
	}
	f.kms.down = true
	if _, err := f.svc.CreateSecret(ctx, f.write("a", "x")); !errors.Is(err, contracts.ErrKeyUnavailable) {
		t.Fatalf("kms outage: %v", err)
	}
	other := f.write("a", "x")
	other.TenantID = smtUnique(t, "nokey")
	if _, err := f.svc.CreateSecret(ctx, other); !errors.Is(err, contracts.ErrNoTenantKey) {
		t.Fatalf("tenant without key: %v", err)
	}
	list, err := f.svc.ListSecrets(ctx, contracts.ListQuery{TenantID: f.tenant})
	smtMust(t, err)
	if len(list) != 0 {
		t.Fatalf("failed writes must leave nothing: %+v", list)
	}
}

func smtConformIsolationAndRollback(t *testing.T, repo ports.Repository) {
	a, b, ctx := smtNewFixture(t, repo), smtNewFixture(t, repo), context.Background()
	_, err := a.svc.CreateSecret(ctx, a.write("shared/path", "of-a"))
	smtMust(t, err)
	_, err = b.svc.CreateSecret(ctx, b.write("shared/path", "of-b"))
	smtMust(t, err)
	smtMust(t, a.svc.BindSubject(ctx, a.access("shared/path")))
	smtMust(t, b.svc.BindSubject(ctx, b.access("shared/path")))
	smtWantRead(t, a, "shared/path", "of-a")
	smtWantRead(t, b, "shared/path", "of-b")
	boom := errors.New("boom")
	err = repo.RunTenant(ctx, a.tenant, func(ctx context.Context) error {
		secret, getErr := repo.GetSecret(ctx, a.tenant, "shared/path")
		smtMust(t, getErr)
		secret.CurrentVersion++
		smtMust(t, repo.UpdateSecret(ctx, secret))
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("unit of work must surface the error: %v", err)
	}
	smtWantRead(t, a, "shared/path", "of-a")
}

func smtConformRelayRetry(t *testing.T, repo ports.Repository) {
	f := smtNewFixture(t, repo)
	f.pub.fail = true
	if n, err := f.svc.RelayPending(context.Background(), 10); err == nil || n != 0 {
		t.Fatalf("publish failure must surface: n=%d err=%v", n, err)
	}
	f.pub.fail = false
	if got := f.drain(t); len(got) != 1 {
		t.Fatalf("event must be redelivered once: %v", got)
	}
}

func smtConformance(t *testing.T, repo ports.Repository) {
	t.Run("lifecycle", func(t *testing.T) { smtConformLifecycle(t, repo) })
	t.Run("fail-closed", func(t *testing.T) { smtConformFailClosed(t, repo) })
	t.Run("isolation-rollback", func(t *testing.T) { smtConformIsolationAndRollback(t, repo) })
	t.Run("relay-retry", func(t *testing.T) { smtConformRelayRetry(t, repo) })
	t.Run("leases", func(t *testing.T) { smtConformLeases(t, repo) })
}

func TestP002_EnvelopeIsBoundToTenantPathAndVersion(t *testing.T) {
	f, ctx := smtNewFixture(t, adapters.NewPostgresAdapter(smtOpenDB(t))), context.Background()
	wrap := adapters.NewKMSKeyWrap(f.kms)
	bound := ports.Binding{TenantID: f.tenant, Path: "p", Version: 1}
	env, err := wrap.Seal(ctx, f.keyURI, contracts.NewSecretValue([]byte(smtPlain)), bound)
	smtMust(t, err)
	for _, other := range []ports.Binding{{TenantID: "x", Path: "p", Version: 1}, {TenantID: f.tenant, Path: "q", Version: 1}, {TenantID: f.tenant, Path: "p", Version: 2}} {
		if _, err = wrap.Open(ctx, env, other); !errors.Is(err, contracts.ErrTampered) {
			t.Errorf("moved envelope opened under %+v: %v", other, err)
		}
	}
	env.Ciphertext[0] ^= 1
	if _, err = wrap.Open(ctx, env, bound); !errors.Is(err, contracts.ErrTampered) {
		t.Errorf("tampered ciphertext: %v", err)
	}
	if _, err = adapters.NewKMSKeyWrap(nil).Open(ctx, env, bound); !errors.Is(err, contracts.ErrKeyUnavailable) {
		t.Errorf("missing KMS client must fail closed: %v", err)
	}
}
