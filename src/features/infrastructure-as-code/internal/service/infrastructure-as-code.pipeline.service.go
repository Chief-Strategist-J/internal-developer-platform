/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PIPELINE SUB-SERVICE (V.3 role 06, Invariant B, workflow Invariant E)

1. Purpose:
   - Executes steps 2 GENERATE, 3 PLAN, 4 POLICY, 5 COST GATE, 6 APPROVE (expiry/stale), 7 APPLY and 8 VERIFY one durable step at a time.
     Progress lives only in the persisted run status, so a restart resumes from the stored state (durable resume).
2. Invariants:
   - One run per stack: the stack lock is taken before GENERATE and released only on a terminal state (IAC-13: never force-unlocked here).
   - Apply runs only from APPROVED with every approval bound to the current plan hash and the plan younger than plan.max_age (IAC-07).
   - Dependency failures return a typed error and leave the run in place so it stays queued and is retried on the next tick; apply is never retried after a mid-apply failure.
   - Post-apply state sanity: invalid, regressed, re-lineaged or shrunken state restores/pages and freezes the stack (IAC-02, EC-C06).
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/workflows"
	"internal-developer-platform/src/infra/observability/instrument"
)

const maxDriveSteps = 16

func (s *InfrastructureAsCodeService) Drive(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	var out contracts.Run
	err := instrument.LinkedRootSpan(ctx, contracts.SpanRunDrive, run.TraceContext, func(ctx context.Context) (err error) {
		out, err = s.drive(ctx, run)
		return err
	}, attribute.String(contracts.AttrRunID, run.PublicID))
	return out, err
}

func (s *InfrastructureAsCodeService) drive(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	for i := 0; i < maxDriveSteps; i++ {
		next, err := s.Advance(ctx, run)
		if err != nil || next.Status == run.Status && next.Version == run.Version {
			return next, err
		}
		run = next
	}
	return run, nil
}

func (s *InfrastructureAsCodeService) Advance(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"advance", func(ctx context.Context) (contracts.Run, error) {
		return s.advance(ctx, run)
	})
}

func (s *InfrastructureAsCodeService) advance(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	step := workflows.StepFor(run.Status)
	return instrument.SpanResultWithDepth(ctx, contracts.SpanWorkflowPrefix+step, instrument.D2, func(ctx context.Context) (contracts.Run, error) {
		return s.runStep(ctx, step, run)
	})
}

func (s *InfrastructureAsCodeService) runStep(ctx context.Context, step string, run contracts.Run) (contracts.Run, error) {
	switch step {
	case workflows.StepStart:
		return s.start(ctx, run)
	case workflows.StepGenerate:
		return s.generate(ctx, run)
	case workflows.StepPlan:
		return s.plan(ctx, run)
	case workflows.StepApply:
		return s.apply(ctx, run)
	case workflows.StepVerify:
		return s.verify(ctx, run)
	}
	return s.wait(ctx, run)
}

func (s *InfrastructureAsCodeService) finish(ctx context.Context, run contracts.Run, to, class, reason string) (contracts.Run, error) {
	run.FailureClass = class
	next, err := s.move(ctx, run, to, reason)
	if err != nil {
		return run, err
	}
	return next, translate(s.deps.Repo.Unlock(ctx, next.TenantID, next.StackKey, next.PublicID))
}

func (s *InfrastructureAsCodeService) start(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	stack, err := s.deps.Repo.GetStack(ctx, run.TenantID, run.StackKey)
	if err != nil {
		return run, translate(err)
	}
	if ruled(ctx, "stack_free", func() error { return rules.CheckStackFree(stack) }) != nil {
		return run, nil
	}
	active, err := s.deps.Repo.PlatformCountActive(ctx, run.Cloud)
	if err != nil || (s.deps.Policy.PerCloudLimit > 0 && active >= s.deps.Policy.PerCloudLimit) {
		return run, translate(err)
	}
	locked, err := s.deps.Repo.TryLock(ctx, run.TenantID, run.StackKey, run.PublicID, s.deps.Now())
	if err != nil || !locked {
		return run, translate(err)
	}
	return s.move(ctx, run, contracts.StatusGenerating, "stack lock acquired")
}

func (s *InfrastructureAsCodeService) generate(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	mod, err := rules.FindModule(s.deps.Policy, run.Module, run.ModuleVersion)
	if err != nil {
		return s.finish(ctx, run, contracts.StatusBlocked, contracts.FailConfig, "module no longer active")
	}
	var cfg string
	err = ruled(ctx, "generate", func() (err error) {
		if cfg, err = rules.RenderStackConfig(s.deps.Policy, run, mod); err != nil {
			return err
		}
		return rules.ScanConfig(s.deps.Policy, run, cfg)
	})
	if err != nil {
		return s.finish(ctx, run, contracts.StatusBlocked, contracts.FailScan, "static scan rejected the generated config")
	}
	ref, err := s.deps.SCM.CommitConfig(ctx, run, cfg, workflows.CommitKey(run))
	if err != nil {
		return run, err
	}
	run.SourceRef = ref
	return s.move(ctx, run, contracts.StatusPlanning, "config committed and scanned")
}

func (s *InfrastructureAsCodeService) plan(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	mod, err := rules.FindModule(s.deps.Policy, run.Module, run.ModuleVersion)
	if err != nil {
		return s.finish(ctx, run, contracts.StatusBlocked, contracts.FailConfig, "module no longer active")
	}
	var cfg string
	err = ruled(ctx, "generate", func() (err error) {
		cfg, err = rules.RenderStackConfig(s.deps.Policy, run, mod)
		return err
	})
	if err != nil {
		return s.finish(ctx, run, contracts.StatusBlocked, contracts.FailScan, "static scan rejected the generated config")
	}
	res, err := s.deps.Engine.Plan(ctx, contracts.PlanRequest{Run: run, Identity: rules.ResolveIdentity(s.deps.Policy, run), Config: cfg, Key: workflows.PlanKey(run, run.Attempt)})
	if err != nil {
		return run, err
	}
	if res.ErrClass != "" {
		return s.finish(ctx, run, contracts.StatusFailed, res.ErrClass, "plan failed: "+res.ErrClass)
	}
	return s.judge(ctx, run, mod, res)
}

func (s *InfrastructureAsCodeService) judge(ctx context.Context, run contracts.Run, mod contracts.Module, res contracts.PlanResult) (contracts.Run, error) {
	sum := rules.Summarize(res.Summary.Doc)
	sum.Hash = res.Summary.Hash
	var pol contracts.PolicyResult
	if err := ruled(ctx, "policy", func() error {
		pol = rules.EvaluatePlan(s.deps.Policy, run, mod, res.Summary.Doc)
		return nil
	}); err != nil {
		return run, err
	}
	run.Plan, run.PlanHash, run.Policy, run.Attempt = sum, sum.Hash, pol, run.Attempt+1
	if !pol.Pass {
		return s.finish(ctx, run, contracts.StatusBlocked, "", "plan policy blocked the change")
	}
	cost, err := s.costFor(ctx, run, mod, res.Summary.Doc)
	if err != nil {
		return run, err
	}
	run.Cost, run.ChangeClass = cost, rules.ClassifyChange(pol, cost)
	run.RequiredApprovals, run.Approvals, run.PlannedAt = rules.RequiredRoles(s.deps.Policy, pol, cost), []contracts.Approval{}, s.deps.Now()
	return s.move(ctx, run, contracts.StatusAwaitingApproval, "plan, policy and cost gate complete")
}

func (s *InfrastructureAsCodeService) wait(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	if run.Status != contracts.StatusAwaitingApproval {
		return run, nil
	}
	now := s.deps.Now()
	switch {
	case rules.ApprovalExpired(s.deps.Policy, run, now):
		return s.finish(ctx, run, contracts.StatusFailed, contracts.FailExpired, "approval window elapsed")
	case !rules.PlanFresh(s.deps.Policy, run, now):
		return s.replan(ctx, run, "plan older than plan.max_age")
	}
	return run, nil
}

func (s *InfrastructureAsCodeService) replan(ctx context.Context, run contracts.Run, reason string) (contracts.Run, error) {
	run.Approvals, run.PlanHash, run.Plan, run.PlannedAt = []contracts.Approval{}, "", contracts.PlanSummary{}, time.Time{}
	return s.move(ctx, run, contracts.StatusRequested, reason)
}

func approvalsBound(run contracts.Run) bool {
	if !rules.ApprovalsSatisfied(run) {
		return false
	}
	for _, a := range run.Approvals {
		if a.PlanHash != run.PlanHash {
			return false
		}
	}
	return true
}

func (s *InfrastructureAsCodeService) apply(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	if run.Status == contracts.StatusApproved {
		if !approvalsBound(run) || !rules.PlanFresh(s.deps.Policy, run, s.deps.Now()) {
			return s.replan(ctx, run, "approval not bound to a fresh plan; re-plan")
		}
		next, err := s.move(ctx, run, contracts.StatusApplying, "applying the saved plan")
		if err != nil {
			return run, err
		}
		run = next
	}
	res, err := s.deps.Engine.Apply(ctx, run, rules.ResolveIdentity(s.deps.Policy, run), workflows.ApplyKey(run))
	if err != nil {
		return run, err
	}
	if !res.Applied {
		return s.applyFailed(ctx, run, res)
	}
	return s.checkState(ctx, run)
}

func (s *InfrastructureAsCodeService) applyFailed(ctx context.Context, run contracts.Run, res contracts.ApplyResult) (contracts.Run, error) {
	class := res.ErrClass
	if class == "" {
		class = contracts.FailProvider
	}
	if res.Partial {
		return s.finish(ctx, run, contracts.StatusPartial, class, "apply failed part-way; a fresh plan is required, destroys are never retried")
	}
	return s.finish(ctx, run, contracts.StatusFailed, class, "apply failed")
}

func (s *InfrastructureAsCodeService) checkState(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	next, err := s.deps.State.Inspect(ctx, run.StackKey)
	if err != nil {
		return run, err
	}
	st, err := s.stackForRun(ctx, run)
	if err != nil {
		return run, err
	}
	var verdict contracts.StateVerdict
	if err = ruled(ctx, "state", func() error {
		verdict = rules.CheckState(s.deps.Policy, contracts.StateMeta{Hash: st.StateHash, Lineage: st.Lineage, Serial: st.Serial, ResourceCount: st.ResourceCount}, next, run.Plan.Destroy+run.Plan.Replace)
		return nil
	}); err != nil {
		return run, err
	}
	if verdict.Page {
		return s.stateFailure(ctx, run, st, verdict)
	}
	st.StateHash, st.Lineage, st.Serial, st.ResourceCount = next.Hash, next.Lineage, next.Serial, next.ResourceCount
	if err = s.deps.Repo.SaveStack(ctx, st); err != nil {
		return run, translate(err)
	}
	if err = s.deps.Repo.RecordState(ctx, run.TenantID, run.PublicID, run.StackKey, next); err != nil {
		return run, translate(err)
	}
	return s.move(ctx, run, contracts.StatusVerifying, "apply succeeded and state sanity passed")
}

func (s *InfrastructureAsCodeService) stackForRun(ctx context.Context, run contracts.Run) (contracts.Stack, error) {
	st := contracts.Stack{TenantID: run.TenantID, Key: run.StackKey, Cloud: run.Cloud, Status: contracts.StackActive}
	stack, err := s.deps.Repo.GetStack(ctx, run.TenantID, run.StackKey)
	if err != nil {
		return st, translate(err)
	}
	if stack != nil {
		st = *stack
	}
	return st, nil
}

func (s *InfrastructureAsCodeService) stateFailure(ctx context.Context, run contracts.Run, st contracts.Stack, v contracts.StateVerdict) (contracts.Run, error) {
	if v.Restore {
		if err := s.deps.State.Restore(ctx, run.StackKey, st.StateHash, workflows.StateRestoreKey(run)); err != nil {
			return run, err
		}
	}
	st.Status = contracts.StackFrozen
	if err := s.deps.Repo.SaveStack(ctx, st); err != nil {
		return run, translate(err)
	}
	ev := s.newEvent(run.TenantID, run.PublicID, contracts.EventPagePlatform, map[string]any{"reason": v.Reason, "stackKey": run.StackKey})
	if err := s.deps.Repo.AppendOutbox(ctx, ev); err != nil {
		return run, translate(err)
	}
	return s.finish(ctx, run, contracts.StatusFailed, contracts.FailState, "state integrity check failed: "+v.Reason)
}

func (s *InfrastructureAsCodeService) verify(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	ok, err := s.deps.Engine.Verify(ctx, run, rules.ResolveIdentity(s.deps.Policy, run), workflows.VerifyKey(run))
	if err != nil {
		return run, err
	}
	if !ok {
		ev := s.newEvent(run.TenantID, run.PublicID, contracts.EventPageSecurity, map[string]any{"reason": "post-apply verification failed", "stackKey": run.StackKey})
		if aErr := s.deps.Repo.AppendOutbox(ctx, ev); aErr != nil {
			return run, translate(aErr)
		}
		return s.finish(ctx, run, contracts.StatusFailed, contracts.FailVerify, "post-apply verification failed")
	}
	if err = s.recordInventory(ctx, run); err != nil {
		return run, err
	}
	return s.finish(ctx, run, contracts.StatusSucceeded, "", "applied and verified")
}

func (s *InfrastructureAsCodeService) recordInventory(ctx context.Context, run contracts.Run) error {
	now := s.deps.Now()
	res := contracts.Resource{PublicID: prefixResource + run.PublicID[len(prefixRun):], TenantID: run.TenantID, StackKey: run.StackKey, Cloud: run.Cloud, Env: run.Env, Module: run.Module, Version: run.ModuleVersion, Inputs: run.Inputs, Status: contracts.ResourceActive, LastRunID: run.PublicID, CreatedAt: now, UpdatedAt: now}
	if run.ResourceID != "" {
		prev, err := s.deps.Repo.GetResource(ctx, run.TenantID, run.ResourceID)
		if err != nil {
			return translate(err)
		}
		res.PublicID, res.CreatedAt, res.Monthly, res.ExpiresAt = prev.PublicID, prev.CreatedAt, prev.Monthly, prev.ExpiresAt
	} else {
		res.ExpiresAt = rules.ExpiryFor(s.deps.Policy, run.Env, now)
	}
	return s.saveInventory(ctx, run, res)
}

func (s *InfrastructureAsCodeService) saveInventory(ctx context.Context, run contracts.Run, res contracts.Resource) error {
	mod, err := rules.FindModule(s.deps.Policy, run.Module, run.ModuleVersion)
	if err != nil {
		return err
	}
	res.DataBearing = mod.DataBearing
	res.Monthly += run.Cost.MonthlyDelta - run.Cost.EgressMonthly
	if run.Operation == contracts.OpDestroy {
		res.Status, res.Monthly = contracts.ResourceDestroyed, 0
	}
	return translate(s.deps.Repo.UpsertResource(ctx, res))
}

func (s *InfrastructureAsCodeService) Terminal(run contracts.Run) bool {
	return machines.IsTerminal(run.Status)
}
