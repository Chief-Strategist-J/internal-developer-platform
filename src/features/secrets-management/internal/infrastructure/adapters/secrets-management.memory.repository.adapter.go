/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT MEMORY ADAPTER (V.3 role 11, TS-02)

 1. Role:
    - In-memory Repository passing the same conformance suite as postgres.
 2. Invariants:
    - A unit of work operates on a copy that replaces the state only on success; a tenant unit of work cannot see other tenants.
    - Zero inline comments below this header.
*/
package adapters

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

type memoryKey struct{}

type memoryEvent struct {
	event     contracts.OutboxEvent
	published bool
}

type memoryState struct {
	keys     map[string]contracts.TenantKey
	secrets  map[string]contracts.Secret
	versions map[string]contracts.SecretVersion
	bindings map[string]contracts.Binding
	outbox   map[string]memoryEvent
	roles    map[string]contracts.DatabaseRole
	leases   map[string]contracts.Lease
	handles  map[string]contracts.Retrieval
}

type memoryTx struct {
	state  memoryState
	tenant string
	relay  bool
}

type MemoryAdapter struct {
	mu    sync.Mutex
	state memoryState
}

func NewMemoryAdapter() *MemoryAdapter {
	return &MemoryAdapter{state: memoryState{
		keys:     map[string]contracts.TenantKey{},
		secrets:  map[string]contracts.Secret{},
		versions: map[string]contracts.SecretVersion{},
		bindings: map[string]contracts.Binding{},
		outbox:   map[string]memoryEvent{},
		roles:    map[string]contracts.DatabaseRole{},
		leases:   map[string]contracts.Lease{},
		handles:  map[string]contracts.Retrieval{},
	}}
}

func (s memoryState) clone() memoryState {
	return memoryState{
		maps.Clone(s.keys), maps.Clone(s.secrets), maps.Clone(s.versions), maps.Clone(s.bindings), maps.Clone(s.outbox),
		maps.Clone(s.roles), maps.Clone(s.leases), maps.Clone(s.handles),
	}
}

func (a *MemoryAdapter) run(ctx context.Context, tx *memoryTx, fn func(context.Context) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	tx.state = a.state.clone()
	if err := fn(context.WithValue(ctx, memoryKey{}, tx)); err != nil {
		return err
	}
	a.state = tx.state
	return nil
}

func (a *MemoryAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, &memoryTx{tenant: tenantID}, fn)
}

func (a *MemoryAdapter) RunRelay(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, &memoryTx{relay: true}, fn)
}

func tenantState(ctx context.Context, tenantID string) (*memoryState, error) {
	tx, ok := ctx.Value(memoryKey{}).(*memoryTx)
	if !ok || tx.tenant != tenantID {
		return nil, errors.New("secrets repository requires a unit of work for the tenant")
	}
	return &tx.state, nil
}

func relayState(ctx context.Context) (*memoryState, error) {
	tx, ok := ctx.Value(memoryKey{}).(*memoryTx)
	if !ok || !tx.relay {
		return nil, errors.New("secrets relay requires a relay unit of work")
	}
	return &tx.state, nil
}

func (a *MemoryAdapter) InsertTenantKey(ctx context.Context, k contracts.TenantKey) error {
	st, err := tenantState(ctx, k.TenantID)
	if err != nil {
		return err
	}
	if _, exists := st.keys[k.TenantID]; exists {
		return contracts.ErrDuplicate
	}
	st.keys[k.TenantID] = k
	return nil
}

func (a *MemoryAdapter) ActiveTenantKey(ctx context.Context, tenantID string) (contracts.TenantKey, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.TenantKey{}, err
	}
	key, ok := st.keys[tenantID]
	if !ok {
		return key, contracts.ErrNotFound
	}
	return key, nil
}

func (a *MemoryAdapter) InsertSecret(ctx context.Context, s contracts.Secret) error {
	_, err := a.GetSecret(ctx, s.TenantID, s.Path)
	if err == nil {
		return contracts.ErrDuplicate
	}
	if !errors.Is(err, contracts.ErrNotFound) {
		return err
	}
	return a.UpdateSecret(ctx, s)
}

func (a *MemoryAdapter) GetSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.Secret{}, err
	}
	s, ok := st.secrets[tenantID+"\x00"+path]
	if !ok {
		return s, contracts.ErrNotFound
	}
	return s, nil
}

func (a *MemoryAdapter) SecretByPublicID(ctx context.Context, tenantID, publicID string) (contracts.Secret, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.Secret{}, err
	}
	for _, s := range st.secrets {
		if s.TenantID == tenantID && s.PublicID == publicID {
			return s, nil
		}
	}
	return contracts.Secret{}, contracts.ErrNotFound
}

func (a *MemoryAdapter) LockSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error) {
	return a.GetSecret(ctx, tenantID, path)
}

func (a *MemoryAdapter) UpdateSecret(ctx context.Context, s contracts.Secret) error {
	st, err := tenantState(ctx, s.TenantID)
	if err != nil {
		return err
	}
	st.secrets[s.TenantID+"\x00"+s.Path] = s
	return nil
}

func (a *MemoryAdapter) ListSecrets(ctx context.Context, q contracts.ListQuery) ([]contracts.Secret, error) {
	st, err := tenantState(ctx, q.TenantID)
	if err != nil {
		return nil, err
	}
	var out []contracts.Secret
	for _, s := range st.secrets {
		if s.TenantID == q.TenantID && s.Path > q.AfterPath {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(x, y contracts.Secret) int { return cmp.Compare(x.Path, y.Path) })
	return out[:min(len(out), q.Limit)], nil
}

func (a *MemoryAdapter) InsertVersion(ctx context.Context, v contracts.SecretVersion) error {
	return a.UpdateVersionState(ctx, v)
}

func (a *MemoryAdapter) ListVersions(ctx context.Context, tenantID, secretID string) ([]contracts.SecretVersion, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var out []contracts.SecretVersion
	for _, v := range st.versions {
		if v.TenantID == tenantID && v.SecretID == secretID {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(x, y contracts.SecretVersion) int { return cmp.Compare(x.Version, y.Version) })
	return out, nil
}

func (a *MemoryAdapter) UpdateVersionState(ctx context.Context, v contracts.SecretVersion) error {
	st, err := tenantState(ctx, v.TenantID)
	if err != nil {
		return err
	}
	st.versions[v.TenantID+"\x00"+v.ID] = v
	return nil
}

func bindingKey(b contracts.Binding) string {
	return b.TenantID + "\x00" + b.SecretID + "\x00" + b.Subject.Kind + "\x00" + b.Subject.Ref
}

func (a *MemoryAdapter) InsertBinding(ctx context.Context, b contracts.Binding) error {
	st, err := tenantState(ctx, b.TenantID)
	if err != nil {
		return err
	}
	if _, exists := st.bindings[bindingKey(b)]; exists {
		return contracts.ErrDuplicate
	}
	st.bindings[bindingKey(b)] = b
	return nil
}

func (a *MemoryAdapter) HasBinding(ctx context.Context, b contracts.Binding) (bool, error) {
	st, err := tenantState(ctx, b.TenantID)
	if err != nil {
		return false, err
	}
	_, ok := st.bindings[bindingKey(b)]
	return ok, nil
}

func (a *MemoryAdapter) AppendEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	st, err := tenantState(ctx, ev.TenantID)
	if err != nil {
		return err
	}
	st.outbox[ev.TenantID+"\x00"+ev.ID] = memoryEvent{event: ev}
	return nil
}

func (a *MemoryAdapter) ClaimPending(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	st, err := relayState(ctx)
	if err != nil {
		return nil, err
	}
	var out []contracts.OutboxEvent
	for _, row := range st.outbox {
		if !row.published {
			out = append(out, row.event)
		}
	}
	slices.SortFunc(out, func(x, y contracts.OutboxEvent) int {
		return cmp.Or(x.OccurredAt.Compare(y.OccurredAt), cmp.Compare(x.ID, y.ID))
	})
	return out[:min(len(out), limit)], nil
}

func (a *MemoryAdapter) MarkPublished(ctx context.Context, tenantID, eventID string) error {
	st, err := relayState(ctx)
	if err != nil {
		return err
	}
	row := st.outbox[tenantID+"\x00"+eventID]
	row.published = true
	st.outbox[tenantID+"\x00"+eventID] = row
	return nil
}

func (a *MemoryAdapter) PrunePublished(ctx context.Context, _ time.Duration) error {
	_, err := relayState(ctx)
	return err
}
