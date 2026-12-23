/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM VALIDATION RULES (G-11, BL-03)

 1. Role:
    - Pure domain validation for cloud connections, templates, projects, environments,
    dual-mode workspaces (catalog template OR user-uploaded Terraform repository),
    plan lifecycle transitions, and application infrastructure targets.
 2. Invariants:
    - Pure Go only; every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package rules

import (
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var (
	iacSlugRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,63}$`)
	iacIDTokenRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	iacAppIDRe   = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
)

func IsValidProgramID(id string) bool {
	return iacIDTokenRe.MatchString(strings.TrimSpace(id))
}

func ParseProgramIfMatch(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharederrors.NewPreconditionRequiredError("If-Match header with resource version is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\""), 10, 64)
	if err != nil || v < 1 {
		return 0, sharederrors.NewPreconditionFailedError("If-Match must contain a valid positive integer ETag version")
	}
	return v, nil
}

func ValidateCreateCloudConnection(req contracts.CreateCloudConnectionRequest) error {
	if len(strings.TrimSpace(req.Name)) < 3 || len(req.Name) > 64 {
		return sharederrors.NewValidationError("name must be between 3 and 64 characters")
	}
	if req.DefaultRegion == "" || len(req.AllowedRegions) == 0 {
		return sharederrors.NewValidationError("defaultRegion and allowedRegions are required")
	}
	switch req.Provider {
	case "AWS":
		if req.AuthType != "ASSUME_ROLE" || req.AccountID == "" || req.RoleARN == "" || req.ExternalIDReference == "" {
			return sharederrors.NewValidationError("AWS connection requires ASSUME_ROLE, accountId, roleArn, and externalIdReference")
		}
		return nil
	case "GCP":
		if req.AuthType != "WORKLOAD_IDENTITY_FEDERATION" || req.ProjectID == "" || req.ServiceAccount == "" || req.CredentialReference == "" {
			return sharederrors.NewValidationError("GCP connection requires WORKLOAD_IDENTITY_FEDERATION, projectId, serviceAccount, and credentialReference")
		}
		return nil
	default:
		return sharederrors.NewValidationError("provider must be AWS or GCP")
	}
}

func ApplyCloudConnectionPatch(cur contracts.CloudConnection, req contracts.UpdateCloudConnectionRequest) (contracts.CloudConnection, error) {
	next := cur
	if req.Name != nil {
		next.Name = strings.TrimSpace(*req.Name)
	}
	if req.DefaultRegion != nil {
		next.DefaultRegion = strings.TrimSpace(*req.DefaultRegion)
	}
	if len(req.AllowedRegions) > 0 {
		next.AllowedRegions = req.AllowedRegions
	}
	if err := patchProviderCreds(&next, req); err != nil {
		return cur, err
	}
	return next, nil
}

func patchProviderCreds(next *contracts.CloudConnection, req contracts.UpdateCloudConnectionRequest) error {
	identityChanged := false
	if next.Provider == "AWS" {
		if req.ServiceAccount != nil || req.CredentialReference != nil {
			return sharederrors.NewValidationError("GCP credential fields cannot be set on an AWS connection")
		}
		if req.RoleARN != nil {
			next.RoleARN, identityChanged = *req.RoleARN, true
		}
		if req.ExternalIDReference != nil {
			next.ExternalIDReference, identityChanged = *req.ExternalIDReference, true
		}
	} else {
		if req.RoleARN != nil || req.ExternalIDReference != nil {
			return sharederrors.NewValidationError("AWS credential fields cannot be set on a GCP connection")
		}
		if req.ServiceAccount != nil {
			next.ServiceAccount, identityChanged = *req.ServiceAccount, true
		}
		if req.CredentialReference != nil {
			next.CredentialReference, identityChanged = *req.CredentialReference, true
		}
	}
	if identityChanged {
		next.Status = "PENDING_VALIDATION"
	}
	return nil
}

func ValidateCreateProject(req contracts.CreateProjectRequest) error {
	if len(strings.TrimSpace(req.Name)) < 3 || len(req.Name) > 64 {
		return sharederrors.NewValidationError("name must be between 3 and 64 characters")
	}
	if !iacSlugRe.MatchString(req.Slug) {
		return sharederrors.NewValidationError("slug must match ^[a-z0-9][a-z0-9-]{2,63}$")
	}
	if strings.TrimSpace(req.OwnerTeam) == "" {
		return sharederrors.NewValidationError("ownerTeam is required")
	}
	return nil
}

func ValidateCreateWorkspace(req contracts.CreateWorkspaceRequest) error {
	if !iacSlugRe.MatchString(req.Name) {
		return sharederrors.NewValidationError("workspace name must match ^[a-z0-9][a-z0-9-]{2,63}$")
	}
	hasTemplate := strings.TrimSpace(req.TemplateID) != "" && strings.TrimSpace(req.TemplateVersion) != ""
	hasRepo := strings.TrimSpace(req.RepositoryID) != ""
	if !hasTemplate && !hasRepo {
		return sharederrors.NewValidationError("workspace must specify either (templateId + templateVersion) or repositoryId")
	}
	if strings.TrimSpace(req.Region) == "" {
		return sharederrors.NewValidationError("region is required")
	}
	return nil
}

func ValidateCreateInfraTarget(appID string, req contracts.CreateInfraTargetRequest) error {
	if !iacAppIDRe.MatchString(strings.TrimSpace(appID)) {
		return sharederrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$")
	}
	switch req.TargetType {
	case "EKS_CLUSTER", "ECS_SERVICE", "EC2_INSTANCE", "GKE_CLUSTER", "CLOUD_RUN_SERVICE", "COMPUTE_INSTANCE":
		return nil
	default:
		return sharederrors.NewValidationError("targetType is invalid")
	}
}

func CheckPlanDecision(plan contracts.TerraformPlan, actorID string, approve bool) error {
	if plan.Status != "GENERATED" {
		return sharederrors.NewRuleViolationError("IAC_PLAN_ALREADY_DECIDED", "only a generated plan can be approved or rejected")
	}
	if approve && plan.RequestedBy == actorID {
		return sharederrors.NewRuleViolationError("IAC_SELF_APPROVAL", "the requester of a plan cannot approve it")
	}
	return nil
}

func CheckPlanApplicable(plan contracts.TerraformPlan) error {
	if plan.Status == "APPROVED" {
		return nil
	}
	if plan.Status != "GENERATED" {
		return sharederrors.NewRuleViolationError("IAC_PLAN_NOT_APPLICABLE", "a rejected or applied plan cannot be applied")
	}
	if plan.ApprovalRequired {
		return sharederrors.NewRuleViolationError("IAC_APPROVAL_REQUIRED", "plan must be approved before apply")
	}
	return nil
}
