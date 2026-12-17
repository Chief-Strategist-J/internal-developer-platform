package tests

import (
	"context"
	"database/sql"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
)

const scopedInboxScanLimit = 100000

// sciScopedRepo restricts the global queue-fetching methods to one tenant so tests on the shared database never process other tenants' rows.
type sciScopedRepo struct {
	*adapters.PostgresAdapter
	tenant string
}

func newSciScopedRepo(pool *sql.DB, tenant string) *sciScopedRepo {
	return &sciScopedRepo{PostgresAdapter: adapters.NewPostgresAdapter(pool), tenant: tenant}
}

func (r *sciScopedRepo) PendingInbox(ctx context.Context, maxAttempts, limit int) ([]contracts.InboxEntry, error) {
	all, err := r.PostgresAdapter.PendingInbox(ctx, maxAttempts, scopedInboxScanLimit)
	if err != nil {
		return nil, err
	}
	var own []contracts.InboxEntry
	for _, e := range all {
		if e.TenantID == r.tenant && len(own) < limit {
			own = append(own, e)
		}
	}
	return own, nil
}

func (r *sciScopedRepo) ClaimQueuedJobs(ctx context.Context, limit int) ([]contracts.ExecutionJob, error) {
	jobs, err := r.PostgresAdapter.ListJobs(ctx, contracts.ListQuery{TenantID: r.tenant, StateFilter: contracts.JobQueued, Limit: limit})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range jobs {
		jobs[i].Status = contracts.JobRunning
		jobs[i].Version++
		jobs[i].StartedAt = &now
		jobs[i].UpdatedAt = now
		if uErr := r.PostgresAdapter.UpdateJob(ctx, jobs[i]); uErr != nil {
			return nil, uErr
		}
	}
	return jobs, nil
}

func (r *sciScopedRepo) FailStaleRunningJobs(ctx context.Context, staleBefore time.Time, limit int) ([]contracts.ExecutionJob, error) {
	running, err := r.PostgresAdapter.ListJobs(ctx, contracts.ListQuery{TenantID: r.tenant, StateFilter: contracts.JobRunning, Limit: scopedInboxScanLimit})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var failed []contracts.ExecutionJob
	for _, j := range running {
		started := j.UpdatedAt
		if j.StartedAt != nil {
			started = *j.StartedAt
		}
		if !started.Before(staleBefore) || len(failed) >= limit {
			continue
		}
		j.Status = contracts.JobFailed
		j.ErrorCode = "SCI_PROVIDER_UNAVAILABLE"
		j.ErrorMessage = "local git job exceeded execution timeout"
		j.Version++
		j.UpdatedAt = now
		j.FinishedAt = &now
		if uErr := r.PostgresAdapter.UpdateJob(ctx, j); uErr != nil {
			return nil, uErr
		}
		failed = append(failed, j)
	}
	return failed, nil
}
