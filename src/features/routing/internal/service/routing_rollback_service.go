/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing ROLLBACK SERVICE

  - A rollback is a new change back to the resource embedded in the previous manifest.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *RoutingService) current(ctx context.Context, scope contracts.Scope, change contracts.NetworkChange, diff contracts.NetworkChangeDiff) (contracts.Resource, error) {
	if change.ResourceKind != contracts.ResourceKindAppTrafficPolicy {
		return s.ports.Repository.Get(ctx, query(scope, change.ClusterID, change.ResourceKind, change.ResourceID))
	}
	applied, ok, err := rules.Restore(diff.ManifestAfter, change.ResourceKind)
	if err != nil || !ok {
		return nil, sharedErrors.NewConflictError("this change cannot be rolled back")
	}
	policy := applied.(*contracts.AppTrafficPolicy)
	found, err := s.ports.Repository.Policy(ctx, scope.TenantID, policy.AppID, policy.Environment)
	return &found, err
}

func restoreTarget(current, previous contracts.Resource) contracts.Resource {
	version := current.Base().Version + 1
	if previous != nil {
		previous.Base().State, previous.Base().Version = contracts.StateActive, version
		return previous
	}
	current.Base().State, current.Base().Version = contracts.StateDeletePending, version
	if policy, ok := current.(*contracts.AppTrafficPolicy); ok {
		policy.TimeoutMs, policy.Retries, policy.LbAlgorithm, policy.CircuitBreaker = 0, nil, "", nil
	}
	return current
}

func (s *RoutingService) Rollback(ctx context.Context, scope contracts.Scope, change contracts.NetworkChange) (contracts.Accepted, error) {
	if change.State != contracts.ChangeStateSucceeded && change.State != contracts.ChangeStateFailed {
		return contracts.Accepted{}, sharedErrors.NewConflictError("only a succeeded or failed change can be rolled back")
	}
	diff, err := s.Diff(ctx, scope, change.ID)
	if err != nil {
		return contracts.Accepted{}, err
	}
	previous, ok, err := rules.Restore(diff.ManifestBefore, change.ResourceKind)
	if err != nil {
		return contracts.Accepted{}, err
	}
	if !ok {
		previous = nil
	}
	current, err := s.current(ctx, scope, change, diff)
	if err != nil {
		return contracts.Accepted{}, err
	}
	return s.write(ctx, scope, plan{
		operation: contracts.OperationRollback, before: diff.ManifestAfter,
		after: restoreTarget(current, previous), rollbackOf: change.ID,
	})
}
