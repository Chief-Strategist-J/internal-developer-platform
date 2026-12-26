/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGY CATALOG SERVICE (V.3 role 07)

1. Purpose: serves the standard strategy parameters and derives plan defaults (replicas, orchestrator strategy text) from them.
2. Invariants: a repository without a catalog yields an empty list; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *DeploymentStrategiesService) ListCatalog(ctx context.Context) ([]contracts.CatalogEntry, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_catalog", func(ctx context.Context) ([]contracts.CatalogEntry, error) {
		catalog, ok := s.repo.(ports.CatalogPort)
		if !ok {
			return []contracts.CatalogEntry{}, nil
		}
		return catalog.ListCatalog(ctx)
	})
}

func (s *DeploymentStrategiesService) defaultPlanReplicas(ctx context.Context, plan *contracts.RolloutPlan) error {
	if plan.Replicas != 0 {
		return nil
	}
	_, replicas, err := s.PlanDefaults(ctx, plan.StrategyType)
	plan.Replicas = replicas
	return err
}

func (s *DeploymentStrategiesService) PlanDefaults(ctx context.Context, planType contracts.StrategyType) (string, int, error) {
	entries, err := s.ListCatalog(ctx)
	if err != nil {
		return "", 0, err
	}
	return contracts.CatalogKey(entries, planType), contracts.CatalogReplicas(entries, planType), nil
}
