/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT SCHEMA VALIDATION (V.3 role 03)

 1. Role:
    - Anti-corruption validation for project onboarding, environment class, environment type,
      environment creation, preview, flow, promotion, and PAM access commands.
 2. Invariants:
    - Zero inline comments below this header; functions <= 30 lines.
*/
package contracts

import (
	"strings"

	"internal-developer-platform/src/shared/errors"
)

func ValidateInitializeProjectCommand(cmd InitializeProjectCommand) error {
	if strings.TrimSpace(cmd.TenantID) == "" {
		return errors.NewValidationError("tenantId is required")
	}
	if strings.TrimSpace(cmd.GCPProjectID) == "" {
		return errors.NewValidationError("gcpProjectId is required")
	}
	switch cmd.Mode {
	case OnboardingModeCreateNew:
		if strings.TrimSpace(cmd.ParentResource) == "" {
			return errors.NewValidationError("parentResource (folders/<id> or organizations/<id>) is required for CREATE_NEW")
		}
		if strings.TrimSpace(cmd.BillingAccountID) == "" {
			return errors.NewValidationError("billingAccountId is required for CREATE_NEW")
		}
	case OnboardingModeAttachExisting:
	default:
		return errors.NewValidationError("mode must be CREATE_NEW or ATTACH_EXISTING")
	}
	return nil
}

func ValidateUpsertEnvClass(c EnvironmentClass) error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.NewValidationError("environment class name is required")
	}
	if strings.TrimSpace(c.FolderID) == "" {
		return errors.NewValidationError("folder_id is required")
	}
	if len(c.AllowedRegions) == 0 {
		return errors.NewValidationError("allowed_regions must not be empty")
	}
	if strings.TrimSpace(c.PerimeterID) == "" {
		return errors.NewValidationError("perimeter_id is required")
	}
	return nil
}

func ValidateUpsertEnvType(t EnvironmentType) error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.NewValidationError("environment type name is required")
	}
	if strings.TrimSpace(t.ClassRef) == "" {
		return errors.NewValidationError("class_ref is required")
	}
	return nil
}

func ValidateCreateEnvironmentRequest(req CreateEnvironmentRequest) error {
	if strings.TrimSpace(req.TenantRef) == "" {
		return errors.NewValidationError("tenant_ref is required")
	}
	if strings.TrimSpace(req.AppRef) == "" {
		return errors.NewValidationError("app_ref is required")
	}
	if strings.TrimSpace(req.TypeRef) == "" {
		return errors.NewValidationError("type_ref is required")
	}
	if req.Mode != EnvironmentModeCreate && req.Mode != EnvironmentModeAdopt {
		return errors.NewValidationError("mode must be create or adopt")
	}
	if len(req.Regions) == 0 {
		return errors.NewValidationError("regions must not be empty")
	}
	return nil
}

func ValidateCreatePreviewRequest(req CreatePreviewRequest) error {
	if strings.TrimSpace(req.TenantRef) == "" || strings.TrimSpace(req.AppRef) == "" || strings.TrimSpace(req.PRRef) == "" {
		return errors.NewValidationError("tenant_ref, app_ref, and pr_ref are required")
	}
	if strings.TrimSpace(req.TypeRef) == "" {
		return errors.NewValidationError("type_ref is required")
	}
	if req.TTLSeconds <= 0 {
		return errors.NewValidationError("ttl_seconds must be positive")
	}
	return nil
}

func ValidateCreateFlowRequest(req CreateFlowRequest) error {
	if strings.TrimSpace(req.SourceEnv) == "" || strings.TrimSpace(req.TargetEnv) == "" {
		return errors.NewValidationError("source_env and target_env are required")
	}
	if req.SourceEnv == req.TargetEnv {
		return errors.NewValidationError("source_env and target_env must differ")
	}
	if strings.TrimSpace(req.Direction) == "" {
		return errors.NewValidationError("direction is required")
	}
	return nil
}

func ValidateCreatePromotionRequest(req CreatePromotionRequest) error {
	if strings.TrimSpace(req.SourceEnv) == "" || strings.TrimSpace(req.Digest) == "" {
		return errors.NewValidationError("source_env and digest are required")
	}
	if strings.TrimSpace(req.PlanHash) == "" || strings.TrimSpace(req.Requester) == "" {
		return errors.NewValidationError("plan_hash and requester are required")
	}
	return nil
}

func ValidateCreateAccessRequest(req CreateAccessRequest) error {
	if strings.TrimSpace(req.Requester) == "" || strings.TrimSpace(req.Role) == "" || strings.TrimSpace(req.Justification) == "" {
		return errors.NewValidationError("requester, role, and justification are required")
	}
	return nil
}

func ValidateBootstrapGCPRequest(req BootstrapGCPRequest) error {
	if strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.RuntimeSA) == "" {
		return errors.NewValidationError("project_id and runtime_sa are required")
	}
	if !strings.Contains(req.RuntimeSA, "@") {
		return errors.NewValidationError("runtime_sa must be a full GCP service account email")
	}
	tgt := strings.TrimSpace(req.TargetFolderOrOrg)
	if !strings.HasPrefix(tgt, "folders/") && !strings.HasPrefix(tgt, "organizations/") {
		return errors.NewValidationError("target_folder_or_org must start with folders/ or organizations/")
	}
	topo := strings.ToLower(strings.TrimSpace(req.Topology))
	if topo != "" && topo != "dual" && topo != "nine_role" {
		return errors.NewValidationError("topology must be 'dual' or 'nine_role'")
	}
	return nil
}
