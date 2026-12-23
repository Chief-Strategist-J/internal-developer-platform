/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE REQUEST SUB-SERVICE (V.3 role 06, Invariant B)

1. Purpose:
   - Step 1 VALIDATE with no cloud calls, the dry-run plan preview, durable run creation with an idempotency ledger,
     and the shared cost computation used by both the preview and the pipeline plan step.
2. Invariants:
   - A creating request is rejected when the stack is frozen, the module/cloud/region/env class/inputs are not allowed,
     or the tenant budget is exhausted (COST_GATE, EC-C08); destroy requests are never blocked by the budget.
   - The run row is written together with its outbox event; a replayed idempotency key returns the original run.
   - Zero inline comments below this header.
*/

package service

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/workflows"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type prepared struct {
	module     contracts.Module
	run        contracts.Run
	crossCloud bool
}

func (s *InfrastructureAsCodeService) validate(in contracts.CreateInput) (contracts.Module, string, bool, error) {
	p := s.deps.Policy
	mod, err := rules.FindModule(p, in.Module, in.Version)
	if err != nil {
		return mod, "", false, err
	}
	class, err := rules.ResolveEnvClass(p, in.Env)
	if err != nil {
		return mod, "", false, err
	}
	if err = rules.CloudAllowed(p, mod, in.Cloud); err != nil {
		return mod, "", false, err
	}
	if err = rules.ValidateInputs(mod, in.Inputs); err != nil {
		return mod, "", false, err
	}
	if err = rules.CheckUpgradeJustified(mod, in.Cloud, in.Inputs); err != nil {
		return mod, "", false, err
	}
	cross, err := rules.CheckCrossCloud(p, in.Cloud, in.Inputs)
	return mod, class, cross, err
}

func (s *InfrastructureAsCodeService) newRun(who contracts.Principal, mod contracts.Module, in contracts.CreateInput, class string) contracts.Run {
	now := s.deps.Now()
	id := s.deps.NewID(prefixRun)
	return contracts.Run{
		ID: id, PublicID: id, TenantID: who.TenantID, RequesterID: who.ID, Cloud: in.Cloud, Env: in.Env, EnvClass: class,
		Module: mod.Name, ModuleVersion: mod.Version, StackKind: mod.StackKind, Operation: contracts.OpCreate,
		StackKey: rules.StackKey(in.Cloud, who.TenantID, in.Env, mod.StackKind), Inputs: in.Inputs, Status: contracts.StatusRequested,
		RequiredApprovals: []string{}, Approvals: []contracts.Approval{}, Transitions: []contracts.Transition{}, CreatedAt: now, UpdatedAt: now, Version: 1,
	}
}

func (s *InfrastructureAsCodeService) prepare(ctx context.Context, who contracts.Principal, in contracts.CreateInput) (prepared, error) {
	if err := requirePrincipal(who); err != nil {
		return prepared{}, err
	}
	var mod contracts.Module
	var class string
	var cross bool
	err := ruled(ctx, "request", func() (err error) {
		mod, class, cross, err = s.validate(in)
		return err
	})
	if err != nil {
		return prepared{}, err
	}
	return prepared{module: mod, run: s.newRun(who, mod, in, class), crossCloud: cross}, nil
}

func (s *InfrastructureAsCodeService) limits(ctx context.Context, tenantID string) (float64, float64, error) {
	cur, err := s.deps.Repo.GetSettings(ctx, tenantID)
	if err != nil {
		return 0, 0, translate(err)
	}
	if cur == nil {
		return s.deps.Policy.DefaultBudget, s.deps.Policy.ChangeThreshold, nil
	}
	return cur.BudgetUSD, cur.ChangeThreshold, nil
}

func (s *InfrastructureAsCodeService) costFor(ctx context.Context, run contracts.Run, mod contracts.Module, doc contracts.PlanDoc) (contracts.CostResult, error) {
	budget, threshold, err := s.limits(ctx, run.TenantID)
	if err != nil {
		return contracts.CostResult{}, err
	}
	current, err := s.deps.Repo.TenantSpend(ctx, run.TenantID)
	if err != nil {
		return contracts.CostResult{}, translate(err)
	}
	in := rules.CostInput{Module: mod, Cloud: run.Cloud, EnvClass: run.EnvClass, Inputs: run.Inputs, Budget: budget, Threshold: threshold, Current: current}
	if err = s.fillPrices(ctx, run, &in); err != nil {
		return contracts.CostResult{}, err
	}
	for _, r := range doc.Resources {
		in.EgressGB += r.EgressGB
	}
	var res contracts.CostResult
	err = ruled(ctx, "cost_gate", func() error {
		cross, err := rules.CheckCrossCloud(s.deps.Policy, run.Cloud, run.Inputs)
		if err != nil {
			return err
		}
		res = rules.CostGate(s.deps.Policy, in, cross)
		return nil
	})
	return res, err
}

func (s *InfrastructureAsCodeService) fillPrices(ctx context.Context, run contracts.Run, in *rules.CostInput) error {
	if run.Operation != contracts.OpDestroy {
		size, _ := run.Inputs["size_class"].(string)
		price, err := s.deps.Pricing.Monthly(ctx, in.Module, run.Cloud, size)
		if err != nil {
			return err
		}
		in.NewMonthly = price
	}
	if run.ResourceID != "" {
		res, err := s.deps.Repo.GetResource(ctx, run.TenantID, run.ResourceID)
		if err != nil {
			return translate(err)
		}
		in.OldMonthly = res.Monthly
	}
	return nil
}

func (s *InfrastructureAsCodeService) Preview(ctx context.Context, who contracts.Principal, in contracts.CreateInput) (contracts.PlanPreview, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"preview", func(ctx context.Context) (contracts.PlanPreview, error) {
		return s.preview(ctx, who, in)
	})
}

func (s *InfrastructureAsCodeService) preview(ctx context.Context, who contracts.Principal, in contracts.CreateInput) (contracts.PlanPreview, error) {
	prep, err := s.prepare(ctx, who, in)
	if err != nil {
		return contracts.PlanPreview{}, err
	}
	var cfg string
	err = ruled(ctx, "generate", func() (err error) {
		cfg, err = rules.RenderStackConfig(s.deps.Policy, prep.run, prep.module)
		return err
	})
	if err != nil {
		return contracts.PlanPreview{}, sharederrors.NewRuleViolationError(rules.RuleInputs, "generated config rejected")
	}
	req := contracts.PlanRequest{Run: prep.run, Identity: rules.ResolveIdentity(s.deps.Policy, prep.run), Config: cfg, DryRun: true, Key: workflows.PlanKey(prep.run, 0)}
	res, err := s.deps.Engine.Plan(ctx, req)
	if err != nil {
		return contracts.PlanPreview{}, err
	}
	return s.assemble(ctx, prep, res)
}

func (s *InfrastructureAsCodeService) assemble(ctx context.Context, prep prepared, res contracts.PlanResult) (contracts.PlanPreview, error) {
	sum := rules.Summarize(res.Summary.Doc)
	sum.Hash = res.Summary.Hash
	var pol contracts.PolicyResult
	if err := ruled(ctx, "policy", func() error {
		pol = rules.EvaluatePlan(s.deps.Policy, prep.run, prep.module, res.Summary.Doc)
		return nil
	}); err != nil {
		return contracts.PlanPreview{}, err
	}
	cost, err := s.costFor(ctx, prep.run, prep.module, res.Summary.Doc)
	if err != nil {
		return contracts.PlanPreview{}, err
	}
	return contracts.PlanPreview{Plan: sum, Policy: pol, Cost: cost, ChangeClass: rules.ClassifyChange(pol, cost), RequiredApprovals: rules.RequiredRoles(s.deps.Policy, pol, cost)}, nil
}

func (s *InfrastructureAsCodeService) CreateRun(ctx context.Context, who contracts.Principal, in contracts.CreateInput, key string) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"create_run", func(ctx context.Context) (contracts.Run, error) {
		return s.createRun(ctx, who, in, key)
	})
}

func (s *InfrastructureAsCodeService) createRun(ctx context.Context, who contracts.Principal, in contracts.CreateInput, key string) (contracts.Run, error) {
	if key == "" {
		return contracts.Run{}, sharederrors.NewIdempotencyKeyMissingError("Idempotency-Key is required")
	}
	prep, err := s.prepare(ctx, who, in)
	if err != nil {
		return contracts.Run{}, err
	}
	prep.run.IdempotencyKey, prep.run.RequestHash = key, hashRequest(in.Cloud, in.Env, in.Module, in.Version, in.Inputs)
	return s.persistNew(ctx, prep.run)
}

func (s *InfrastructureAsCodeService) persistNew(ctx context.Context, run contracts.Run) (contracts.Run, error) {
	budget, _, err := s.limits(ctx, run.TenantID)
	if err != nil {
		return run, err
	}
	current, err := s.deps.Repo.TenantSpend(ctx, run.TenantID)
	if err != nil {
		return run, translate(err)
	}
	if err = ruled(ctx, "budget", func() error { return rules.BudgetExhausted(s.deps.Policy, run.Operation, budget, current) }); err != nil {
		return run, err
	}
	stack, err := s.deps.Repo.GetStack(ctx, run.TenantID, run.StackKey)
	if err != nil {
		return run, translate(err)
	}
	if err = ruled(ctx, "stack_free", func() error { return rules.CheckStackFree(stack) }); err != nil {
		return run, err
	}
	ev := s.newEvent(run.TenantID, run.PublicID, contracts.EventRunRequested, map[string]any{"stackKey": run.StackKey, "operation": run.Operation})
	out, _, err := s.deps.Repo.CreateRun(ctx, run, ev)
	return out, translate(err)
}
