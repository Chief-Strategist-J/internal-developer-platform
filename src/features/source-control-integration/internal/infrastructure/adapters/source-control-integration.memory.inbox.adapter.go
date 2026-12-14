/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL MEMORY INBOX & DLQ ADAPTER (V.3 role 11)

 1. Role:
    - In-memory webhook dead-letter queue (DLQ) store and pending_confirmation operation_ledger lookup on MemoryAdapter.
 2. Invariants:
    - All operations require an active unit of work; cross-tenant reads or missing rows return ErrNotFound.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"slices"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func (m *MemoryAdapter) MarkInboxDeadLetter(ctx context.Context, tenantID, id, lastError string, at time.Time) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for key, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ID == id {
			item.entry.DeadLetteredAt = &at
			item.entry.LastError = lastError
			m.data.inbox[key] = item
			return nil
		}
	}
	return contracts.ErrNotFound
}

func (m *MemoryAdapter) ListDeadLetters(ctx context.Context, q contracts.ListQuery) ([]contracts.InboxEntry, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.InboxEntry
	for _, item := range m.data.inbox {
		if item.entry.TenantID == q.TenantID && item.entry.DeadLetteredAt != nil && item.entry.ID > q.AfterID {
			out = append(out, item.entry)
		}
	}
	slices.SortFunc(out, func(a, b contracts.InboxEntry) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (m *MemoryAdapter) GetInboxEntry(ctx context.Context, tenantID, id string) (contracts.InboxEntry, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.InboxEntry{}, err
	}
	for _, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ID == id {
			return item.entry, nil
		}
	}
	return contracts.InboxEntry{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) ReplayDeadLetter(ctx context.Context, tenantID, id string) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for key, item := range m.data.inbox {
		if item.entry.TenantID == tenantID && item.entry.ID == id && item.entry.DeadLetteredAt != nil {
			item.processed = false
			item.attempts = 0
			item.entry.Attempts = 0
			item.entry.DeadLetteredAt = nil
			item.entry.ProcessedAt = nil
			item.entry.LastError = ""
			m.data.inbox[key] = item
			return nil
		}
	}
	return contracts.ErrNotFound
}

func (m *MemoryAdapter) PendingConfirmOperations(ctx context.Context, limit int) ([]contracts.Operation, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.Operation
	for _, op := range m.data.operations {
		if op.State == contracts.OperationPendingConfirm && (limit <= 0 || len(out) < limit) {
			out = append(out, op)
		}
	}
	return out, nil
}
