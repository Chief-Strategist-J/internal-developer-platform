/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh ENROLLMENT SERVICE

  - Enrollment is explicit, PlatformAdmin only, confirmed and audited; it sets the injection label.
  - Environments that need approval fail closed: the approval flow owns those changes.
*/
package service

import (
	"context"
	"slices"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *MeshService) namespaceView(ctx context.Context, scope contracts.Scope, name string) (contracts.Namespace, error) {
	if err := contracts.ValidateName(contracts.PathNamespace, name); err != nil {
		return contracts.Namespace{}, err
	}
	if err := s.checkCluster(scope); err != nil {
		return contracts.Namespace{}, err
	}
	ns, err := s.cluster.Namespace(ctx, name)
	if err != nil || !s.settings.Policy.Visible(scope, ns) {
		return contracts.Namespace{}, hidden(err)
	}
	pods, err := s.cluster.Pods(ctx, name)
	return s.settings.Policy.Namespace(ns, pods.Items), err
}

func (s *MeshService) Validate(ctx context.Context, scope contracts.Scope, name string) (contracts.Validation, error) {
	return traced(ctx, "validate", func(ctx context.Context) (contracts.Validation, error) {
		view, err := s.namespaceView(ctx, scope, name)
		if err != nil {
			return contracts.Validation{}, err
		}
		status, err := s.Status(ctx, scope)
		findings := s.settings.Policy.Findings(view, status.Installed)
		return contracts.Validation{
			Valid:    !rules.HasError(findings),
			Findings: append([]contracts.Finding{}, findings...),
		}, err
	})
}

func (s *MeshService) Enroll(ctx context.Context, scope contracts.Scope, name string, cmd contracts.EnrollCommand) (contracts.Enrollment, error) {
	if cmd.ConfirmNamespace != name {
		return contracts.Enrollment{}, sharedErrors.NewRuleViolationError(contracts.RuleConfirm,
			"confirmNamespace must equal the namespace").At("confirmNamespace")
	}
	labels := map[string]*string{s.settings.Policy.InjectionKey: &s.settings.Policy.InjectionValue}
	return s.change(ctx, scope, name, contracts.ActionEnroll, labels)
}

func (s *MeshService) Unenroll(ctx context.Context, scope contracts.Scope, name string) (contracts.Enrollment, error) {
	labels := map[string]*string{s.settings.Policy.InjectionKey: nil}
	return s.change(ctx, scope, name, contracts.ActionUnenroll, labels)
}

func (s *MeshService) guardChange(ctx context.Context, scope contracts.Scope, name string) error {
	if !scope.Platform {
		return sharedErrors.NewForbiddenError("only a PlatformAdmin can change mesh enrollment")
	}
	if _, err := s.namespaceView(ctx, scope, name); err != nil {
		return err
	}
	if slices.Contains(s.settings.Policy.Protected, name) {
		return sharedErrors.NewRuleViolationError(contracts.RuleProtected, "this namespace is protected")
	}
	if s.settings.Policy.NeedsApproval() {
		return sharedErrors.NewRuleViolationError(contracts.RuleApproval, "this environment needs a network-change approval")
	}
	return s.requireMesh(ctx, scope)
}

func (s *MeshService) change(ctx context.Context, scope contracts.Scope, name, action string, labels map[string]*string) (contracts.Enrollment, error) {
	return traced(ctx, "enrollment", func(ctx context.Context) (contracts.Enrollment, error) {
		if err := s.guardChange(ctx, scope, name); err != nil {
			return contracts.Enrollment{}, err
		}
		if err := s.store.Record(ctx, contracts.AuditEntry{
			Action: action, TenantID: scope.TenantID, ActorID: scope.ActorID, ClusterID: scope.ClusterID, Namespace: name,
		}); err != nil {
			return contracts.Enrollment{}, err
		}
		if err := s.cluster.LabelNamespace(ctx, name, labels); err != nil {
			return contracts.Enrollment{}, err
		}
		view, err := s.namespaceView(ctx, scope, name)
		return contracts.Enrollment{Namespace: view}, err
	})
}
