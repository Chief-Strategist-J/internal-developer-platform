/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE MEMORY REPOSITORY ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - Concurrency-safe in-memory RepositoryPort for hermetic tests and local development; same observable contract as the PostgreSQL adapter.
2. Invariants:
   - Every by-id read is keyed by tenant and answers ErrNotFound on mismatch; lists never cross tenants.
   - Optimistic versioning on runs; the stack lock is compare-and-set; state held here is safe to lose on restart.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/machines"
)

type MemoryRepositoryAdapter struct {
	mu        sync.Mutex
	runs      map[string]contracts.Run
	stacks    map[string]contracts.Stack
	resources map[string]contracts.Resource
	settings  map[string]contracts.Settings
	savings   map[string]contracts.Savings
	drift     map[string]contracts.DriftFinding
	states    map[string]contracts.StateMeta
	outbox    map[string]contracts.OutboxEvent
	published map[string]bool
	order     []string
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{
		runs: map[string]contracts.Run{}, stacks: map[string]contracts.Stack{}, resources: map[string]contracts.Resource{},
		settings: map[string]contracts.Settings{}, savings: map[string]contracts.Savings{}, drift: map[string]contracts.DriftFinding{},
		states: map[string]contracts.StateMeta{}, outbox: map[string]contracts.OutboxEvent{}, published: map[string]bool{},
	}
}

func scoped(tenant, id string) string {
	return tenant + "|" + id
}

func clone[T any](v T) T {
	var out T
	raw, _ := json.Marshal(v)
	_ = json.Unmarshal(raw, &out)
	return out
}

func (a *MemoryRepositoryAdapter) enqueue(ctx context.Context, ev contracts.OutboxEvent) {
	ev.TraceContext = stampTrace(ctx, ev.TraceContext)
	if _, exists := a.outbox[ev.ID]; exists {
		return
	}
	a.outbox[ev.ID] = ev
	a.order = append(a.order, ev.ID)
}

func (a *MemoryRepositoryAdapter) CreateRun(ctx context.Context, run contracts.Run, ev contracts.OutboxEvent) (contracts.Run, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, existing := range a.runs {
		if existing.TenantID == run.TenantID && existing.IdempotencyKey == run.IdempotencyKey && run.IdempotencyKey != "" {
			if existing.RequestHash != run.RequestHash {
				return contracts.Run{}, false, contracts.ErrConflict
			}
			return clone(existing), false, nil
		}
	}
	run.Version = 1
	a.runs[scoped(run.TenantID, run.PublicID)] = clone(run)
	a.enqueue(ctx, ev)
	return clone(run), true, nil
}

func (a *MemoryRepositoryAdapter) GetRun(_ context.Context, tenantID, publicID string) (contracts.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[scoped(tenantID, publicID)]
	if !ok {
		return contracts.Run{}, contracts.ErrNotFound
	}
	return clone(run), nil
}

func (a *MemoryRepositoryAdapter) ListRuns(_ context.Context, tenantID string, f contracts.RunFilter) ([]contracts.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Run
	for _, run := range a.runs {
		if run.TenantID == tenantID && (f.Status == "" || run.Status == f.Status) {
			out = append(out, clone(run))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].PublicID < out[j].PublicID
	})
	return out, nil
}

func (a *MemoryRepositoryAdapter) SaveRun(ctx context.Context, run contracts.Run, ev *contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.runs[scoped(run.TenantID, run.PublicID)]
	if !ok {
		return contracts.ErrNotFound
	}
	if cur.Version != run.Version {
		return contracts.ErrVersion
	}
	run.Version++
	a.runs[scoped(run.TenantID, run.PublicID)] = clone(run)
	if ev != nil {
		a.enqueue(ctx, *ev)
	}
	return nil
}

func (a *MemoryRepositoryAdapter) TenantSpend(_ context.Context, tenantID string) (float64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	total := 0.0
	for _, r := range a.resources {
		if r.TenantID == tenantID && r.Status == contracts.ResourceActive {
			total += r.Monthly
		}
	}
	return total, nil
}

func (a *MemoryRepositoryAdapter) GetResource(_ context.Context, tenantID, publicID string) (contracts.Resource, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.resources[scoped(tenantID, publicID)]
	if !ok {
		return contracts.Resource{}, contracts.ErrNotFound
	}
	return clone(r), nil
}

func (a *MemoryRepositoryAdapter) ListResources(_ context.Context, tenantID string, f contracts.ResourceFilter) ([]contracts.Resource, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Resource
	for _, r := range a.resources {
		if r.TenantID == tenantID && (f.Env == "" || r.Env == f.Env) && (f.Cloud == "" || r.Cloud == f.Cloud) {
			out = append(out, clone(r))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PublicID < out[j].PublicID })
	return out, nil
}

func (a *MemoryRepositoryAdapter) UpsertResource(_ context.Context, r contracts.Resource) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resources[scoped(r.TenantID, r.PublicID)] = clone(r)
	return nil
}

func (a *MemoryRepositoryAdapter) GetSettings(_ context.Context, tenantID string) (*contracts.Settings, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.settings[tenantID]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (a *MemoryRepositoryAdapter) SaveSettings(ctx context.Context, s contracts.Settings, ev contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.settings[s.TenantID]
	if (ok && cur.Version != s.Version-1) || (!ok && s.Version != 1) {
		return contracts.ErrVersion
	}
	a.settings[s.TenantID] = s
	a.enqueue(ctx, ev)
	return nil
}

func (a *MemoryRepositoryAdapter) ListSavings(_ context.Context, tenantID string) ([]contracts.Savings, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Savings
	for _, s := range a.savings {
		if s.TenantID == tenantID {
			out = append(out, clone(s))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PublicID < out[j].PublicID })
	return out, nil
}

func (a *MemoryRepositoryAdapter) GetSavings(_ context.Context, tenantID, publicID string) (contracts.Savings, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.savings[scoped(tenantID, publicID)]
	if !ok {
		return contracts.Savings{}, contracts.ErrNotFound
	}
	return clone(s), nil
}

func (a *MemoryRepositoryAdapter) SaveSavings(ctx context.Context, s contracts.Savings, ev *contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.savings[scoped(s.TenantID, s.PublicID)]
	if ok && cur.Version != s.Version {
		return contracts.ErrVersion
	}
	s.Version++
	a.savings[scoped(s.TenantID, s.PublicID)] = clone(s)
	if ev != nil {
		a.enqueue(ctx, *ev)
	}
	return nil
}

func (a *MemoryRepositoryAdapter) ListDrift(_ context.Context, tenantID, stackKey string) ([]contracts.DriftFinding, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.DriftFinding
	for _, f := range a.drift {
		if f.TenantID == tenantID && (stackKey == "" || f.StackKey == stackKey) {
			out = append(out, clone(f))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PublicID < out[j].PublicID })
	return out, nil
}

func (a *MemoryRepositoryAdapter) GetDrift(_ context.Context, tenantID, publicID string) (contracts.DriftFinding, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f, ok := a.drift[scoped(tenantID, publicID)]
	if !ok {
		return contracts.DriftFinding{}, contracts.ErrNotFound
	}
	return clone(f), nil
}

func (a *MemoryRepositoryAdapter) SaveDrift(ctx context.Context, f contracts.DriftFinding, ev *contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.drift[scoped(f.TenantID, f.PublicID)]
	if ok && cur.Version != f.Version {
		return contracts.ErrVersion
	}
	f.Version++
	a.drift[scoped(f.TenantID, f.PublicID)] = clone(f)
	if ev != nil {
		a.enqueue(ctx, *ev)
	}
	return nil
}

func (a *MemoryRepositoryAdapter) GetStack(_ context.Context, tenantID, key string) (*contracts.Stack, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, ok := a.stacks[scoped(tenantID, key)]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func (a *MemoryRepositoryAdapter) SaveStack(_ context.Context, st contracts.Stack) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stacks[scoped(st.TenantID, st.Key)] = st
	return nil
}

func (a *MemoryRepositoryAdapter) TryLock(_ context.Context, tenantID, key, runID string, now time.Time) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, ok := a.stacks[scoped(tenantID, key)]
	if !ok {
		st = contracts.Stack{TenantID: tenantID, Key: key, Status: contracts.StackActive}
	}
	if st.LockRunID != "" && st.LockRunID != runID {
		return false, nil
	}
	st.LockRunID, st.LockedAt = runID, now
	a.stacks[scoped(tenantID, key)] = st
	return true, nil
}

func (a *MemoryRepositoryAdapter) Unlock(_ context.Context, tenantID, key, runID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, ok := a.stacks[scoped(tenantID, key)]
	if ok && st.LockRunID == runID {
		st.LockRunID = ""
		a.stacks[scoped(tenantID, key)] = st
	}
	return nil
}

func (a *MemoryRepositoryAdapter) RecordState(_ context.Context, tenantID, runID, key string, meta contracts.StateMeta) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.states[scoped(tenantID, key+"|"+runID)] = meta
	return nil
}

func (a *MemoryRepositoryAdapter) AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enqueue(ctx, ev)
	return nil
}

func (a *MemoryRepositoryAdapter) PlatformActiveRuns(_ context.Context, limit int) ([]contracts.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Run
	for _, run := range a.runs {
		if !machines.IsTerminal(run.Status) {
			out = append(out, clone(run))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt) || (out[i].CreatedAt.Equal(out[j].CreatedAt) && out[i].PublicID < out[j].PublicID)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) PlatformCountActive(_ context.Context, cloud string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, run := range a.runs {
		if run.Cloud == cloud && machines.HoldsStackLock(run.Status) {
			n++
		}
	}
	return n, nil
}

func (a *MemoryRepositoryAdapter) PlatformStuckLocks(_ context.Context, before time.Time) ([]contracts.Stack, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Stack
	for _, st := range a.stacks {
		if st.LockRunID != "" && st.LockedAt.Before(before) {
			out = append(out, st)
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) PlatformStacksForDrift(_ context.Context, before time.Time, limit int) ([]contracts.Stack, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Stack
	for _, st := range a.stacks {
		if st.Status == contracts.StackActive && st.LockRunID == "" && st.LastDriftAt.Before(before) && (limit <= 0 || len(out) < limit) {
			out = append(out, st)
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) PlatformExpiredResources(_ context.Context, now time.Time, limit int) ([]contracts.Resource, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.Resource
	for _, r := range a.resources {
		if r.Status == contracts.ResourceActive && r.ExpiresAt != nil && r.ExpiresAt.Before(now) && (limit <= 0 || len(out) < limit) {
			out = append(out, clone(r))
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) PlatformFetchUnpublished(_ context.Context, limit int) ([]contracts.OutboxEvent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []contracts.OutboxEvent
	for _, id := range a.order {
		if !a.published[id] && (limit <= 0 || len(out) < limit) {
			out = append(out, a.outbox[id])
		}
	}
	return out, nil
}

func (a *MemoryRepositoryAdapter) PlatformMarkPublished(_ context.Context, id string, _ time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.published[id] = true
	return nil
}
