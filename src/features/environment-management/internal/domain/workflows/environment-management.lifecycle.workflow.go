/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT LIFECYCLE WORKFLOWS (V.3 role 09)

 1. Role:
    - Pure step definitions for multi-step provisioning/adoption, ordered retirement,
      ephemeral preview teardown, and add-region sagas with explicit compensations.
 2. Invariants:
    - Pure definitions only (no goroutines, no timers, no I/O); zero inline comments below header.
*/
package workflows

import "internal-developer-platform/src/features/environment-management/internal/contracts"

type Step struct {
	ID               string
	Name             string
	CompensationStep string
}

func BuildStaticProvisionWorkflowSteps(mode contracts.EnvironmentMode) []Step {
	if mode == contracts.EnvironmentModeAdopt {
		return []Step{
			{ID: "validate", Name: "validate_registry_and_quota"},
			{ID: "quarantine", Name: "apply_quarantine_deny_and_dryrun_perimeter", CompensationStep: "remove_quarantine"},
			{ID: "audit", Name: "audit_existing_iam_and_resources"},
			{ID: "terraform_generate", Name: "generate_tf_json_with_import_blocks"},
			{ID: "terraform_plan", Name: "run_plan_and_policy_checks"},
			{ID: "terraform_apply", Name: "apply_approved_plan"},
			{ID: "verify", Name: "posture_verification"},
		}
	}
	return []Step{
		{ID: "validate", Name: "validate_registry_and_quota"},
		{ID: "ledger_intent", Name: "record_idempotent_intent"},
		{ID: "terraform_generate", Name: "generate_tf_json_for_env_stack"},
		{ID: "terraform_plan", Name: "run_plan_and_policy_checks"},
		{ID: "terraform_apply", Name: "apply_approved_plan", CompensationStep: "retire_failed_env"},
		{ID: "verify", Name: "posture_verification"},
	}
}

func BuildOrderedRetireWorkflowSteps() []Step {
	return []Step{
		{ID: "dns", Name: "remove_dns_records"},
		{ID: "traffic", Name: "drain_ingress_and_mesh_traffic"},
		{ID: "workloads", Name: "delete_cluster_workloads_and_namespaces"},
		{ID: "retention", Name: "enforce_data_retention_decision"},
		{ID: "identities", Name: "revoke_per_env_service_accounts_and_wif"},
		{ID: "project_shutdown", Name: "request_project_deletion_30d_window"},
		{ID: "retire_id", Name: "record_project_id_permanently_retired"},
	}
}

func BuildPreviewTeardownWorkflowSteps() []Step {
	return []Step{
		{ID: "tearing_down", Name: "mark_tearing_down_fence"},
		{ID: "dns", Name: "remove_preview_dns_first"},
		{ID: "ingress_iap", Name: "remove_ingress_and_iap_entry"},
		{ID: "argocd_ns", Name: "delete_argocd_application_and_namespace"},
		{ID: "preview_cloud", Name: "delete_ephemeral_cloud_resources"},
		{ID: "revoke_id", Name: "revoke_preview_identity_bindings"},
		{ID: "release_quota", Name: "release_quota_and_mark_retired"},
	}
}

func BuildAddRegionWorkflowSteps() []Step {
	return []Step{
		{ID: "region_allow", Name: "verify_region_in_class_allowed_regions"},
		{ID: "data_class", Name: "verify_data_class_residency_for_region"},
		{ID: "regional_keys", Name: "ensure_regional_kms_keys_exist"},
		{ID: "shared_vpc", Name: "allocate_subnet_and_attach_shared_vpc"},
		{ID: "mesh_mtls", Name: "configure_cross_region_mesh_strict_mtls"},
		{ID: "cluster_verify", Name: "create_regional_cluster_and_verify_posture"},
	}
}
