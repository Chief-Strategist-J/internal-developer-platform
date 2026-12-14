/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL MEMORY LOCAL GIT ADAPTER (V.3 role 11)

 1. Role:
    - In-memory LocalGitStore preserving Postgres uniqueness, parent foreign-key checks, tenant isolation, and rollback semantics.
 2. Invariants:
    - All operations require an active unit of work; reads outside the owning tenant return ErrNotFound. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"slices"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func wsTenant(w contracts.LocalWorkspace) string { return w.TenantID }
func jobTenant(j contracts.ExecutionJob) string  { return j.TenantID }
func jobPublic(j contracts.ExecutionJob) string  { return j.PublicID }

func (m *MemoryAdapter) UpsertWorkspace(ctx context.Context, w contracts.LocalWorkspace) (contracts.LocalWorkspace, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.LocalWorkspace{}, err
	}
	for _, existing := range m.data.workspaces {
		if existing.TenantID == w.TenantID && existing.OwnerSubjectID == w.OwnerSubjectID && existing.RepositoryID == w.RepositoryID {
			return existing, nil
		}
	}
	m.data.workspaces[w.PublicID] = w
	return w, nil
}

func (m *MemoryAdapter) GetWorkspaceByOwner(ctx context.Context, tenantID, owner, repoID string) (contracts.LocalWorkspace, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.LocalWorkspace{}, err
	}
	for _, w := range m.data.workspaces {
		if w.TenantID == tenantID && w.OwnerSubjectID == owner && w.RepositoryID == repoID {
			return w, nil
		}
	}
	return contracts.LocalWorkspace{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) GetWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error) {
	return memGet(ctx, m.data.workspaces, publicID, wsTenant, tenantID)
}

func (m *MemoryAdapter) LockWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error) {
	return m.GetWorkspace(ctx, tenantID, publicID)
}

func (m *MemoryAdapter) UpdateWorkspace(ctx context.Context, w contracts.LocalWorkspace) error {
	cur, err := m.GetWorkspace(ctx, w.TenantID, w.PublicID)
	if err != nil {
		return err
	}
	if w.Version != cur.Version+1 {
		return contracts.ErrVersionConflict
	}
	m.data.workspaces[w.PublicID] = w
	return nil
}

func (m *MemoryAdapter) InsertJob(ctx context.Context, j contracts.ExecutionJob) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, existing := range m.data.jobs {
		if existing.TenantID == j.TenantID && existing.RepositoryID == j.RepositoryID && existing.IdempotencyKey == j.IdempotencyKey {
			return contracts.ErrDuplicate
		}
	}
	m.data.jobs[j.PublicID] = j
	return nil
}

func (m *MemoryAdapter) GetJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error) {
	return memGet(ctx, m.data.jobs, publicID, jobTenant, tenantID)
}

func (m *MemoryAdapter) LockJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error) {
	return m.GetJob(ctx, tenantID, publicID)
}

func (m *MemoryAdapter) UpdateJob(ctx context.Context, j contracts.ExecutionJob) error {
	cur, err := m.GetJob(ctx, j.TenantID, j.PublicID)
	if err != nil {
		return err
	}
	if j.Version != cur.Version+1 {
		return contracts.ErrVersionConflict
	}
	m.data.jobs[j.PublicID] = j
	return nil
}

func (m *MemoryAdapter) ListJobs(ctx context.Context, q contracts.ListQuery) ([]contracts.ExecutionJob, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	keep := func(j contracts.ExecutionJob) bool {
		return j.TenantID == q.TenantID && (q.RepositoryID == "" || j.RepositoryID == q.RepositoryID) && (q.StateFilter == "" || j.Status == q.StateFilter)
	}
	return memList(m.data.jobs, keep, jobPublic, q.AfterID, q.Limit), nil
}

func (m *MemoryAdapter) FindJobByKey(ctx context.Context, tenantID, repoID, key string) (contracts.ExecutionJob, error) {
	if err := requireUnit(ctx); err != nil {
		return contracts.ExecutionJob{}, err
	}
	for _, j := range m.data.jobs {
		if j.TenantID == tenantID && j.RepositoryID == repoID && j.IdempotencyKey == key {
			return j, nil
		}
	}
	return contracts.ExecutionJob{}, contracts.ErrNotFound
}

func (m *MemoryAdapter) ClaimQueuedJobs(ctx context.Context, limit int) ([]contracts.ExecutionJob, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.ExecutionJob
	now := time.Now().UTC()
	for id, j := range m.data.jobs {
		if j.Status == contracts.JobQueued && (limit <= 0 || len(out) < limit) {
			j.Status = contracts.JobRunning
			j.Version++
			j.StartedAt = &now
			j.UpdatedAt = now
			m.data.jobs[id] = j
			out = append(out, j)
		}
	}
	return out, nil
}

func (m *MemoryAdapter) FailStaleRunningJobs(ctx context.Context, staleBefore time.Time, limit int) ([]contracts.ExecutionJob, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.ExecutionJob
	now := time.Now().UTC()
	for id, j := range m.data.jobs {
		refTime := j.UpdatedAt
		if j.StartedAt != nil {
			refTime = *j.StartedAt
		}
		if j.Status == contracts.JobRunning && refTime.Before(staleBefore) && (limit <= 0 || len(out) < limit) {
			j.Status = contracts.JobFailed
			j.ErrorCode = contracts.ErrorCode(contracts.ErrProviderUnavailable)
			j.ErrorMessage = "local git job exceeded execution timeout"
			j.Version++
			j.UpdatedAt, j.FinishedAt = now, &now
			m.data.jobs[id] = j
			out = append(out, j)
		}
	}
	return out, nil
}

func (m *MemoryAdapter) AppendLog(ctx context.Context, l contracts.ExecutionLog) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	job, ok := m.data.jobs[l.JobID]
	if !ok || job.TenantID != l.TenantID {
		return contracts.ErrNotFound
	}
	for _, existing := range m.data.logs {
		if existing.TenantID == l.TenantID && existing.JobID == l.JobID && existing.Seq == l.Seq {
			return contracts.ErrDuplicate
		}
	}
	m.data.logs = append(m.data.logs, l)
	return nil
}

func (m *MemoryAdapter) ListJobLogs(ctx context.Context, tenantID, jobID string) ([]contracts.ExecutionLog, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	var out []contracts.ExecutionLog
	for _, l := range m.data.logs {
		if l.TenantID == tenantID && l.JobID == jobID {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b contracts.ExecutionLog) int { return a.Seq - b.Seq })
	return out, nil
}
