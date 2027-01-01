/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE RESOURCES AND SAVINGS SUB-SERVICE (V.3 role 06, Invariant B)

1. Purpose:
   - Inventory reads, input changes (PATCH) and retirement (DELETE with retention decision) that start a normal run,
     plus savings proposals that become a normal run when accepted (IAC-14).
2. Invariants:
   - Every change goes through the full plan, policy, cost and approval pipeline; nothing here applies anything directly.
   - Writes carry an If-Match revision (412 on mismatch); lookups are tenant-scoped (404 on mismatch).
   - Savings never change protected inputs (encryption, backups, HA, deletion protection, data class).
   - Zero inline comments below this header.
*/

package service

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *InfrastructureAsCodeService) ListResources(ctx context.Context, who contracts.Principal, f contracts.ResourceFilter, page contracts.PageAfter) ([]contracts.Resource, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_resources", func(ctx context.Context) ([]contracts.Resource, error) {
		return s.listResources(ctx, who, f, page)
	})
}

func (s *InfrastructureAsCodeService) listResources(ctx context.Context, who contracts.Principal, f contracts.ResourceFilter, page contracts.PageAfter) ([]contracts.Resource, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	if f.Env != "" {
		if _, ok := s.deps.Policy.EnvClasses[f.Env]; !ok {
			return nil, sharederrors.NewValidationError("unknown environment filter").AtQuery("environment")
		}
	}
	items, err := s.deps.Repo.ListResources(ctx, who.TenantID, f, page)
	return items, translate(err)
}

func (s *InfrastructureAsCodeService) loadActive(ctx context.Context, who contracts.Principal, id string, expected int64) (contracts.Resource, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Resource{}, err
	}
	res, err := s.deps.Repo.GetResource(ctx, who.TenantID, id)
	if err != nil {
		return res, translate(err)
	}
	if res.Revision != expected {
		return res, sharederrors.NewPreconditionFailedError("resource changed since it was read")
	}
	if res.Status != contracts.ResourceActive {
		return res, sharederrors.NewConflictError("resource is not active")
	}
	return res, nil
}

func (s *InfrastructureAsCodeService) resourceRun(ctx context.Context, who contracts.Principal, res contracts.Resource, op string) (contracts.Run, error) {
	in := contracts.CreateInput{Cloud: res.Cloud, Env: res.Env, Module: res.Module, Version: res.Version, Inputs: res.Inputs}
	prep, err := s.prepareChange(ctx, who, in, op)
	if err != nil {
		return prep.run, err
	}
	prep.run.Operation, prep.run.ResourceID = op, res.PublicID
	return prep.run, nil
}

func (s *InfrastructureAsCodeService) prepareChange(ctx context.Context, who contracts.Principal, in contracts.CreateInput, op string) (prepared, error) {
	if op == contracts.OpDestroy {
		mod, class, _, err := s.validateDestroy(in)
		return prepared{module: mod, run: s.newRun(who, mod, in, class)}, err
	}
	return s.prepare(ctx, who, in)
}

func (s *InfrastructureAsCodeService) validateDestroy(in contracts.CreateInput) (contracts.Module, string, bool, error) {
	mod, err := rules.FindModule(s.deps.Policy, in.Module, in.Version)
	if err != nil {
		return mod, "", false, err
	}
	class, err := rules.ResolveEnvClass(s.deps.Policy, in.Env)
	return mod, class, false, err
}

func (s *InfrastructureAsCodeService) PatchResource(ctx context.Context, who contracts.Principal, id string, patch map[string]any, req ChangeRequest) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"patch_resource", func(ctx context.Context) (contracts.Run, error) {
		return s.patchResource(ctx, who, id, patch, req)
	})
}

func (s *InfrastructureAsCodeService) patchResource(ctx context.Context, who contracts.Principal, id string, patch map[string]any, req ChangeRequest) (contracts.Run, error) {
	res, err := s.loadActive(ctx, who, id, req.Expected)
	if err != nil {
		return contracts.Run{}, err
	}
	merged := map[string]any{}
	for k, v := range res.Inputs {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	res.Inputs = merged
	run, err := s.resourceRun(ctx, who, res, contracts.OpUpdate)
	if err != nil {
		return run, err
	}
	run.IdempotencyKey, run.RequestHash, run.SourceRef = req.Key, hashRequest(id, patch), req.SourceRef
	return s.persistNew(ctx, run)
}

type ChangeRequest struct {
	Expected  int64
	Key       string
	Retention string
	SourceRef string
}

func (s *InfrastructureAsCodeService) DeleteResource(ctx context.Context, who contracts.Principal, id string, req ChangeRequest) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"delete_resource", func(ctx context.Context) (contracts.Run, error) {
		return s.deleteResource(ctx, who, id, req)
	})
}

func (s *InfrastructureAsCodeService) deleteResource(ctx context.Context, who contracts.Principal, id string, req ChangeRequest) (contracts.Run, error) {
	res, err := s.loadActive(ctx, who, id, req.Expected)
	if err != nil {
		return contracts.Run{}, err
	}
	mod, err := rules.FindModule(s.deps.Policy, res.Module, res.Version)
	if err != nil {
		return contracts.Run{}, err
	}
	if err = ruled(ctx, "retention", func() error { return rules.ValidateRetention(mod, contracts.OpDestroy, req.Retention) }); err != nil {
		return contracts.Run{}, err
	}
	run, err := s.resourceRun(ctx, who, res, contracts.OpDestroy)
	if err != nil {
		return run, err
	}
	run.IdempotencyKey, run.RequestHash, run.Retention = req.Key, hashRequest(id, req.Retention), req.Retention
	return s.persistNew(ctx, run)
}

func (s *InfrastructureAsCodeService) ListSavings(ctx context.Context, who contracts.Principal, page contracts.PageAfter) ([]contracts.Savings, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_savings", func(ctx context.Context) ([]contracts.Savings, error) {
		return s.listSavings(ctx, who, page)
	})
}

func (s *InfrastructureAsCodeService) listSavings(ctx context.Context, who contracts.Principal, page contracts.PageAfter) ([]contracts.Savings, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	items, err := s.deps.Repo.ListSavings(ctx, who.TenantID, page)
	return items, translate(err)
}

func (s *InfrastructureAsCodeService) AcceptSavings(ctx context.Context, who contracts.Principal, id string) (contracts.Run, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"accept_savings", func(ctx context.Context) (contracts.Run, error) {
		return s.acceptSavings(ctx, who, id)
	})
}

func (s *InfrastructureAsCodeService) acceptSavings(ctx context.Context, who contracts.Principal, id string) (contracts.Run, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Run{}, err
	}
	prop, err := s.deps.Repo.GetSavings(ctx, who.TenantID, id)
	if err != nil {
		return contracts.Run{}, translate(err)
	}
	if prop.Status != contracts.SavingsOpen {
		return contracts.Run{}, sharederrors.NewConflictError("savings proposal is not open")
	}
	if err = ruled(ctx, "savings", func() error { return rules.CheckSavingsChange(s.deps.Policy, prop.Changes) }); err != nil {
		return contracts.Run{}, err
	}
	res, err := s.deps.Repo.GetResource(ctx, who.TenantID, prop.ResourceID)
	if err != nil {
		return contracts.Run{}, translate(err)
	}
	run, err := s.PatchResource(ctx, who, res.PublicID, prop.Changes, ChangeRequest{Expected: res.Revision, Key: "iac-savings:" + who.TenantID + ":" + prop.PublicID, SourceRef: prop.PublicID})
	if err != nil {
		return run, err
	}
	prop.Status, prop.RunID = contracts.SavingsAccepted, run.PublicID
	ev := s.newEvent(who.TenantID, prop.PublicID, contracts.EventSavings, map[string]any{"runId": run.PublicID, "actor": who.ID})
	return run, translate(s.deps.Repo.SaveSavings(ctx, prop, &ev))
}
