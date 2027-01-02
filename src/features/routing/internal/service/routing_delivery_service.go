/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing DELIVERY SETTINGS SERVICE

  - Portal-owned delivery settings per cluster; nothing has a default.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *RoutingService) Delivery(ctx context.Context, scope contracts.Scope, clusterID string) (contracts.DeliverySettings, error) {
	return s.ports.Repository.Settings(ctx, scope.TenantID, clusterID)
}

func (s *RoutingService) SaveDelivery(ctx context.Context, scope contracts.Scope, next contracts.DeliverySettings) (contracts.DeliverySettings, error) {
	if !scope.Platform {
		return next, sharedErrors.NewForbiddenError("only a PlatformAdmin can change delivery settings")
	}
	if findings := rules.ValidSettings(next); len(findings) > 0 {
		return next, sharedErrors.NewValidationError(findings[0].Field + ": " + findings[0].Detail).At(findings[0].Field)
	}
	next.Version++
	return next, s.ports.Repository.SaveSettings(ctx, scope.TenantID, next)
}

func (s *RoutingService) configured(ctx context.Context, scope contracts.Scope, clusterID string) (contracts.DeliverySettings, error) {
	settings, err := s.Delivery(ctx, scope, clusterID)
	if err == nil && settings.Version == 0 {
		err = sharedErrors.NewRuleViolationError(contracts.RuleNotConfigured, "set the delivery settings of this cluster first")
	}
	return settings, err
}
