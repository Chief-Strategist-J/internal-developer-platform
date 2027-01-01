package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"
	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/recovery"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

// addCustomRolePermissions grants what the subject's bound tenant roles allow; a failed read grants nothing.
func (s *RBACService) addCustomRolePermissions(ctx context.Context, req rbacContracts.EvaluationRequest) rbacContracts.EvaluationRequest {
	if s.customRoles == nil || req.Subject.TenantID == "" || req.Subject.ID == "" {
		return req
	}
	perms, err := s.customRoles.BoundCustomPermissions(ctx, req.Subject.TenantID, req.Subject.ID)
	recovery.Note(ctx, "custom_role_permissions", err)
	req.Subject.Permissions = append(slices.Clone(req.Subject.Permissions), perms...)
	return req
}

func (s *RBACService) holder(ctx context.Context, caller rbacContracts.Subject) func(rbacContracts.Permission) bool {
	req := s.enrichEvaluationRequest(ctx, rbacContracts.EvaluationRequest{Subject: caller})
	return func(p rbacContracts.Permission) bool {
		check := req
		check.Resource, check.Action = p.Resource, p.Action
		return rules.Holds(check)
	}
}

func (s *RBACService) listRoles(ctx context.Context, tenantID string) ([]rbacContracts.RoleRecord, error) {
	if s.customRoles == nil {
		return nil, errors.NewInternalError("role repository is not configured")
	}
	return s.customRoles.ListRoles(ctx, tenantID)
}

func (s *RBACService) RoleMatrix(ctx context.Context, caller rbacContracts.Subject) (rbacContracts.RoleMatrix, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".role_matrix", func(ctx context.Context) (rbacContracts.RoleMatrix, error) {
		roles, err := s.listRoles(ctx, caller.TenantID)
		if err != nil {
			return rbacContracts.RoleMatrix{}, err
		}
		holds := s.holder(ctx, caller)
		catalog := slices.Clone(rules.PermissionCatalog)
		for i := range catalog {
			catalog[i].Grantable = holds(rbacContracts.Permission{Resource: catalog[i].Resource, Action: catalog[i].Action})
		}
		return rbacContracts.RoleMatrix{Roles: roles, Permissions: catalog}, nil
	}, attribute.String("tenant_id", caller.TenantID))
}

// SaveRole creates a custom role when name is empty, otherwise updates the given version of it.
func (s *RBACService) SaveRole(ctx context.Context, caller rbacContracts.Subject, name rbacContracts.RoleName, version int64, input rbacContracts.SaveRoleRequest) (rbacContracts.RoleRecord, error) {
	return instrument.SpanResult(ctx, rbacSpanPrefix+".save_role", func(ctx context.Context) (rbacContracts.RoleRecord, error) {
		current := rbacContracts.RoleRecord{Name: rbacContracts.RoleName("role-" + ids.Hex(13)), Version: 1, Holders: []string{}}
		create := name == ""
		if !create {
			found, err := s.customRole(ctx, caller.TenantID, name)
			if err != nil {
				return rbacContracts.RoleRecord{}, err
			}
			current = found
		}
		if err := rules.ValidateCustomRole(input, current.Permissions, s.holder(ctx, caller)); err != nil {
			return rbacContracts.RoleRecord{}, err
		}
		before := current.Permissions
		current.DisplayName, current.Description = strings.TrimSpace(input.DisplayName), strings.TrimSpace(input.Description)
		current.Permissions = append([]rbacContracts.Permission{}, input.Permissions...)
		err := s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			write := s.customRoles.InsertRole
			if !create {
				current.Version, write = version, s.customRoles.UpdateRole
			}
			if err := write(txCtx, caller.TenantID, current); err != nil {
				return err
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionWrite, fmt.Sprintf("custom role %s saved: before %v after %v", current.Name, before, current.Permissions))
		})
		if err != nil {
			return rbacContracts.RoleRecord{}, err
		}
		if !create {
			current.Version++
			s.forgetHolders(current.Holders)
		}
		return current, nil
	}, attribute.String("tenant_id", caller.TenantID))
}

func (s *RBACService) DeleteRole(ctx context.Context, caller rbacContracts.Subject, name rbacContracts.RoleName, version int64) error {
	return instrument.Span(ctx, rbacSpanPrefix+".delete_role", func(ctx context.Context) error {
		role, err := s.customRole(ctx, caller.TenantID, name)
		if err != nil {
			return err
		}
		if len(role.Holders) > 0 {
			return errors.NewConflictError(fmt.Sprintf("%d people hold this role; remove them first", len(role.Holders)))
		}
		return s.runInUnitOfWork(ctx, caller.TenantID, func(txCtx context.Context) error {
			if err := s.customRoles.DeleteRole(txCtx, caller.TenantID, name, version); err != nil {
				return err
			}
			return s.auditRole(txCtx, caller, rbacContracts.ActionDelete, fmt.Sprintf("custom role %s deleted: had %v", name, role.Permissions))
		})
	}, attribute.String("tenant_id", caller.TenantID), attribute.String("role", string(name)))
}

func (s *RBACService) customRole(ctx context.Context, tenantID string, name rbacContracts.RoleName) (rbacContracts.RoleRecord, error) {
	roles, err := s.listRoles(ctx, tenantID)
	if err != nil {
		return rbacContracts.RoleRecord{}, err
	}
	for _, role := range roles {
		if role.Name != name {
			continue
		}
		if role.BuiltIn {
			return rbacContracts.RoleRecord{}, errors.NewForbiddenError("built-in roles cannot be changed")
		}
		return role, nil
	}
	return rbacContracts.RoleRecord{}, errors.NewNotFoundError("role not found")
}

func (s *RBACService) auditRole(ctx context.Context, caller rbacContracts.Subject, action rbacContracts.Action, reason string) error {
	return s.dispatchLifecycleAudit(ctx, lifecycleAuditSpec{
		tenantID: caller.TenantID, subjectID: caller.ID, resource: rbacContracts.ResourceAuth,
		action: action, decision: "PERMIT", reason: reason,
	})
}

func (s *RBACService) forgetHolders(subjects []string) {
	if s.permitCache == nil {
		return
	}
	for _, subject := range subjects {
		s.permitCache.invalidateSubject(subject)
	}
}
