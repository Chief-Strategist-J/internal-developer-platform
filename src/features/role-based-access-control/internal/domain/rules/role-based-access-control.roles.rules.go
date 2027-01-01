package rules

import (
	"slices"
	"strings"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

// PermissionCatalog lists the resource and action pairs a custom role may hold: those the platform's route guards and built-in roles use.
var PermissionCatalog = []rbacContracts.PermissionEntry{
	{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionRead, Area: "Services", Label: "View services"},
	{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionWrite, Area: "Services", Label: "Create and edit services"},
	{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionUpdate, Area: "Services", Label: "Update services"},
	{Resource: rbacContracts.ResourceSourceControl, Action: rbacContracts.ActionRead, Area: "Source control", Label: "View repositories"},
	{Resource: rbacContracts.ResourceSourceControl, Action: rbacContracts.ActionExecute, Area: "Source control", Label: "Run repository workflows"},
	{Resource: rbacContracts.ResourceInfrastructure, Action: rbacContracts.ActionRead, Area: "Infrastructure", Label: "View infrastructure"},
	{Resource: rbacContracts.ResourceInfrastructure, Action: rbacContracts.ActionWrite, Area: "Infrastructure", Label: "Change infrastructure"},
	{Resource: rbacContracts.ResourceInfrastructure, Action: rbacContracts.ActionScale, Area: "Infrastructure", Label: "Scale workloads"},
	{Resource: rbacContracts.ResourceInfrastructure, Action: rbacContracts.ActionExecute, Area: "Infrastructure", Label: "Run commands on infrastructure", Sensitive: true},
	{Resource: rbacContracts.Resource(authz.ResourceObservability), Action: rbacContracts.ActionRead, Area: "Observability", Label: "View metrics, logs and traces"},
	{Resource: rbacContracts.ResourceAuditLogs, Action: rbacContracts.ActionRead, Area: "Audit", Label: "View audit log"},
	{Resource: rbacContracts.ResourceAudit, Action: rbacContracts.Action(authz.ActionReadSensitive), Area: "Audit", Label: "View sensitive audit details", Sensitive: true},
	{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionRead, Area: "People and access", Label: "View people and roles"},
	{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionWrite, Area: "People and access", Label: "Manage roles and access", Sensitive: true},
	{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionExecute, Area: "People and access", Label: "Run identity actions", Sensitive: true},
}

// Holds reports whether the enriched request's subject has the permission, without evaluating environment guards.
func Holds(req rbacContracts.EvaluationRequest) bool {
	return isActionPermitted(req, collectEffectivePermissions(req), hasPlatformAdminRole(req.Subject.Roles))
}

// ValidateCustomRole checks the input; only permissions missing from current need to be held by the actor.
func ValidateCustomRole(input rbacContracts.SaveRoleRequest, current []rbacContracts.Permission, holds func(rbacContracts.Permission) bool) error {
	if strings.TrimSpace(input.DisplayName) == "" {
		return errors.NewValidationError("displayName is required").At("displayName")
	}
	for _, p := range input.Permissions {
		if !slices.ContainsFunc(PermissionCatalog, func(e rbacContracts.PermissionEntry) bool { return e.Resource == p.Resource && e.Action == p.Action }) {
			return errors.NewValidationError("unknown permission " + string(p.Resource) + ":" + string(p.Action)).At("permissions")
		}
		if !slices.Contains(current, p) && !holds(p) {
			return errors.NewForbiddenError("you cannot grant a permission you do not hold: " + string(p.Resource) + ":" + string(p.Action))
		}
	}
	return nil
}
