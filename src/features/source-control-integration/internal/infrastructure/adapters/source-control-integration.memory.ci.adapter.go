/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL MEMORY CI, CHANGE, INBOX AND OUTBOX STORE (V.3 role 11)

 1. Role:
    - CIStore, ChangeStore, InboxStore, EventAppender and OutboxRelay for the memory adapter.
 2. Invariants:
    - Run keys, change keys and webhook delivery ids are unique per tenant, matching the Postgres unique indexes.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func bindTenant(b contracts.CIBinding) string { return b.TenantID }
func bindPublic(b contracts.CIBinding) string { return b.PublicID }
func runTenant(r contracts.CIRun) string      { return r.TenantID }
func runPublic(r contracts.CIRun) string      { return r.PublicID }

func (m *MemoryAdapter) InsertBinding(ctx context.Context, b contracts.CIBinding) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, other := range m.data.bindings {
		if other.TenantID == b.TenantID && other.RepositoryID == b.RepositoryID && other.CISystem == b.CISystem && other.PipelineRef == b.PipelineRef {
			return contracts.ErrDuplicate
		}
	}
	m.data.bindings[b.PublicID] = b
	return nil
}

func (m *MemoryAdapter) GetBinding(ctx context.Context, tenantID, publicID string) (contracts.CIBinding, error) {
	return memGet(ctx, m.data.bindings, publicID, bindTenant, tenantID)
}

func (m *MemoryAdapter) ListBindings(ctx context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	keep := func(b contracts.CIBinding) bool {
		return b.TenantID == q.TenantID && (q.ParentID == "" || b.RepositoryID == q.ParentID)
	}
	return memList(m.data.bindings, keep, bindPublic, q.AfterID, q.Limit), nil
}

func (m *MemoryAdapter) CountBindings(ctx context.Context, tenantID, repositoryID string) (int, error) {
	rows, err := m.ListBindings(ctx, contracts.ListQuery{TenantID: tenantID, ParentID: repositoryID})
	return len(rows), err
}

func (m *MemoryAdapter) InsertRun(ctx context.Context, r contracts.CIRun) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, other := range m.data.runs {
		if other.TenantID == r.TenantID && other.BindingID == r.BindingID && other.IdempotencyKey == r.IdempotencyKey {
			return contracts.ErrDuplicate
		}
	}
	m.data.runs[r.PublicID] = r
	return nil
}

func (m *MemoryAdapter) GetRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error) {
	return memGet(ctx, m.data.runs, publicID, runTenant, tenantID)
}

func (m *MemoryAdapter) LockRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error) {
	return m.GetRun(ctx, tenantID, publicID)
}

func (m *MemoryAdapter) UpdateRun(ctx context.Context, r contracts.CIRun) error {
	if _, err := m.GetRun(ctx, r.TenantID, r.PublicID); err != nil {
		return err
	}
	m.data.runs[r.PublicID] = r
	return nil
}

func (m *MemoryAdapter) ListRuns(ctx context.Context, q contracts.ListQuery) ([]contracts.CIRun, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	keep := func(r contracts.CIRun) bool {
		return r.TenantID == q.TenantID && (q.ParentID == "" || r.BindingID == q.ParentID) && (q.RepositoryID == "" || r.RepositoryID == q.RepositoryID) && (q.StateFilter == "" || r.State == q.StateFilter)
	}
	return memList(m.data.runs, keep, runPublic, q.AfterID, q.Limit), nil
}

func (m *MemoryAdapter) FindRunByKey(ctx context.Context, tenantID, bindingID, key string) (contracts.CIRun, error) {
	rows, err := m.ListRuns(ctx, contracts.ListQuery{TenantID: tenantID, ParentID: bindingID})
	for _, r := range rows {
		if r.IdempotencyKey == key {
			return r, nil
		}
	}
	if err != nil {
		return contracts.CIRun{}, err
	}
	return contracts.CIRun{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) FindRunByProviderID(ctx context.Context, tenantID, repositoryID, providerRunID string) (contracts.CIRun, error) {
	rows, err := m.ListRuns(ctx, contracts.ListQuery{TenantID: tenantID})
	for _, r := range rows {
		if r.RepositoryID == repositoryID && r.ProviderRunID == providerRunID {
			return r, nil
		}
	}
	if err != nil {
		return contracts.CIRun{}, err
	}
	return contracts.CIRun{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) OpenRuns(ctx context.Context, limit int) ([]contracts.RunKey, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var keys []contracts.RunKey
	for _, r := range m.data.runs {
		if r.State == contracts.RunQueued || r.State == contracts.RunRunning {
			keys = append(keys, contracts.RunKey{TenantID: r.TenantID, PublicID: r.PublicID})
		}
	}
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	return keys, nil
}

func (m *MemoryAdapter) ReserveOperation(ctx context.Context, op contracts.Operation) (contracts.Operation, bool, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.Operation{}, false, err
	}
	key := op.TenantID + "|" + op.Key
	if existing, taken := m.data.operations[key]; taken {
		return existing, false, nil
	}
	m.data.operations[key] = op
	return op, true, nil
}

func (m *MemoryAdapter) CompleteOperation(ctx context.Context, op contracts.Operation) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	key := op.TenantID + "|" + op.Key
	if _, ok := m.data.operations[key]; !ok {
		return contracts.ErrNotFound
	}
	m.data.operations[key] = op
	return nil
}

func (m *MemoryAdapter) PutExternalID(ctx context.Context, e contracts.ExternalID) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, existing := range m.data.externals {
		if existing.TenantID == e.TenantID && existing.System == e.System && existing.Kind == e.Kind &&
			(existing.ExternalID == e.ExternalID || existing.OwnerID == e.OwnerID) {
			return contracts.ErrDuplicate
		}
	}
	m.data.externals[e.TenantID+"|"+e.System+"|"+e.Kind+"|"+e.ExternalID] = e
	return nil
}

func (m *MemoryAdapter) FindExternalOwner(ctx context.Context, tenantID, kind, externalID string) (contracts.ExternalID, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.ExternalID{}, err
	}
	for _, e := range m.data.externals {
		if e.TenantID == tenantID && e.Kind == kind && e.ExternalID == externalID {
			return e, nil
		}
	}
	return contracts.ExternalID{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) FindExternalOwnerRelay(ctx context.Context, kind, externalID string) (contracts.ExternalID, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.ExternalID{}, err
	}
	for _, e := range m.data.externals {
		if e.Kind == kind && e.ExternalID == externalID {
			return e, nil
		}
	}
	return contracts.ExternalID{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) InsertInbox(ctx context.Context, e contracts.InboxEntry) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	key := e.TenantID + "|" + e.ConnectionID + "|" + e.DeliveryID
	if _, taken := m.data.inbox[key]; taken {
		return contracts.ErrDuplicate
	}
	m.data.inbox[key] = InboxItem{entry: e}
	return nil
}

func (m *MemoryAdapter) CountInboxSince(ctx context.Context, tenantID, connectionID string, since time.Time) (int, error) {
	if err := requireUnit(ctx); err != nil {
		return 0, err
	}
	count := 0
	for _, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ConnectionID == connectionID && !item.entry.ReceivedAt.Before(since) {
			count++
		}
	}
	return count, nil
}

func (m *MemoryAdapter) PendingInbox(ctx context.Context, maxAttempts, limit int) ([]contracts.InboxEntry, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.InboxEntry
	for _, item := range m.data.inbox {
		if !item.processed && item.entry.DeadLetteredAt == nil && item.attempts < maxAttempts && (limit <= 0 || len(out) < limit) {
			out = append(out, item.entry)
		}
	}
	return out, nil
}

func (m *MemoryAdapter) MarkInboxProcessed(ctx context.Context, tenantID, id string, at time.Time) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for key, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ID == id {
			item.processed = true
			item.entry.ProcessedAt = &at
			item.entry.LastError = ""
			m.data.inbox[key] = item
		}
	}
	return nil
}

func (m *MemoryAdapter) MarkInboxFailed(ctx context.Context, tenantID, id, lastError string) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for key, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ID == id {
			item.attempts++
			item.entry.Attempts = item.attempts
			item.entry.LastError = lastError
			m.data.inbox[key] = item
		}
	}
	return nil
}

func (m *MemoryAdapter) PruneInbox(ctx context.Context, before time.Time) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for key, item := range m.data.inbox {
		if item.entry.ReceivedAt.Before(before) {
			delete(m.data.inbox, key)
		}
	}
	return nil
}

func (m *MemoryAdapter) AppendEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	m.data.outbox = append(m.data.outbox, outboxRow{event: ev})
	return nil
}

func (m *MemoryAdapter) ClaimPending(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.OutboxEvent
	for _, row := range m.data.outbox {
		if !row.published && len(out) < limit {
			out = append(out, row.event)
		}
	}
	return out, nil
}

func (m *MemoryAdapter) MarkPublished(ctx context.Context, tenantID, eventID string) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for i, row := range m.data.outbox {
		if row.event.ID == eventID && row.event.TenantID == tenantID {
			m.data.outbox[i].published = true
			m.data.outbox[i].at = row.event.OccurredAt
		}
	}
	return nil
}

func (m *MemoryAdapter) PrunePublished(ctx context.Context, retention time.Duration) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	kept := m.data.outbox[:0:0]
	for _, row := range m.data.outbox {
		if !row.published || time.Since(row.at) < retention {
			kept = append(kept, row)
		}
	}
	m.data.outbox = kept
	return nil
}

func (m *MemoryAdapter) Events() []contracts.OutboxEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]contracts.OutboxEvent, 0, len(m.data.outbox))
	for _, row := range m.data.outbox {
		out = append(out, row.event)
	}
	return out
}
