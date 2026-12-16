/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL MEMORY REPOSITORY ADAPTER (V.3 role 11, DM-102)

 1. Role:
    - In-memory Repository for tests and local development with the same uniqueness, tenant isolation and rollback semantics as Postgres.
 2. Invariants:
    - A unit of work snapshots state and restores it when the function fails, so a state change and its audit event stay atomic.
    - Reads outside the owning tenant behave as not found.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type memUnitKey struct{}

type outboxRow struct {
	event     contracts.OutboxEvent
	published bool
	at        time.Time
}

type InboxItem struct {
	entry     contracts.InboxEntry
	processed bool
	attempts  int
}

type memData struct {
	connections  map[string]contracts.Connection
	repositories map[string]contracts.Repository
	bindings     map[string]contracts.CIBinding
	runs         map[string]contracts.CIRun
	operations   map[string]contracts.Operation
	externals    map[string]contracts.ExternalID
	inbox        map[string]InboxItem
	workspaces   map[string]contracts.LocalWorkspace
	jobs         map[string]contracts.ExecutionJob
	logs         []contracts.ExecutionLog
	outbox       []outboxRow
}

func newMemData() memData {
	return memData{
		connections: map[string]contracts.Connection{}, repositories: map[string]contracts.Repository{},
		bindings: map[string]contracts.CIBinding{}, runs: map[string]contracts.CIRun{},
		operations: map[string]contracts.Operation{}, externals: map[string]contracts.ExternalID{}, inbox: map[string]InboxItem{},
		workspaces: map[string]contracts.LocalWorkspace{}, jobs: map[string]contracts.ExecutionJob{},
	}
}

func (d memData) clone() memData {
	return memData{
		connections: maps.Clone(d.connections), repositories: maps.Clone(d.repositories), bindings: maps.Clone(d.bindings),
		runs: maps.Clone(d.runs), operations: maps.Clone(d.operations), externals: maps.Clone(d.externals), inbox: maps.Clone(d.inbox),
		workspaces: maps.Clone(d.workspaces), jobs: maps.Clone(d.jobs), logs: slices.Clone(d.logs), outbox: slices.Clone(d.outbox),
	}
}

type MemoryAdapter struct {
	mu   sync.Mutex
	data memData
}

func NewMemoryAdapter() *MemoryAdapter { return &MemoryAdapter{data: newMemData()} }

func (m *MemoryAdapter) unit(ctx context.Context, fn func(context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := m.data.clone()
	if err := fn(context.WithValue(ctx, memUnitKey{}, true)); err != nil {
		m.data = before
		return err
	}
	return nil
}

func (m *MemoryAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return m.unit(ctx, fn)
}

func (m *MemoryAdapter) RunRelay(ctx context.Context, fn func(context.Context) error) error {
	return m.unit(ctx, fn)
}

func requireUnit(ctx context.Context) error {
	if ctx.Value(memUnitKey{}) == nil {
		return errors.New("source control repository requires a unit of work")
	}
	return nil
}

func memGet[T any](ctx context.Context, rows map[string]T, key string, owner func(T) string, tenant string) (T, error) {
	var zero T
	if err := requireUnit(ctx); err != nil {
		return zero, err
	}
	row, ok := rows[key]
	if !ok || owner(row) != tenant {
		return zero, contracts.ErrNotFound
	}
	return row, nil
}

func memList[T any](rows map[string]T, keep func(T) bool, id func(T) string, after string, limit int) []T {
	var out []T
	for _, row := range rows {
		if keep(row) && id(row) > after {
			out = append(out, row)
		}
	}
	slices.SortFunc(out, func(a, b T) int {
		if id(a) < id(b) {
			return -1
		}
		return 1
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
