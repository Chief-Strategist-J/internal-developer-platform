/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE CATALOG, COST AND SETTINGS SUB-SERVICE (V.3 role 06, Invariant B)

1. Purpose:
   - Module catalog and indicative price reads, per-tenant cost summary against budget, and the versioned, audited,
     role-gated tenant settings (budget and per-change threshold) that override the ConfigMap defaults.
2. Invariants:
   - Settings writes need the configured settings-admin role, an If-Match version, and emit an audit outbox event in the same save.
   - Actual cloud spend is reported as null: no billing export adapter exists yet (honest partial).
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

func (s *InfrastructureAsCodeService) Modules(ctx context.Context, who contracts.Principal) ([]contracts.Module, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"modules", func(context.Context) ([]contracts.Module, error) {
		return s.modules(who)
	})
}

func (s *InfrastructureAsCodeService) modules(who contracts.Principal) ([]contracts.Module, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	return s.deps.Policy.Catalog, nil
}

func (s *InfrastructureAsCodeService) ModulePrice(ctx context.Context, who contracts.Principal, name, version string) ([]contracts.PriceRow, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"module_price", func(ctx context.Context) ([]contracts.PriceRow, error) {
		return s.modulePrice(ctx, who, name, version)
	})
}

func (s *InfrastructureAsCodeService) modulePrice(ctx context.Context, who contracts.Principal, name, version string) ([]contracts.PriceRow, error) {
	if err := requirePrincipal(who); err != nil {
		return nil, err
	}
	if !rules.IsSemVer(version) {
		return nil, sharederrors.NewValidationError("module version must follow semantic versioning").At("version")
	}
	mod, err := rules.FindModule(s.deps.Policy, name, version)
	if err != nil {
		return nil, sharederrors.NewNotFoundError("module version not found")
	}
	var rows []contracts.PriceRow
	for _, cloud := range mod.Clouds {
		for _, sc := range mod.SizeClasses {
			price, pErr := s.deps.Pricing.Monthly(ctx, mod, cloud, sc.Name)
			if pErr != nil {
				return nil, pErr
			}
			rows = append(rows, contracts.PriceRow{SizeClass: sc.Name, Cloud: cloud, MonthlyUSD: price})
		}
	}
	return rows, nil
}

func (s *InfrastructureAsCodeService) CostSummary(ctx context.Context, who contracts.Principal, f contracts.ResourceFilter) (contracts.CostSummary, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"cost_summary", func(ctx context.Context) (contracts.CostSummary, error) {
		return s.costSummary(ctx, who, f)
	})
}

func (s *InfrastructureAsCodeService) costSummary(ctx context.Context, who contracts.Principal, f contracts.ResourceFilter) (contracts.CostSummary, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.CostSummary{}, err
	}
	budget, _, err := s.limits(ctx, who.TenantID)
	if err != nil {
		return contracts.CostSummary{}, err
	}
	items, err := s.deps.Repo.ListResources(ctx, who.TenantID, f, contracts.PageAfter{})
	if err != nil {
		return contracts.CostSummary{}, translate(err)
	}
	out := contracts.CostSummary{TenantID: who.TenantID, Budget: budget, PerCloud: map[string]float64{}, WarnAt: budget * s.deps.Policy.WarnRatio}
	for _, r := range items {
		if r.Status == contracts.ResourceActive {
			out.Estimated += r.Monthly
			out.PerCloud[r.Cloud] += r.Monthly
		}
	}
	out.Headroom, out.Warning = budget-out.Estimated, out.Estimated >= out.WarnAt
	return out, nil
}

func (s *InfrastructureAsCodeService) GetSettings(ctx context.Context, who contracts.Principal) (contracts.Settings, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_settings", func(ctx context.Context) (contracts.Settings, error) {
		return s.getSettings(ctx, who)
	})
}

func (s *InfrastructureAsCodeService) getSettings(ctx context.Context, who contracts.Principal) (contracts.Settings, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Settings{}, err
	}
	cur, err := s.deps.Repo.GetSettings(ctx, who.TenantID)
	if err != nil {
		return contracts.Settings{}, translate(err)
	}
	if cur == nil {
		return contracts.Settings{TenantID: who.TenantID, BudgetUSD: s.deps.Policy.DefaultBudget, ChangeThreshold: s.deps.Policy.ChangeThreshold, Setup: s.deps.Setup}, nil
	}
	cur.Setup = s.deps.Setup
	return *cur, nil
}

func (s *InfrastructureAsCodeService) PutSettings(ctx context.Context, who contracts.Principal, budget, threshold float64, expected int64) (contracts.Settings, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"put_settings", func(ctx context.Context) (contracts.Settings, error) {
		out, err := s.putSettings(ctx, who, budget, threshold, expected)
		out.Setup = s.deps.Setup
		return out, err
	})
}

func (s *InfrastructureAsCodeService) putSettings(ctx context.Context, who contracts.Principal, budget, threshold float64, expected int64) (contracts.Settings, error) {
	if err := requirePrincipal(who); err != nil {
		return contracts.Settings{}, err
	}
	if !rules.HasRole(who, s.deps.Policy.SettingsRole) {
		return contracts.Settings{}, sharederrors.NewForbiddenError("the settings administrator role is required")
	}
	cur, err := s.GetSettings(ctx, who)
	if err != nil {
		return cur, err
	}
	if cur.Version != expected {
		return cur, sharederrors.NewPreconditionFailedError("settings changed since they were read")
	}
	next := contracts.Settings{TenantID: who.TenantID, BudgetUSD: budget, ChangeThreshold: threshold, UpdatedBy: who.ID, UpdatedAt: s.deps.Now(), Version: cur.Version + 1}
	ev := s.newEvent(who.TenantID, who.TenantID, contracts.EventSettings, map[string]any{"before": cur, "after": next, "actor": who.ID})
	return next, translate(s.deps.Repo.SaveSettings(ctx, next, ev))
}
