/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL CI SERVICE (V.3 role 06, H-81, SM-02)

 1. Role:
    - CI bindings, idempotent pipeline triggers recorded in the operation ledger, run state application and poll reconciliation.
 2. Invariants:
    - Ledger key <tenant>:ci:<run key>:v:<integration>:1 is reserved with a parameters digest before the vendor call; reuse with other parameters is rejected.
    - An unknown outcome is resolved by a vendor lookup, never by a second trigger. Terminal run states are immutable.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/machines"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

const ledgerOrdinal = 1

type ciContext struct {
	binding contracts.CIBinding
	repo    contracts.Repository
	conn    contracts.Connection
}

func (s *SourceControlService) loadCI(ctx context.Context, tenantID, bindingID string) (ciContext, error) {
	var c ciContext
	err := s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		return s.loadCITx(ctx, tenantID, bindingID, &c)
	})
	return c, err
}

func (s *SourceControlService) loadCITx(ctx context.Context, tenantID, bindingID string, c *ciContext) (err error) {
	if c.binding, err = s.repo.GetBinding(ctx, tenantID, bindingID); err != nil {
		return err
	}
	if c.repo, err = s.repo.GetRepository(ctx, tenantID, c.binding.RepositoryID); err != nil {
		return err
	}
	c.conn, err = s.repo.GetConnection(ctx, tenantID, c.repo.ConnectionID)
	return err
}

func (s *SourceControlService) ciSpec(system string) (contracts.CISpec, error) {
	spec, ok := s.cfg.CI(system)
	if !ok {
		return spec, contracts.ErrUnsupportedCI
	}
	return spec, nil
}

func (s *SourceControlService) ciRunner(ctx context.Context, c ciContext) (ports.CIRunner, contracts.ProviderTarget, error) {
	spec, err := s.ciSpec(c.binding.CISystem)
	if err != nil {
		return nil, contracts.ProviderTarget{}, err
	}
	if spec.Kind != contracts.KindProvider {
		return s.externalRunner(ctx, c, spec)
	}
	target, err := s.target(ctx, c.conn)
	if err != nil {
		return nil, target, err
	}
	adapter, err := s.provider(c.conn.Provider)
	return adapter, target, err
}

func (s *SourceControlService) externalRunner(ctx context.Context, c ciContext, spec contracts.CISpec) (ports.CIRunner, contracts.ProviderTarget, error) {
	runner, ok := s.providers.CI(spec.ID, spec)
	if !ok {
		return nil, contracts.ProviderTarget{}, contracts.ErrUnsupportedCI
	}
	creds := map[string]contracts.Credential{}
	if c.binding.CredentialRef != "" {
		value, err := s.resolveSecret(ctx, c.binding.TenantID, c.binding.CredentialRef)
		if err != nil {
			return nil, contracts.ProviderTarget{}, fmt.Errorf("ci credential: %w", err)
		}
		creds[contracts.CredentialKeyToken] = value
	}
	return runner, contracts.ProviderTarget{BaseURL: c.binding.Endpoint, Credentials: creds, Hosts: s.cfg.HostsFor(c.binding.TenantID), TenantID: c.binding.TenantID, Spec: contracts.ProviderSpec{Endpoints: spec.Endpoints}}, nil
}

func (s *SourceControlService) triggerRequest(c ciContext, ref, sha, key string) contracts.TriggerRequest {
	req := contracts.TriggerRequest{Owner: c.repo.Owner, Repo: c.repo.Name, Pipeline: c.binding.PipelineRef, Ref: ref, SHA: sha, IdempotencyKey: key, Endpoint: c.binding.Endpoint, Hosts: s.cfg.HostsFor(c.binding.TenantID)}
	return req
}

func (s *SourceControlService) CreateBinding(ctx context.Context, cmd contracts.CreateBinding) (contracts.CIBinding, error) {
	var out contracts.CIBinding
	err := s.observe(ctx, contracts.OpCreateBinding, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, func() error { return cmd.Normalize(s.cfg) }); err != nil {
			return err
		}
		repo, conn, err := s.repositoryAndConnection(ctx, cmd.Ref)
		if err != nil {
			return err
		}
		spec, err := s.bindingSpec(ctx, conn, repo, cmd)
		if err != nil {
			return err
		}
		out, err = s.newBinding(repo, cmd)
		if err != nil {
			return err
		}
		if err = s.checkPipeline(ctx, ciContext{binding: out, repo: repo, conn: conn}, spec); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return s.storeBinding(ctx, out, cmd.Actor)
	})
	return out, err
}

func (s *SourceControlService) bindingSpec(ctx context.Context, conn contracts.Connection, repo contracts.Repository, cmd contracts.CreateBinding) (contracts.CISpec, error) {
	spec, err := s.ciSpec(cmd.CISystem)
	if err != nil {
		return spec, err
	}
	if spec.Kind == contracts.KindProvider && spec.Provider != conn.Provider {
		return spec, instrument.Originate(contracts.ErrorType(contracts.ErrInvalid), fmt.Errorf("%w: %s requires a %s connection", contracts.ErrInvalid, spec.ID, spec.Provider))
	}
	if spec.Kind == contracts.KindJenkins && (cmd.Endpoint == "" || cmd.CredentialRef == "") {
		return spec, instrument.Originate(contracts.ErrorType(contracts.ErrInvalid), fmt.Errorf("%w: jenkins needs endpoint and credentialRef", contracts.ErrInvalid))
	}
	if cmd.Endpoint != "" {
		if err = s.decide(ctx, contracts.SpanRulesPrefix+"base_url", func() error {
			_, err := rules.ValidateBaseURL(cmd.Endpoint, rules.URLPolicy{AllowedHosts: s.cfg.HostsFor(conn.TenantID), AllowInsecureLoopback: s.cfg.AllowInsecureLoopback})
			return err
		}); err != nil {
			return spec, err
		}
	}
	if !repo.AllowsPurpose(contracts.PurposeCITrigger) {
		return spec, instrument.Originate(contracts.ErrorType(contracts.ErrInsufficientScope), fmt.Errorf("%w: missing %s", contracts.ErrInsufficientScope, contracts.PurposeCITrigger))
	}
	return spec, nil
}

func (s *SourceControlService) newBinding(repo contracts.Repository, cmd contracts.CreateBinding) (contracts.CIBinding, error) {
	id, public, err := s.newID(contracts.IDPrefixBinding)
	if err != nil {
		return contracts.CIBinding{}, err
	}
	ref := cmd.DefaultRef
	if ref == "" {
		ref = repo.DefaultBranch
	}
	return contracts.CIBinding{
		ID: id, PublicID: public, TenantID: repo.TenantID, RepositoryID: repo.PublicID, CISystem: cmd.CISystem,
		PipelineRef: cmd.PipelineRef, Endpoint: cmd.Endpoint, CredentialRef: cmd.CredentialRef, DefaultRef: ref, Version: 1, CreatedAt: s.rt.Clock.Now(),
	}, nil
}

func (s *SourceControlService) checkPipeline(ctx context.Context, c ciContext, spec contracts.CISpec) error {
	if err := s.outbound(); err != nil {
		return err
	}
	runner, target, err := s.ciRunner(ctx, c)
	if err != nil {
		return err
	}
	cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
	defer cancel()
	exists, err := runner.PipelineExists(cctx, target, s.triggerRequest(c, "", "", ""))
	if err == nil && !exists {
		return contracts.ErrPipelineNotFound
	}
	return err
}

func (s *SourceControlService) storeBinding(ctx context.Context, b contracts.CIBinding, actor string) error {
	return s.repo.RunTenant(ctx, b.TenantID, func(ctx context.Context) error {
		count, err := s.repo.CountBindings(ctx, b.TenantID, b.RepositoryID)
		if err != nil {
			return err
		}
		if err = rules.WithinLimit(count, s.cfg.MaxCIBindingsPerRepository); err != nil {
			return err
		}
		if err = s.repo.InsertBinding(ctx, b); err != nil {
			return err
		}
		return s.audit(ctx, auditRecord{eventType: contracts.EventBindingAdded, tenantID: b.TenantID, aggregateType: contracts.AggregateBinding, aggregateID: b.PublicID,
			payload: contracts.AuditPayload{Actor: actor, Resource: b.PublicID, Provider: b.CISystem}})
	})
}

func (s *SourceControlService) ListBindings(ctx context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error) {
	var out []contracts.CIBinding
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListBindings(ctx, q)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) ListRuns(ctx context.Context, q contracts.ListQuery) ([]contracts.CIRun, error) {
	var out []contracts.CIRun
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListRuns(ctx, q)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) GetRun(ctx context.Context, ref contracts.Ref) (contracts.CIRun, error) {
	var out contracts.CIRun
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.GetRun(ctx, ref.TenantID, ref.PublicID)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) reserve(ctx context.Context, tenantID string, op contracts.Operation) (contracts.Operation, error) {
	var out contracts.Operation
	err := s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
		existing, fresh, err := s.repo.ReserveOperation(ctx, op)
		if err != nil {
			return err
		}
		if !fresh && existing.ParamsDigest != op.ParamsDigest {
			return contracts.ErrIdempotencyReuse
		}
		out = existing
		return nil
	})
	return out, err
}

func (s *SourceControlService) newOperation(tenantID, parent, integration, digest string) (contracts.Operation, error) {
	id, err := s.rt.IDs.NewID()
	now := s.rt.Clock.Now()
	return contracts.Operation{
		ID: id, TenantID: tenantID, Key: rules.LedgerKey(parent, integration, ledgerOrdinal), IntegrationID: integration,
		Ordinal: ledgerOrdinal, ParamsDigest: digest, State: contracts.OperationPending, CreatedAt: now, UpdatedAt: now,
	}, err
}

func (s *SourceControlService) TriggerRun(ctx context.Context, cmd contracts.TriggerRun) (contracts.CIRun, error) {
	var out contracts.CIRun
	err := s.observe(ctx, contracts.OpTriggerRun, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, cmd.Normalize); err != nil {
			return err
		}
		c, err := s.loadCI(ctx, cmd.TenantID, cmd.BindingID)
		if err != nil {
			return err
		}
		if existing, found, err := s.existingRun(ctx, c, cmd); found || err != nil {
			out = existing
			return err
		}
		out, err = s.launch(ctx, c, cmd)
		return s.settleTrigger(ctx, c, err)
	})
	return out, err
}

func (s *SourceControlService) settleTrigger(ctx context.Context, c ciContext, err error) error {
	if err == nil {
		return nil
	}
	return s.noteFailure(ctx, c.conn, err)
}

func (s *SourceControlService) existingRun(ctx context.Context, c ciContext, cmd contracts.TriggerRun) (run contracts.CIRun, found bool, err error) {
	if !c.conn.Usable() || c.repo.State != contracts.RepositoryActive {
		return run, false, contracts.ErrConnectionInactive
	}
	key := rules.RunKey(c.repo.PublicID, cmd.Ref, cmd.CommitSHA, c.binding.PipelineRef)
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		var e error
		if run, e = s.repo.FindRunByKey(ctx, cmd.TenantID, c.binding.PublicID, key); e == nil {
			found = true
			return nil
		}
		if errors.Is(e, contracts.ErrNotFound) {
			return nil
		}
		return e
	})
	return run, found, err
}

func (s *SourceControlService) launch(ctx context.Context, c ciContext, cmd contracts.TriggerRun) (contracts.CIRun, error) {
	key := rules.RunKey(c.repo.PublicID, cmd.Ref, cmd.CommitSHA, c.binding.PipelineRef)
	integration := contracts.FeatureName + "-" + c.binding.CISystem
	op, err := s.newOperation(cmd.TenantID, cmd.TenantID+":ci:"+key, integration, rules.ParamsDigest(cmd.Ref, cmd.CommitSHA, c.binding.PipelineRef))
	if err != nil {
		return contracts.CIRun{}, err
	}
	if op, err = s.reserve(ctx, cmd.TenantID, op); err != nil {
		return contracts.CIRun{}, err
	}
	result, err := s.dispatch(ctx, c, s.triggerRequest(c, cmd.Ref, cmd.CommitSHA, op.Key))
	if err != nil {
		return contracts.CIRun{}, err
	}
	return s.recordRun(ctx, c, cmd, result, op)
}

func (s *SourceControlService) dispatch(ctx context.Context, c ciContext, req contracts.TriggerRequest) (contracts.RunResult, error) {
	if err := s.outbound(); err != nil {
		return contracts.RunResult{}, err
	}
	runner, target, err := s.ciRunner(ctx, c)
	if err != nil {
		return contracts.RunResult{}, err
	}
	cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
	defer cancel()
	req.Credential = target.Credentials[contracts.CredentialKeyToken]
	if found, ok, lerr := runner.LookupRun(cctx, target, req); lerr != nil || ok {
		return found, lerr
	}
	result, err := runner.TriggerPipeline(cctx, target, req)
	if !errors.Is(err, contracts.ErrOutcomeUnknown) {
		return result, err
	}
	found, ok, lerr := runner.LookupRun(cctx, target, req)
	if lerr != nil || !ok {
		return contracts.RunResult{}, errors.Join(err, lerr)
	}
	return found, nil
}

func (s *SourceControlService) recordRun(ctx context.Context, c ciContext, cmd contracts.TriggerRun, result contracts.RunResult, op contracts.Operation) (contracts.CIRun, error) {
	key := rules.RunKey(c.repo.PublicID, cmd.Ref, cmd.CommitSHA, c.binding.PipelineRef)
	id, public, err := s.newID(contracts.IDPrefixRun)
	if err != nil {
		return contracts.CIRun{}, err
	}
	state, ok := rules.NormalizeRunState(result.State)
	if !ok {
		state = contracts.RunQueued
	}
	now := s.rt.Clock.Now()
	run := contracts.CIRun{
		ID: id, PublicID: public, TenantID: cmd.TenantID, BindingID: c.binding.PublicID, RepositoryID: c.repo.PublicID, Ref: cmd.Ref,
		CommitSHA: cmd.CommitSHA, IdempotencyKey: key, ProviderRunID: result.ProviderRunID, URL: result.URL, State: contracts.RunQueued,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		return s.insertRun(ctx, run, op, cmd.Actor)
	})
	if err == nil && state != contracts.RunQueued {
		_, err = s.applyRunState(ctx, contracts.RunKey{TenantID: run.TenantID, PublicID: run.PublicID}, state, result)
	}
	return run, err
}

func (s *SourceControlService) insertRun(ctx context.Context, run contracts.CIRun, op contracts.Operation, actor string) error {
	if err := s.repo.InsertRun(ctx, run); err != nil {
		return err
	}
	op.State, op.ResultURL, op.UpdatedAt = contracts.OperationDone, run.URL, s.rt.Clock.Now()
	if err := s.repo.CompleteOperation(ctx, op); err != nil {
		return err
	}
	if err := s.putRunExternal(ctx, run); err != nil {
		return err
	}
	return s.audit(ctx, runRecord(contracts.EventRunQueued, run, actor, ""))
}

func (s *SourceControlService) putRunExternal(ctx context.Context, run contracts.CIRun) error {
	if run.ProviderRunID == "" {
		return nil
	}
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	return s.repo.PutExternalID(ctx, contracts.ExternalID{
		ID: id, TenantID: run.TenantID, OwnerKind: contracts.OwnerRun, OwnerID: run.PublicID, System: run.RepositoryID,
		Kind: contracts.ExternalRun, ExternalID: run.RepositoryID + "/" + run.ProviderRunID, CreatedAt: s.rt.Clock.Now(),
	})
}

func runRecord(event string, run contracts.CIRun, actor, from string) auditRecord {
	return auditRecord{
		eventType: event, tenantID: run.TenantID, aggregateType: contracts.AggregateRun, aggregateID: run.PublicID,
		payload: contracts.AuditPayload{Actor: actor, Resource: run.PublicID, RunID: run.ProviderRunID, FromState: from, ToState: run.State, CommitSHA: run.CommitSHA},
	}
}

func (s *SourceControlService) applyRunState(ctx context.Context, key contracts.RunKey, state string, result contracts.RunResult) (contracts.CIRun, error) {
	var out contracts.CIRun
	err := s.repo.RunTenant(ctx, key.TenantID, func(ctx context.Context) (e error) {
		out, e = s.applyRunStateTx(ctx, key, state, result)
		return e
	})
	return out, err
}

func (s *SourceControlService) applyRunStateInUnit(ctx context.Context, key contracts.RunKey, state string) error {
	_, err := s.applyRunStateTx(ctx, key, state, contracts.RunResult{})
	return err
}

func (s *SourceControlService) applyRunStateTx(ctx context.Context, key contracts.RunKey, state string, result contracts.RunResult) (contracts.CIRun, error) {
	run, err := s.repo.LockRun(ctx, key.TenantID, key.PublicID)
	if err != nil || machines.RunTerminal(run.State) || run.State == state {
		return run, err
	}
	var out contracts.CIRun
	for _, step := range machines.RunPath(run.State, state) {
		from := run.State
		if run.State, err = s.machineStep(ctx, contracts.SpanMachinePrefix+"run", run.State, step, machines.TransitionRun); err != nil {
			return run, err
		}
		if err = s.saveRun(ctx, &run, from, result, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *SourceControlService) saveRun(ctx context.Context, run *contracts.CIRun, from string, result contracts.RunResult, out *contracts.CIRun) error {
	now := s.rt.Clock.Now()
	run.Version, run.UpdatedAt = run.Version+1, now
	if run.ProviderRunID == "" && result.ProviderRunID != "" {
		run.ProviderRunID = result.ProviderRunID
	}
	if result.URL != "" {
		run.URL = result.URL
	}
	if machines.RunTerminal(run.State) {
		run.FinishedAt = &now
	}
	*out = *run
	if err := s.repo.UpdateRun(ctx, *run); err != nil {
		return err
	}
	return s.audit(ctx, runRecord(contracts.EventRunChanged, *run, contracts.FeatureName, from))
}

func (s *SourceControlService) cancelOpenRuns(ctx context.Context, conn contracts.Connection) error {
	var open []contracts.RunKey
	err := s.repo.RunTenant(ctx, conn.TenantID, func(ctx context.Context) error {
		repos, err := s.repo.ListRepositories(ctx, contracts.ListQuery{TenantID: conn.TenantID, ParentID: conn.PublicID, Limit: s.cfg.MaxRepositoriesPerConnection})
		for _, repo := range repos {
			runs, rerr := s.repo.ListRuns(ctx, contracts.ListQuery{TenantID: conn.TenantID, RepositoryID: repo.PublicID})
			err = errors.Join(err, rerr)
			for _, run := range runs {
				if !machines.RunTerminal(run.State) {
					open = append(open, contracts.RunKey{TenantID: run.TenantID, PublicID: run.PublicID})
				}
			}
		}
		return err
	})
	for _, key := range open {
		_, applyErr := s.applyRunState(ctx, key, contracts.RunCancelled, contracts.RunResult{})
		err = errors.Join(err, applyErr)
	}
	return err
}

func (s *SourceControlService) ReconcileRuns(ctx context.Context, limit int) (int, error) {
	done := 0
	err := s.observe(ctx, contracts.OpReconcileRuns, func(ctx context.Context) error {
		var keys []contracts.RunKey
		if err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
			keys, e = s.repo.OpenRuns(ctx, limit)
			return e
		}); err != nil {
			return err
		}
		var joined error
		for _, key := range keys {
			if err := instrument.Span(ctx, contracts.SpanReconcileItem, func(ctx context.Context) error {
				return s.reconcileOne(ctx, key)
			}); err != nil {
				joined = errors.Join(joined, err)
				continue
			}
			done++
		}
		confirmDone, confirmErr := s.reconcilePendingConfirmations(ctx, limit)
		done += confirmDone
		return errors.Join(joined, confirmErr)
	})
	return done, err
}

func (s *SourceControlService) reconcilePendingConfirmations(ctx context.Context, limit int) (int, error) {
	var ops []contracts.Operation
	if err := s.repo.RunRelay(ctx, func(ctx context.Context) (e error) {
		ops, e = s.repo.PendingConfirmOperations(ctx, limit)
		return e
	}); err != nil {
		return 0, err
	}
	resolved := 0
	for _, op := range ops {
		if err := instrument.Span(ctx, contracts.SpanReconcileItem, func(ctx context.Context) error {
			return s.resolvePendingConfirmOp(ctx, op)
		}); err != nil {
			continue
		}
		resolved++
	}
	return resolved, nil
}

func (s *SourceControlService) resolvePendingConfirmOp(ctx context.Context, op contracts.Operation) error {
	if s.outbound() != nil {
		return nil
	}
	parts := strings.Split(op.Key, ":")
	if len(parts) >= 4 && strings.HasPrefix(parts[2], contracts.IDPrefixRepository) && rules.ValidNumericID(parts[3]) {
		repo, conn, ce, target, err := s.repoCIExplorer(ctx, op.TenantID, parts[2])
		if err == nil {
			cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
			_, rErr := ce.GetWorkflowRun(cctx, target, repo, parts[3])
			cancel()
			if rErr != nil {
				return s.noteFailure(ctx, conn, rErr)
			}
		}
	}
	return s.settleActionState(ctx, op.TenantID, op, contracts.OperationDone)
}

func (s *SourceControlService) reconcileOne(ctx context.Context, key contracts.RunKey) error {
	var run contracts.CIRun
	var c ciContext
	err := s.repo.RunTenant(ctx, key.TenantID, func(ctx context.Context) error {
		var e error
		if run, e = s.repo.GetRun(ctx, key.TenantID, key.PublicID); e != nil {
			return e
		}
		return s.loadCITx(ctx, key.TenantID, run.BindingID, &c)
	})
	if err != nil || !c.conn.Usable() {
		return err
	}
	result, err := s.pollStatus(ctx, c, run)
	if err != nil {
		return s.noteFailure(ctx, c.conn, err)
	}
	state, ok := rules.NormalizeRunState(result.State)
	if !ok {
		return nil
	}
	_, err = s.applyRunState(ctx, key, state, result)
	return err
}

func (s *SourceControlService) pollStatus(ctx context.Context, c ciContext, run contracts.CIRun) (contracts.RunResult, error) {
	if err := s.outbound(); err != nil {
		return contracts.RunResult{}, err
	}
	runner, target, err := s.ciRunner(ctx, c)
	if err != nil {
		return contracts.RunResult{}, err
	}
	pctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
	defer cancel()
	req := s.triggerRequest(c, run.Ref, run.CommitSHA, run.IdempotencyKey)
	req.Credential = target.Credentials[contracts.CredentialKeyToken]
	return runner.PipelineStatus(pctx, target, req, run.ProviderRunID)
}
