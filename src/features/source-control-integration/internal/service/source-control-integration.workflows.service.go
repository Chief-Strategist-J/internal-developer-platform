/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WORKFLOW EXPLORER & ACTIONS SERVICE (5.E, 5.F, H-80, AP-43)

 1. Role:
    - CI/CD Explorer reads (workflows, runs, jobs, logs, artifacts) and idempotent CI/CD actions (dispatch, rerun, rerun-failed, cancel).
 2. Invariants:
    - Every 5.F POST reserves operation_ledger inside RunTenant before GitHub calls; pre-effect errors mark failed, ErrOutcomeUnknown marks pending_confirmation (202), and success marks DONE with external_id_map correlation and transactional outbox audit.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

type ciExplorerRegistry interface {
	CIExplorer(kind string) (ports.CIExplorer, bool)
}

type ciActionRegistry interface {
	CIActionRunner(kind string) (ports.CIActionRunner, bool)
}

type actionSpec struct {
	tenantID   string
	actor      string
	repoID     string
	opKey      string
	actionName string
	auditEvent string
	doneStatus string
	workflowID string
	runID      string
	ref        string
	digest     string
}

func (s *SourceControlService) ciExplorerPort(kind string) (ports.CIExplorer, bool) {
	if reg, ok := s.providers.(ciExplorerRegistry); ok {
		if ce, found := reg.CIExplorer(kind); found {
			return ce, true
		}
	}
	p, ok := s.providers.Provider(kind)
	if !ok {
		return nil, false
	}
	ce, matches := p.(ports.CIExplorer)
	return ce, matches
}

func (s *SourceControlService) ciActionPort(kind string) (ports.CIActionRunner, bool) {
	if reg, ok := s.providers.(ciActionRegistry); ok {
		if ar, found := reg.CIActionRunner(kind); found {
			return ar, true
		}
	}
	p, ok := s.providers.Provider(kind)
	if !ok {
		return nil, false
	}
	ar, matches := p.(ports.CIActionRunner)
	return ar, matches
}

func (s *SourceControlService) repoCIExplorer(ctx context.Context, tenantID, repoID string) (contracts.Repository, contracts.Connection, ports.CIExplorer, contracts.ProviderTarget, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, contracts.Connection{}, nil, contracts.ProviderTarget{}, err
	}
	repo, conn, err := s.repositoryAndConnection(ctx, contracts.Ref{TenantID: tenantID, PublicID: repoID})
	if err != nil {
		return repo, conn, nil, contracts.ProviderTarget{}, err
	}
	ce, ok := s.ciExplorerPort(conn.Provider)
	if !ok {
		return repo, conn, nil, contracts.ProviderTarget{}, contracts.ErrUnsupportedProvider
	}
	target, err := s.target(ctx, conn)
	return repo, conn, ce, target, err
}

func (s *SourceControlService) ListWorkflows(ctx context.Context, q contracts.WorkflowListQuery) ([]contracts.Workflow, error) {
	var out []contracts.Workflow
	err := s.observe(ctx, contracts.OpListWorkflows, func(ctx context.Context) error {
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.ListWorkflows(cctx, target, repo, q.Page)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListWorkflowRuns(ctx context.Context, q contracts.WorkflowRunListQuery) ([]contracts.WorkflowRunDetail, error) {
	var out []contracts.WorkflowRunDetail
	err := s.observe(ctx, contracts.OpListWorkflowRuns, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.ListWorkflowRuns(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) GetWorkflowRun(ctx context.Context, q contracts.WorkflowRunQuery) (contracts.WorkflowRunDetail, error) {
	var out contracts.WorkflowRunDetail
	err := s.observe(ctx, contracts.OpGetWorkflowRun, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.GetWorkflowRun(cctx, target, repo, q.RunID)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListWorkflowRunJobs(ctx context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowJob, error) {
	var out []contracts.WorkflowJob
	err := s.observe(ctx, contracts.OpListRunJobs, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.ListWorkflowRunJobs(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) GetWorkflowRunLogs(ctx context.Context, q contracts.WorkflowLogQuery) (contracts.WorkflowLogsResult, error) {
	var out contracts.WorkflowLogsResult
	err := s.observe(ctx, contracts.OpGetRunLogs, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.GetWorkflowRunLogs(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListWorkflowRunArtifacts(ctx context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowArtifact, error) {
	var out []contracts.WorkflowArtifact
	err := s.observe(ctx, contracts.OpListRunArtifacts, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		out, err = ce.ListWorkflowRunArtifacts(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) DispatchWorkflow(ctx context.Context, cmd contracts.DispatchWorkflowCommand) (contracts.ActionOutcome, error) {
	var out contracts.ActionOutcome
	err := s.observe(ctx, contracts.OpDispatchWorkflow, func(ctx context.Context) (e error) {
		if err := s.decide(ctx, contracts.SpanSchema, cmd.Normalize); err != nil {
			return err
		}
		spec := actionSpec{
			tenantID: cmd.TenantID, actor: cmd.Actor, repoID: cmd.RepositoryID,
			opKey: cmd.IdempotencyKey, actionName: "dispatch", auditEvent: contracts.EventWorkflowDispatched,
			doneStatus: "dispatched", workflowID: cmd.WorkflowID, ref: cmd.Ref,
			digest: rules.ParamsDigest("dispatch", cmd.RepositoryID, cmd.WorkflowID, cmd.Ref, rules.CanonicalInputsDigest(cmd.Inputs)),
		}
		out, e = s.executeWorkflowAction(ctx, spec, func(cctx context.Context, repo contracts.Repository, conn contracts.Connection, target contracts.ProviderTarget) error {
			return s.runDispatchCall(cctx, conn.Provider, repo, target, cmd)
		})
		return e
	})
	return out, err
}

func (s *SourceControlService) runDispatchCall(ctx context.Context, provider string, repo contracts.Repository, target contracts.ProviderTarget, cmd contracts.DispatchWorkflowCommand) error {
	ce, ok := s.ciExplorerPort(provider)
	ar, arOK := s.ciActionPort(provider)
	if !ok || !arOK {
		return contracts.ErrUnsupportedProvider
	}
	wf, err := ce.GetWorkflowInfo(ctx, target, repo, cmd.WorkflowID)
	if err != nil {
		return err
	}
	if wf.Path == "" {
		return instrument.Originate(contracts.ErrorType(contracts.ErrWorkflowRule), fmt.Errorf("%w: workflow path missing", contracts.ErrWorkflowRule))
	}
	yamlBytes, err := ce.GetWorkflowFile(ctx, target, repo, cmd, wf.Path)
	if err != nil {
		return err
	}
	if err = s.decide(ctx, contracts.SpanRulesPrefix+"workflow_dispatch", func() error {
		return rules.ValidateWorkflowDispatch(wf.State, yamlBytes, cmd.Inputs)
	}); err != nil {
		return err
	}
	return ar.DispatchWorkflow(ctx, target, repo, cmd)
}

func (s *SourceControlService) RerunWorkflow(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
	cmd.Action = "rerun"
	return s.runActionCommand(ctx, contracts.OpRerunWorkflow, contracts.EventWorkflowRunRerun, "rerun_requested", cmd)
}

func (s *SourceControlService) RerunFailedJobs(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
	cmd.Action = "rerun-failed"
	return s.runActionCommand(ctx, contracts.OpRerunFailedJobs, contracts.EventWorkflowRunFailedRerun, "rerun_failed_requested", cmd)
}

func (s *SourceControlService) CancelWorkflowRun(ctx context.Context, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
	cmd.Action = "cancel"
	return s.runActionCommand(ctx, contracts.OpCancelWorkflowRun, contracts.EventWorkflowRunCancelled, "cancel_requested", cmd)
}

func (s *SourceControlService) runActionCommand(ctx context.Context, opName, auditEvent, doneStatus string, cmd contracts.WorkflowRunActionCommand) (contracts.ActionOutcome, error) {
	var out contracts.ActionOutcome
	err := s.observe(ctx, opName, func(ctx context.Context) (e error) {
		if err := s.decide(ctx, contracts.SpanSchema, cmd.Normalize); err != nil {
			return err
		}
		spec := actionSpec{
			tenantID: cmd.TenantID, actor: cmd.Actor, repoID: cmd.RepositoryID,
			opKey: cmd.IdempotencyKey, actionName: cmd.Action, auditEvent: auditEvent,
			doneStatus: doneStatus, runID: cmd.RunID,
			digest: rules.ParamsDigest(cmd.Action, cmd.RepositoryID, cmd.RunID),
		}
		out, e = s.executeWorkflowAction(ctx, spec, func(cctx context.Context, repo contracts.Repository, conn contracts.Connection, target contracts.ProviderTarget) error {
			return s.invokeRunAction(cctx, conn.Provider, target, repo, cmd)
		})
		return e
	})
	return out, err
}

func (s *SourceControlService) invokeRunAction(ctx context.Context, provider string, target contracts.ProviderTarget, repo contracts.Repository, cmd contracts.WorkflowRunActionCommand) error {
	ar, ok := s.ciActionPort(provider)
	if !ok {
		return contracts.ErrUnsupportedProvider
	}
	switch cmd.Action {
	case "rerun":
		return ar.RerunWorkflow(ctx, target, repo, cmd.RunID)
	case "rerun-failed":
		return ar.RerunFailedJobs(ctx, target, repo, cmd.RunID)
	case "cancel":
		return ar.CancelWorkflowRun(ctx, target, repo, cmd.RunID)
	default:
		return contracts.ErrInvalid
	}
}

type actionCall func(ctx context.Context, repo contracts.Repository, conn contracts.Connection, target contracts.ProviderTarget) error

type actionExec struct {
	repo contracts.Repository
	conn contracts.Connection
	op   contracts.Operation
	spec actionSpec
}

func (s *SourceControlService) executeWorkflowAction(ctx context.Context, spec actionSpec, call actionCall) (contracts.ActionOutcome, error) {
	repo, conn, err := s.loadActionRepo(ctx, spec.tenantID, spec.repoID)
	if err != nil {
		return contracts.ActionOutcome{}, err
	}
	integration := contracts.FeatureName + "-" + conn.Provider + "-" + spec.actionName
	op, replay, err := s.reserveActionOp(ctx, spec.tenantID, spec, integration)
	if err != nil || replay != nil {
		if replay != nil {
			return *replay, err
		}
		return contracts.ActionOutcome{}, err
	}
	return s.dispatchAction(ctx, actionExec{repo: repo, conn: conn, op: op, spec: spec}, call)
}

func (s *SourceControlService) loadActionRepo(ctx context.Context, tenantID, repoID string) (contracts.Repository, contracts.Connection, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, contracts.Connection{}, err
	}
	repo, conn, err := s.repositoryAndConnection(ctx, contracts.Ref{TenantID: tenantID, PublicID: repoID})
	if err != nil {
		return repo, conn, err
	}
	if !conn.Usable() || repo.State != contracts.RepositoryActive {
		return repo, conn, contracts.ErrConnectionInactive
	}
	if !repo.AllowsPurpose(contracts.PurposeCITrigger) {
		return repo, conn, instrument.Originate(contracts.ErrorType(contracts.ErrInsufficientScope), fmt.Errorf("%w: missing %s", contracts.ErrInsufficientScope, contracts.PurposeCITrigger))
	}
	return repo, conn, nil
}

func (s *SourceControlService) reserveActionOp(ctx context.Context, tenantID string, spec actionSpec, integration string) (contracts.Operation, *contracts.ActionOutcome, error) {
	op, err := s.newOperation(tenantID, tenantID+":"+spec.actionName+":"+spec.opKey, integration, spec.digest)
	if err != nil {
		return op, nil, err
	}
	var replay *contracts.ActionOutcome
	err = s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		existing, fresh, rErr := s.repo.ReserveOperation(ctx, op)
		if rErr != nil {
			return rErr
		}
		if fresh {
			op = existing
			return nil
		}
		if existing.ParamsDigest != op.ParamsDigest {
			return contracts.ErrIdempotencyReuse
		}
		op = existing
		return s.handleExistingActionOp(ctx, &op, spec, &replay)
	})
	return op, replay, err
}

func (s *SourceControlService) handleExistingActionOp(ctx context.Context, op *contracts.Operation, spec actionSpec, replay **contracts.ActionOutcome) error {
	switch op.State {
	case contracts.OperationDone:
		*replay = &contracts.ActionOutcome{Status: spec.doneStatus, OperationID: op.ID, WorkflowID: spec.workflowID, RunID: spec.runID, Ref: spec.ref, Replayed: true}
	case contracts.OperationPendingConfirm:
		*replay = &contracts.ActionOutcome{Status: contracts.OperationPendingConfirm, OperationID: op.ID, WorkflowID: spec.workflowID, RunID: spec.runID, Ref: spec.ref}
	case contracts.OperationFailed:
		op.State, op.UpdatedAt = contracts.OperationPending, s.rt.Clock.Now()
		return s.repo.CompleteOperation(ctx, *op)
	default:
		return contracts.ErrIllegalTransition
	}
	return nil
}

func (s *SourceControlService) dispatchAction(ctx context.Context, ex actionExec, call actionCall) (contracts.ActionOutcome, error) {
	target, err := s.target(ctx, ex.conn)
	if err != nil {
		return contracts.ActionOutcome{}, s.failAction(ctx, ex.conn, ex.op, err)
	}
	cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
	defer cancel()
	if err = call(cctx, ex.repo, ex.conn, target); err != nil {
		if errors.Is(err, contracts.ErrOutcomeUnknown) {
			if settleErr := s.settleActionState(ctx, ex.repo.TenantID, ex.op, contracts.OperationPendingConfirm); settleErr != nil {
				return contracts.ActionOutcome{}, settleErr
			}
			return contracts.ActionOutcome{Status: contracts.OperationPendingConfirm, OperationID: ex.op.ID, WorkflowID: ex.spec.workflowID, RunID: ex.spec.runID, Ref: ex.spec.ref}, nil
		}
		return contracts.ActionOutcome{}, s.failAction(ctx, ex.conn, ex.op, err)
	}
	if err = s.completeWorkflowAction(ctx, ex.repo, ex.op, ex.spec.actor, ex.spec); err != nil {
		return contracts.ActionOutcome{}, err
	}
	return contracts.ActionOutcome{Status: ex.spec.doneStatus, OperationID: ex.op.ID, WorkflowID: ex.spec.workflowID, RunID: ex.spec.runID, Ref: ex.spec.ref}, nil
}

func (s *SourceControlService) failAction(ctx context.Context, conn contracts.Connection, op contracts.Operation, cause error) error {
	settleErr := s.settleActionState(ctx, conn.TenantID, op, contracts.OperationFailed)
	return errors.Join(s.noteFailure(ctx, conn, cause), settleErr)
}

func (s *SourceControlService) settleActionState(ctx context.Context, tenantID string, op contracts.Operation, state string) error {
	op.State, op.UpdatedAt = state, s.rt.Clock.Now()
	return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		return s.repo.CompleteOperation(ctx, op)
	})
}

func (s *SourceControlService) completeWorkflowAction(ctx context.Context, repo contracts.Repository, op contracts.Operation, actor string, spec actionSpec) error {
	op.State, op.UpdatedAt = contracts.OperationDone, s.rt.Clock.Now()
	return s.repo.RunTenant(ctx, repo.TenantID, func(ctx context.Context) error {
		if err := s.repo.CompleteOperation(ctx, op); err != nil {
			return err
		}
		correlatedRunID, err := s.correlateRunAction(ctx, repo, spec)
		if err != nil {
			return err
		}
		return s.audit(ctx, auditRecord{
			eventType: spec.auditEvent, tenantID: repo.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: repo.PublicID,
			payload: contracts.AuditPayload{Actor: actor, Resource: repo.PublicID, Repository: repo.FullName(), RunID: correlatedRunID, CorrelateID: op.ID},
		})
	})
}

func (s *SourceControlService) correlateRunAction(ctx context.Context, repo contracts.Repository, spec actionSpec) (string, error) {
	if spec.runID == "" {
		return "", nil
	}
	ext, err := s.repo.FindExternalOwner(ctx, repo.TenantID, contracts.ExternalRun, repo.PublicID+"/"+spec.runID)
	if errors.Is(err, contracts.ErrNotFound) {
		return spec.runID, nil
	}
	if err != nil {
		return "", err
	}
	if spec.actionName == "cancel" {
		if cErr := s.applyRunStateInUnit(ctx, contracts.RunKey{TenantID: repo.TenantID, PublicID: ext.OwnerID}, contracts.RunCancelled); cErr != nil {
			return "", cErr
		}
	}
	return ext.OwnerID, nil
}
