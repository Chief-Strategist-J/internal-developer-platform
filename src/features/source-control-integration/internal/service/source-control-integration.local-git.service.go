/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT EXECUTION SERVICE (5.G, H-80, G-11)

 1. Role:
    - Enqueues idempotent local Git jobs (clone, fetch, checkout, pull, commit, push, compare), serves workspace status and scrubbed execution logs, and executes queued jobs in workers.
 2. Invariants:
    - Path safety and protected-branch rules run before workspace/job persistence; go-git/v5 runs outside DB transactions with short-lived credentials resolved per job. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type tokenResolver interface {
	ResolveShortLivedToken(ctx context.Context, t contracts.ProviderTarget) (contracts.Credential, error)
}

type localJobContext struct {
	ws   contracts.LocalWorkspace
	repo contracts.Repository
	conn contracts.Connection
}

func (s *SourceControlService) EnqueueLocalGit(ctx context.Context, cmd contracts.LocalGitCommand) (contracts.LocalGitJobView, error) {
	var out contracts.LocalGitJobView
	err := s.observe(ctx, contracts.OpLocalGitEnqueue, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, cmd.Normalize); err != nil {
			return err
		}
		relPath, err := rules.WorkspaceRelPath(cmd.TenantID, cmd.Actor, cmd.RepositoryID)
		if err != nil {
			return err
		}
		digest := rules.LocalJobDigest(cmd)
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			var e error
			out, e = s.enqueueLocalGitTx(ctx, cmd, relPath, digest)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) enqueueLocalGitTx(ctx context.Context, cmd contracts.LocalGitCommand, relPath, digest string) (contracts.LocalGitJobView, error) {
	repo, err := s.repo.GetRepository(ctx, cmd.TenantID, cmd.RepositoryID)
	if err != nil {
		return contracts.LocalGitJobView{}, err
	}
	conn, err := s.lockUsable(ctx, cmd.TenantID, repo.ConnectionID)
	if err != nil {
		return contracts.LocalGitJobView{}, err
	}
	if err = s.validateLocalGitTarget(repo, conn, cmd); err != nil {
		return contracts.LocalGitJobView{}, err
	}
	op, replayed, err := s.reserveLocalGitOp(ctx, cmd, repo, digest)
	if err != nil {
		return contracts.LocalGitJobView{}, err
	}
	if replayed != nil {
		return *replayed, nil
	}
	ws, err := s.ensureWorkspace(ctx, cmd, relPath)
	if err != nil {
		return contracts.LocalGitJobView{}, err
	}
	return s.createQueuedJob(ctx, cmd, ws, op)
}

func (s *SourceControlService) validateLocalGitTarget(repo contracts.Repository, conn contracts.Connection, cmd contracts.LocalGitCommand) error {
	if !conn.Usable() || repo.State != contracts.RepositoryActive {
		return contracts.ErrConnectionInactive
	}
	if cmd.Operation == contracts.LocalOpCommit || cmd.Operation == contracts.LocalOpPush {
		if !repo.AllowsPurpose(contracts.PurposeWriteBranch) {
			return instrument.Originate(contracts.ErrorType(contracts.ErrInsufficientScope), fmt.Errorf("%w: missing %s", contracts.ErrInsufficientScope, contracts.PurposeWriteBranch))
		}
		if cmd.Branch != "" {
			return rules.CanWriteLocalBranch(repo, s.cfg.ProtectedBranches, cmd.Branch)
		}
	}
	return nil
}

func localGitOpParent(tenantID, repoID, idempKey string) string {
	return tenantID + ":localgit:" + repoID + ":" + idempKey
}

func (s *SourceControlService) reserveLocalGitOp(ctx context.Context, cmd contracts.LocalGitCommand, repo contracts.Repository, digest string) (contracts.Operation, *contracts.LocalGitJobView, error) {
	opKey := localGitOpParent(cmd.TenantID, repo.PublicID, cmd.IdempotencyKey)
	op, err := s.newOperation(cmd.TenantID, opKey, contracts.IntegrationLocalGit, digest)
	if err != nil {
		return op, nil, err
	}
	existing, fresh, err := s.repo.ReserveOperation(ctx, op)
	if err != nil {
		return op, nil, err
	}
	if fresh {
		return existing, nil, nil
	}
	if existing.ParamsDigest != op.ParamsDigest {
		return existing, nil, contracts.ErrIdempotencyReuse
	}
	job, jErr := s.repo.FindJobByKey(ctx, cmd.TenantID, repo.PublicID, cmd.IdempotencyKey)
	if jErr != nil {
		return existing, nil, jErr
	}
	view := viewLocalJob(job, existing.ID, true)
	return existing, &view, nil
}

func (s *SourceControlService) ensureWorkspace(ctx context.Context, cmd contracts.LocalGitCommand, relPath string) (contracts.LocalWorkspace, error) {
	id, pub, err := s.newID(contracts.IDPrefixWorkspace)
	if err != nil {
		return contracts.LocalWorkspace{}, err
	}
	now := s.rt.Clock.Now()
	return s.repo.UpsertWorkspace(ctx, contracts.LocalWorkspace{
		ID: id, PublicID: pub, TenantID: cmd.TenantID, RepositoryID: cmd.RepositoryID,
		OwnerSubjectID: cmd.Actor, RelPath: relPath, State: contracts.WorkspaceReady, Version: 1, CreatedAt: now, UpdatedAt: now,
	})
}

func (s *SourceControlService) createQueuedJob(ctx context.Context, cmd contracts.LocalGitCommand, ws contracts.LocalWorkspace, op contracts.Operation) (contracts.LocalGitJobView, error) {
	id, pub, err := s.newID(contracts.IDPrefixJob)
	if err != nil {
		return contracts.LocalGitJobView{}, err
	}
	now := s.rt.Clock.Now()
	carrier := map[string]string{}
	instrument.InjectMap(ctx, carrier)
	job := contracts.ExecutionJob{
		ID: id, PublicID: pub, TenantID: cmd.TenantID, WorkspaceID: ws.PublicID, RepositoryID: cmd.RepositoryID,
		ActorSubjectID: cmd.Actor, Operation: cmd.Operation, Status: contracts.JobQueued, IdempotencyKey: cmd.IdempotencyKey,
		ParamsDigest: op.ParamsDigest, Traceparent: carrier[contracts.TraceparentHeader], Params: contracts.LocalGitParams{
			Branch: cmd.Branch, BaseBranch: cmd.BaseBranch, HeadBranch: cmd.HeadBranch,
			CreateBranch: cmd.CreateBranch, Files: cmd.Files, Message: cmd.Message,
		},
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err = s.repo.InsertJob(ctx, job); err != nil {
		return contracts.LocalGitJobView{}, err
	}
	if err = s.audit(ctx, auditRecord{
		eventType: contracts.EventLocalGitJobQueued, tenantID: cmd.TenantID, aggregateType: contracts.AggregateJob, aggregateID: job.PublicID,
		payload: contracts.AuditPayload{Actor: cmd.Actor, Resource: cmd.RepositoryID, ToState: job.Status, CorrelateID: op.ID},
	}); err != nil {
		return contracts.LocalGitJobView{}, err
	}
	return viewLocalJob(job, op.ID, false), nil
}

func (s *SourceControlService) LocalGitStatus(ctx context.Context, q contracts.LocalGitStatusQuery) (contracts.LocalGitStatus, error) {
	var out contracts.LocalGitStatus
	err := s.observe(ctx, contracts.OpLocalGitStatus, func(ctx context.Context) error {
		if s.gitExec == nil {
			return contracts.ErrProviderUnavailable
		}
		var ws contracts.LocalWorkspace
		if err := s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			ws, e = s.repo.GetWorkspaceByOwner(ctx, q.TenantID, q.Actor, q.RepositoryID)
			if errors.Is(e, contracts.ErrNotFound) {
				if _, e = s.repo.GetRepository(ctx, q.TenantID, q.RepositoryID); e == nil {
					return contracts.ErrWorkspaceMissing
				}
			}
			return e
		}); err != nil {
			return err
		}
		var sErr error
		out, sErr = s.gitExec.Status(ctx, ws)
		return sErr
	})
	return out, err
}

func (s *SourceControlService) ListLocalGitJobs(ctx context.Context, q contracts.ListQuery) ([]contracts.LocalGitJobView, error) {
	var out []contracts.LocalGitJobView
	err := s.observe(ctx, contracts.OpLocalGitListJobs, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) error {
			rows, e := s.repo.ListJobs(ctx, q)
			if e != nil {
				return e
			}
			out = make([]contracts.LocalGitJobView, 0, len(rows))
			for _, j := range rows {
				out = append(out, viewLocalJob(j, "", false))
			}
			return nil
		})
	})
	return out, err
}

func (s *SourceControlService) GetLocalGitJob(ctx context.Context, q contracts.LocalGitJobQuery) (contracts.LocalGitJobDetail, error) {
	var out contracts.LocalGitJobDetail
	err := s.observe(ctx, contracts.OpLocalGitGetJob, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) error {
			job, e := s.repo.GetJob(ctx, q.TenantID, q.JobID)
			if e != nil {
				return e
			}
			logs, lErr := s.repo.ListJobLogs(ctx, q.TenantID, q.JobID)
			if lErr != nil {
				return lErr
			}
			out = contracts.LocalGitJobDetail{Job: viewLocalJob(job, "", false), Logs: append([]contracts.ExecutionLog{}, logs...)}
			return nil
		})
	})
	return out, err
}

func (s *SourceControlService) ProcessQueuedJobs(ctx context.Context, limit int) (int, error) {
	done := 0
	err := s.observe(ctx, contracts.OpLocalGitWorkerRun, func(ctx context.Context) error {
		if s.gitExec == nil {
			return nil
		}
		if rErr := s.recoverStaleJobs(ctx, limit); rErr != nil {
			return rErr
		}
		var jobs []contracts.ExecutionJob
		if err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
			jobs, e = s.repo.ClaimQueuedJobs(ctx, limit)
			return e
		}); err != nil {
			return err
		}
		var failed []error
		for _, job := range jobs {
			if jErr := s.executeClaimedJob(ctx, job); jErr != nil {
				failed = append(failed, jErr)
				continue
			}
			done++
		}
		return errors.Join(failed...)
	})
	return done, err
}

type jobFinishInput struct {
	job   contracts.ExecutionJob
	ws    contracts.LocalWorkspace
	res   contracts.LocalGitResult
	logs  []contracts.ExecutionLog
	cause error
}

func (s *SourceControlService) executeClaimedJob(ctx context.Context, job contracts.ExecutionJob) error {
	origin := map[string]string{contracts.TraceparentHeader: job.Traceparent}
	return instrument.LinkedRootSpan(ctx, contracts.SpanLocalGitJobRun, origin, func(ctx context.Context) error {
		jc, target, err := s.prepareJobExecution(ctx, job)
		if err != nil {
			return s.finishClaimedJob(ctx, jobFinishInput{job: job, ws: jc.ws, cause: err})
		}
		execCtx, cancel := s.bounded(ctx, s.cfg.LocalJobTimeoutSeconds)
		defer cancel()
		res, logs, execErr := s.gitExec.ExecuteJob(execCtx, target, jc.repo, jc.ws, job)
		return s.finishClaimedJob(ctx, jobFinishInput{job: job, ws: jc.ws, res: res, logs: logs, cause: execErr})
	}, attribute.String("app.operation.id", job.PublicID))
}

func (s *SourceControlService) prepareJobExecution(ctx context.Context, job contracts.ExecutionJob) (localJobContext, contracts.ProviderTarget, error) {
	var jc localJobContext
	err := s.repo.RunTenant(ctx, job.TenantID, func(ctx context.Context) (e error) {
		if jc.ws, e = s.repo.GetWorkspace(ctx, job.TenantID, job.WorkspaceID); e != nil {
			return e
		}
		if jc.repo, e = s.repo.GetRepository(ctx, job.TenantID, job.RepositoryID); e != nil {
			return e
		}
		jc.conn, e = s.repo.GetConnection(ctx, job.TenantID, jc.repo.ConnectionID)
		return e
	})
	if err != nil {
		return jc, contracts.ProviderTarget{}, err
	}
	target, err := s.target(ctx, jc.conn)
	if err != nil {
		return jc, target, err
	}
	return s.withResolvedLocalToken(ctx, jc, target)
}

func (s *SourceControlService) withResolvedLocalToken(ctx context.Context, jc localJobContext, target contracts.ProviderTarget) (localJobContext, contracts.ProviderTarget, error) {
	resolved, err := s.resolveLocalToken(ctx, jc.conn.Provider, target)
	if err != nil {
		return jc, contracts.ProviderTarget{}, err
	}
	return jc, resolved, nil
}

func (s *SourceControlService) resolveLocalToken(ctx context.Context, provider string, target contracts.ProviderTarget) (contracts.ProviderTarget, error) {
	if target.AuthScheme != contracts.AuthApp {
		return target, nil
	}
	gp, ok := s.providers.Provider(provider)
	if !ok {
		return target, contracts.ErrUnsupportedProvider
	}
	tr, has := gp.(tokenResolver)
	if !has {
		return target, contracts.ErrProviderUnavailable
	}
	cred, err := tr.ResolveShortLivedToken(ctx, target)
	if err != nil {
		return target, err
	}
	target.Credentials[contracts.CredentialKeyToken] = cred
	return target, nil
}

func (s *SourceControlService) recoverStaleJobs(ctx context.Context, limit int) error {
	staleBefore := s.rt.Clock.Now().Add(-contracts.Seconds(max(1, s.cfg.LocalJobTimeoutSeconds)))
	var stale []contracts.ExecutionJob
	if err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
		stale, e = s.repo.FailStaleRunningJobs(ctx, staleBefore, limit)
		return e
	}); err != nil {
		return err
	}
	for _, job := range stale {
		if err := s.recordStaleJobFailure(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

func (s *SourceControlService) recordStaleJobFailure(ctx context.Context, job contracts.ExecutionJob) error {
	observability.RecordLocalGitJob(ctx, job.Operation, job.Status, jobDuration(job, s.rt.Clock.Now()))
	logs := []contracts.ExecutionLog{{Stream: contracts.StreamStderr, Chunk: job.ErrorMessage}}
	return s.repo.RunTenant(ctx, job.TenantID, func(ctx context.Context) error {
		ws, err := s.repo.GetWorkspace(ctx, job.TenantID, job.WorkspaceID)
		if err != nil {
			return err
		}
		if err := s.syncWorkspaceAfterJob(ctx, job, ws); err != nil {
			return err
		}
		if err := s.appendJobLogs(ctx, job, logs); err != nil {
			return err
		}
		if err := s.completeLocalOp(ctx, job); err != nil {
			return err
		}
		return s.audit(ctx, auditRecord{
			eventType: contracts.EventLocalGitJobFailed, tenantID: job.TenantID, aggregateType: contracts.AggregateJob, aggregateID: job.PublicID,
			payload: contracts.AuditPayload{Actor: job.ActorSubjectID, Resource: job.RepositoryID, Outcome: contracts.OutcomeFailure, ToState: job.Status, Reason: job.ErrorCode},
		})
	})
}

func jobDuration(job contracts.ExecutionJob, now contracts.Instant) contracts.Span {
	if job.StartedAt == nil {
		return 0
	}
	return now.Sub(*job.StartedAt)
}

func (s *SourceControlService) finishClaimedJob(ctx context.Context, in jobFinishInput) error {
	now := s.rt.Clock.Now()
	job := in.job
	job.Version++
	job.UpdatedAt, job.FinishedAt = now, &now
	logs := in.logs
	eventType := contracts.EventLocalGitJobCompleted
	if in.cause != nil {
		job.Status, job.ErrorCode, job.ErrorMessage = contracts.JobFailed, contracts.ErrorCode(in.cause), rules.SanitizeErrorSummary(in.cause)
		eventType = contracts.EventLocalGitJobFailed
		logs = append(logs, contracts.ExecutionLog{Stream: contracts.StreamStderr, Chunk: job.ErrorMessage})
	} else {
		job.Status, job.Result = contracts.JobSucceeded, in.res
	}
	observability.RecordLocalGitJob(ctx, job.Operation, job.Status, jobDuration(in.job, now))
	return s.repo.RunTenant(ctx, job.TenantID, func(ctx context.Context) error {
		return s.persistJobCompletion(ctx, job, in.ws, logs, eventType)
	})
}

func (s *SourceControlService) persistJobCompletion(ctx context.Context, job contracts.ExecutionJob, ws contracts.LocalWorkspace, logs []contracts.ExecutionLog, eventType string) error {
	if err := s.repo.UpdateJob(ctx, job); err != nil {
		return err
	}
	if err := s.syncWorkspaceAfterJob(ctx, job, ws); err != nil {
		return err
	}
	if err := s.appendJobLogs(ctx, job, logs); err != nil {
		return err
	}
	if err := s.completeLocalOp(ctx, job); err != nil {
		return err
	}
	return s.audit(ctx, auditRecord{
		eventType: eventType, tenantID: job.TenantID, aggregateType: contracts.AggregateJob, aggregateID: job.PublicID,
		payload: contracts.AuditPayload{Actor: job.ActorSubjectID, Resource: job.RepositoryID, ToState: job.Status, CommitSHA: job.Result.CommitSHA, Reason: job.ErrorCode},
	})
}

func (s *SourceControlService) syncWorkspaceAfterJob(ctx context.Context, job contracts.ExecutionJob, ws contracts.LocalWorkspace) error {
	if ws.PublicID == "" {
		return nil
	}
	locked, err := s.repo.LockWorkspace(ctx, job.TenantID, ws.PublicID)
	if err != nil {
		return err
	}
	now := s.rt.Clock.Now()
	locked.Version, locked.UpdatedAt, locked.LastUsedAt = locked.Version+1, now, &now
	if job.Status == contracts.JobSucceeded {
		locked.State, locked.StateReason = contracts.WorkspaceReady, ""
		if job.Result.Branch != "" {
			locked.CurrentBranch = job.Result.Branch
		}
		if job.Result.CommitSHA != "" {
			locked.HeadSHA = job.Result.CommitSHA
		}
	} else {
		locked.State, locked.StateReason = contracts.WorkspaceFailed, job.ErrorMessage
	}
	return s.repo.UpdateWorkspace(ctx, locked)
}

func (s *SourceControlService) appendJobLogs(ctx context.Context, job contracts.ExecutionJob, logs []contracts.ExecutionLog) error {
	written, err := s.repo.ListJobLogs(ctx, job.TenantID, job.PublicID)
	if err != nil {
		return err
	}
	for i, l := range logs {
		id, pub, err := s.newID(contracts.IDPrefixLog)
		if err != nil {
			return err
		}
		l.ID, l.PublicID, l.TenantID, l.JobID, l.Seq, l.CreatedAt = id, pub, job.TenantID, job.PublicID, len(written)+i, s.rt.Clock.Now()
		if err = s.repo.AppendLog(ctx, l); err != nil {
			return err
		}
	}
	return nil
}

func (s *SourceControlService) completeLocalOp(ctx context.Context, job contracts.ExecutionJob) error {
	opKey := rules.LedgerKey(localGitOpParent(job.TenantID, job.RepositoryID, job.IdempotencyKey), contracts.IntegrationLocalGit, ledgerOrdinal)
	state := contracts.OperationDone
	if job.Status != contracts.JobSucceeded {
		state = contracts.OperationFailed
	}
	return s.repo.CompleteOperation(ctx, contracts.Operation{
		TenantID: job.TenantID, Key: opKey, State: state,
		Branch: job.Result.Branch, CommitSHA: job.Result.CommitSHA, UpdatedAt: s.rt.Clock.Now(),
	})
}

func viewLocalJob(j contracts.ExecutionJob, opID string, replayed bool) contracts.LocalGitJobView {
	return contracts.LocalGitJobView{
		JobID: j.PublicID, WorkspaceID: j.WorkspaceID, RepositoryID: j.RepositoryID,
		Operation: j.Operation, Status: j.Status, Params: j.Params, Result: j.Result,
		ErrorCode: j.ErrorCode, ErrorMessage: j.ErrorMessage, OperationID: opID, Replayed: replayed,
		Version: j.Version, CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
	}
}
