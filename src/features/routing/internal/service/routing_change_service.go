/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CHANGE SERVICE

  - Plans, approves, applies and rolls back network changes.
*/
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/domain/rules"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type plan struct {
	operation  string
	before     string
	after      contracts.Resource
	rollbackOf string
}

func planHash(resourceID, before, after string) string {
	sum := sha256.Sum256([]byte(resourceID + "\x00" + before + "\x00" + after))
	return hex.EncodeToString(sum[:])
}

func (s *RoutingService) manifestAfter(ctx context.Context, scope contracts.Scope, p plan) (string, error) {
	if p.after.Base().State != contracts.StateActive {
		return "", nil
	}
	if err := s.check(ctx, scope, p.after); err != nil {
		return "", err
	}
	return s.render(ctx, scope, p.after)
}

func (s *RoutingService) write(ctx context.Context, scope contracts.Scope, p plan) (contracts.Accepted, error) {
	assignIdentity(p.after)
	after, err := s.manifestAfter(ctx, scope, p)
	if err != nil {
		return contracts.Accepted{}, err
	}
	head := p.after.Base()
	settings, err := s.configured(ctx, scope, head.ClusterID)
	if err != nil {
		return contracts.Accepted{}, err
	}
	change, err := s.newChange(scope, p, settings.ChangeExpirySeconds)
	if err != nil {
		return contracts.Accepted{}, err
	}
	change.PlanHash = planHash(head.ID, p.before, after)
	diff := contracts.NetworkChangeDiff{ChangeID: change.ID, ManifestBefore: p.before, ManifestAfter: after, PlanHash: change.PlanHash}
	err = s.ports.Repository.Commit(ctx, scope.TenantID, contracts.Write{Resource: p.after, Change: change, Diff: diff})
	return contracts.Accepted{ChangeID: change.ID, ResourceID: head.ID, Kind: p.after.Kind(), CreatedAt: s.ports.Clock.Now()}, err
}

func (s *RoutingService) newChange(scope contracts.Scope, p plan, expirySeconds int) (contracts.NetworkChange, error) {
	head, expires := p.after.Base(), s.ports.Clock.After(expirySeconds)
	change := contracts.NetworkChange{
		ID: newID("nchg"), ClusterID: head.ClusterID, Environment: head.Environment, ResourceKind: p.after.Kind(),
		ResourceID: head.ID, Operation: p.operation, State: contracts.ChangeStatePlanned, AuthorID: scope.ActorID,
		ExpiresAt: &expires, Version: 1, RollbackOf: p.rollbackOf,
	}
	next := contracts.ChangeStateApproved
	if rules.NeedsApproval(s.settings.ApprovalEnvironments, head.Environment, s.settings.PlatformEnvironment) {
		next = contracts.ChangeStateAwaitingApproval
	}
	return change, rules.Transition(&change, next)
}

func (s *RoutingService) Changes(ctx context.Context, scope contracts.Scope, filter ports.ChangeFilter) ([]contracts.NetworkChange, error) {
	return s.ports.Repository.ListChanges(ctx, scope.TenantID, filter)
}

func (s *RoutingService) Change(ctx context.Context, scope contracts.Scope, id string) (contracts.NetworkChange, error) {
	return s.ports.Repository.GetChange(ctx, scope.TenantID, id)
}

func (s *RoutingService) Diff(ctx context.Context, scope contracts.Scope, id string) (contracts.NetworkChangeDiff, error) {
	return s.ports.Repository.GetChangeDiff(ctx, scope.TenantID, id)
}

func accepted(change contracts.NetworkChange) contracts.Accepted {
	return contracts.Accepted{ChangeID: change.ID, ResourceID: change.ResourceID, Kind: change.ResourceKind, CreatedAt: change.UpdatedAt}
}

func (s *RoutingService) decide(ctx context.Context, scope contracts.Scope, change contracts.NetworkChange, act func(*contracts.NetworkChange) error) (contracts.Accepted, error) {
	expirable := []string{contracts.ChangeStateAwaitingApproval, contracts.ChangeStateApproved}
	if change.ExpiresAt != nil && change.ExpiresAt.Before(s.ports.Clock.Now()) && slices.Contains(expirable, change.State) {
		if err := rules.Transition(&change, contracts.ChangeStateExpired); err != nil {
			return contracts.Accepted{}, err
		}
		if err := s.ports.Repository.SaveChange(ctx, scope.TenantID, change); err != nil {
			return contracts.Accepted{}, err
		}
		return contracts.Accepted{}, sharedErrors.NewConflictError("the change has expired")
	}
	if err := act(&change); err != nil {
		return contracts.Accepted{}, err
	}
	return accepted(change), s.ports.Repository.SaveChange(ctx, scope.TenantID, change)
}

func (s *RoutingService) Approve(ctx context.Context, scope contracts.Scope, change contracts.NetworkChange, hash string) (contracts.Accepted, error) {
	return s.decide(ctx, scope, change, func(c *contracts.NetworkChange) error {
		now := s.ports.Clock.Now()
		c.ApprovedAt = &now
		return rules.Approve(c, scope, hash)
	})
}

func (s *RoutingService) Apply(ctx context.Context, scope contracts.Scope, change contracts.NetworkChange, hash string) (contracts.Accepted, error) {
	if err := s.applyReady(ctx); err != nil {
		return contracts.Accepted{}, err
	}
	return s.decide(ctx, scope, change, func(c *contracts.NetworkChange) error { return rules.Apply(c, hash) })
}
