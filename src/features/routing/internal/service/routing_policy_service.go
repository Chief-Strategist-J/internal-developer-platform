/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing APP TRAFFIC POLICY SERVICE

  - One policy per app and environment, written through the same change flow.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *RoutingService) Policy(ctx context.Context, scope contracts.Scope, appID, environment string) (*contracts.AppTrafficPolicy, error) {
	policy, err := s.ports.Repository.Policy(ctx, scope.TenantID, appID, environment)
	if err != nil {
		return nil, err
	}
	return &policy, nil
}

func (s *RoutingService) NewPolicy(scope contracts.Scope, appID, environment string) *contracts.AppTrafficPolicy {
	return &contracts.AppTrafficPolicy{
		Head:  contracts.Head{ID: newID(prefixes[contracts.ResourceKindAppTrafficPolicy]), Environment: environment, State: contracts.StateActive},
		AppID: appID,
	}
}

func (s *RoutingService) ownApp(ctx context.Context, tenantID, appID string) error {
	if s.ports.Apps == nil {
		return sharedErrors.NewDownstreamUnavailableError("application ownership cannot be checked")
	}
	found, err := s.ports.Apps.AppExists(ctx, tenantID, appID)
	if err != nil {
		return err
	}
	if !found {
		return sharedErrors.NewNotFoundError("application not found")
	}
	return nil
}

func (s *RoutingService) PutPolicy(ctx context.Context, scope contracts.Scope, policy *contracts.AppTrafficPolicy) (contracts.Accepted, error) {
	if err := s.ownApp(ctx, scope.TenantID, policy.AppID); err != nil {
		return contracts.Accepted{}, err
	}
	if policy.Version == 0 {
		policy.Version = 1
		return s.write(ctx, scope, plan{operation: contracts.OperationCreate, after: policy})
	}
	return s.Mutate(ctx, scope, policy, func(contracts.Resource) error { return nil })
}

func (s *RoutingService) PatchPolicy(ctx context.Context, scope contracts.Scope, policy *contracts.AppTrafficPolicy, change func(*contracts.AppTrafficPolicy)) (contracts.Accepted, error) {
	return s.Mutate(ctx, scope, policy, func(contracts.Resource) error {
		change(policy)
		return nil
	})
}

func (s *RoutingService) PolicyHistory(ctx context.Context, scope contracts.Scope, appID, environment string) ([]contracts.NetworkChange, error) {
	policy, err := s.Policy(ctx, scope, appID, environment)
	if err != nil {
		return nil, err
	}
	return s.Changes(ctx, scope, ports.ChangeFilter{ResourceID: policy.ID})
}

func (s *RoutingService) Runtime() (ports.GatewayRuntimePort, error) {
	if s.ports.Runtime == nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("no cluster access is configured")
	}
	return s.ports.Runtime, nil
}
