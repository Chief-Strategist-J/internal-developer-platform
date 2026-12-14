/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES LOCAL GIT ADAPTER (V.3 role 11)

 1. Role:
    - Implements LocalGitStore on PostgresAdapter for local_workspaces, execution_jobs, and execution_logs.
 2. Invariants:
    - All statements run inside a UnitOfWork transaction; job claims update QUEUED -> RUNNING under FOR UPDATE SKIP LOCKED. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
)

func scanWorkspace(rows *sql.Rows) (contracts.LocalWorkspace, error) {
	var w contracts.LocalWorkspace
	err := rows.Scan(&w.ID, &w.PublicID, &w.TenantID, &w.RepositoryID, &w.OwnerSubjectID, &w.RelPath, &w.CurrentBranch, &w.HeadSHA, &w.State, &w.StateReason, &w.LastUsedAt, &w.Version, &w.CreatedAt, &w.UpdatedAt)
	return w, err
}

func scanJob(rows *sql.Rows) (contracts.ExecutionJob, error) {
	var j contracts.ExecutionJob
	var paramsRaw, resultRaw string
	if err := rows.Scan(&j.ID, &j.PublicID, &j.TenantID, &j.WorkspaceID, &j.RepositoryID, &j.ActorSubjectID, &j.Operation, &j.Status, &j.IdempotencyKey, &j.ParamsDigest, &paramsRaw, &resultRaw, &j.ErrorCode, &j.ErrorMessage, &j.Traceparent, &j.Version, &j.CreatedAt, &j.UpdatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
		return j, err
	}
	return j, errors.Join(json.Unmarshal([]byte(paramsRaw), &j.Params), json.Unmarshal([]byte(resultRaw), &j.Result))
}

func scanLog(rows *sql.Rows) (contracts.ExecutionLog, error) {
	var l contracts.ExecutionLog
	err := rows.Scan(&l.ID, &l.PublicID, &l.TenantID, &l.JobID, &l.Seq, &l.Stream, &l.Chunk, &l.CreatedAt)
	return l, err
}

func (a *PostgresAdapter) UpsertWorkspace(ctx context.Context, w contracts.LocalWorkspace) (contracts.LocalWorkspace, error) {
	rows, err := pgQueryRows(ctx, "db.insert local_workspaces", queries.FlowUpsertWorkspace, scanWorkspace,
		w.ID, w.PublicID, w.TenantID, w.RepositoryID, w.OwnerSubjectID, w.RelPath, w.CurrentBranch, w.HeadSHA, w.State, w.StateReason, w.LastUsedAt, w.Version, w.CreatedAt, w.UpdatedAt)
	if err != nil {
		return contracts.LocalWorkspace{}, err
	}
	if len(rows) > 0 {
		return rows[0], nil
	}
	return a.GetWorkspaceByOwner(ctx, w.TenantID, w.OwnerSubjectID, w.RepositoryID)
}

func (a *PostgresAdapter) GetWorkspaceByOwner(ctx context.Context, tenantID, owner, repoID string) (contracts.LocalWorkspace, error) {
	return pgFirst(pgQueryRows(ctx, "db.select local_workspaces", queries.FlowGetWorkspaceByOwner, scanWorkspace, tenantID, owner, repoID))
}

func (a *PostgresAdapter) GetWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error) {
	return pgFirst(pgQueryRows(ctx, "db.select local_workspaces", queries.FlowGetWorkspace, scanWorkspace, tenantID, publicID))
}

func (a *PostgresAdapter) LockWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error) {
	return pgFirst(pgQueryRows(ctx, "db.lock local_workspaces", queries.FlowLockWorkspace, scanWorkspace, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateWorkspace(ctx context.Context, w contracts.LocalWorkspace) error {
	n, err := pgExec(ctx, "db.update local_workspaces", queries.FlowUpdateWorkspace, w.TenantID, w.PublicID, w.CurrentBranch, w.HeadSHA, w.State, w.StateReason, w.LastUsedAt, w.Version, w.UpdatedAt)
	if err == nil && n == 0 {
		return contracts.ErrVersionConflict
	}
	return err
}

func (a *PostgresAdapter) InsertJob(ctx context.Context, j contracts.ExecutionJob) error {
	pRaw, pErr := json.Marshal(j.Params)
	rRaw, rErr := json.Marshal(j.Result)
	if err := errors.Join(pErr, rErr); err != nil {
		return err
	}
	n, err := pgExec(ctx, "db.insert execution_jobs", queries.FlowInsertJob,
		j.ID, j.PublicID, j.TenantID, j.WorkspaceID, j.RepositoryID, j.ActorSubjectID, j.Operation, j.Status, j.IdempotencyKey, j.ParamsDigest, string(pRaw), string(rRaw), j.ErrorCode, j.ErrorMessage, j.Traceparent, j.Version, j.CreatedAt, j.UpdatedAt, j.StartedAt, j.FinishedAt)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) GetJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error) {
	return pgFirst(pgQueryRows(ctx, "db.select execution_jobs", queries.FlowGetJob, scanJob, tenantID, publicID))
}

func (a *PostgresAdapter) LockJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error) {
	return pgFirst(pgQueryRows(ctx, "db.lock execution_jobs", queries.FlowLockJob, scanJob, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateJob(ctx context.Context, j contracts.ExecutionJob) error {
	rRaw, rErr := json.Marshal(j.Result)
	if rErr != nil {
		return rErr
	}
	n, err := pgExec(ctx, "db.update execution_jobs", queries.FlowUpdateJob,
		j.TenantID, j.PublicID, j.Status, string(rRaw), j.ErrorCode, j.ErrorMessage, j.Version, j.UpdatedAt, j.StartedAt, j.FinishedAt)
	if err == nil && n == 0 {
		return contracts.ErrVersionConflict
	}
	return err
}

func (a *PostgresAdapter) ListJobs(ctx context.Context, q contracts.ListQuery) ([]contracts.ExecutionJob, error) {
	return pgQueryRows(ctx, "db.select execution_jobs", queries.FlowListJobs, scanJob, q.TenantID, q.AfterID, q.RepositoryID, q.StateFilter, pgLimit(q.Limit))
}

func (a *PostgresAdapter) FindJobByKey(ctx context.Context, tenantID, repoID, key string) (contracts.ExecutionJob, error) {
	return pgFirst(pgQueryRows(ctx, "db.select execution_jobs", queries.FlowFindJobByKey, scanJob, tenantID, repoID, key))
}

func (a *PostgresAdapter) ClaimQueuedJobs(ctx context.Context, limit int) ([]contracts.ExecutionJob, error) {
	jobs, err := pgQueryRows(ctx, "db.claim execution_jobs", queries.FlowClaimQueuedJobs, scanJob, pgLimit(limit))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range jobs {
		jobs[i].Status = contracts.JobRunning
		jobs[i].Version++
		jobs[i].StartedAt = &now
		jobs[i].UpdatedAt = now
		if uErr := a.UpdateJob(ctx, jobs[i]); uErr != nil {
			return nil, uErr
		}
	}
	return jobs, nil
}

func (a *PostgresAdapter) FailStaleRunningJobs(ctx context.Context, staleBefore time.Time, limit int) ([]contracts.ExecutionJob, error) {
	return pgQueryRows(ctx, "db.fail stale execution_jobs", queries.FlowFailStaleRunningJobs, scanJob, staleBefore, pgLimit(limit))
}

func (a *PostgresAdapter) AppendLog(ctx context.Context, l contracts.ExecutionLog) error {
	n, err := pgExec(ctx, "db.insert execution_logs", queries.FlowAppendLog, l.ID, l.PublicID, l.TenantID, l.JobID, l.Seq, l.Stream, l.Chunk, l.CreatedAt)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) ListJobLogs(ctx context.Context, tenantID, jobID string) ([]contracts.ExecutionLog, error) {
	return pgQueryRows(ctx, "db.select execution_logs", queries.FlowListJobLogs, scanLog, tenantID, jobID)
}
