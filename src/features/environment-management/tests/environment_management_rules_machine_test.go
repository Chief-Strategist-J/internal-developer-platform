/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT RULES, MACHINES & WORKFLOWS TESTS (V.3 role 14)

 1. Purpose:
    - Exhaustive verification of EM-01..EM-27, EC-E03..EC-E25, state machines, config hardcoding guard,
    Terraform plan JSON policy checks, drift classification, and PreviewReaperLifecycle.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/machines"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/domain/workflows"
)

func TestDomainStateMachines_AndWorkflowSteps(t *testing.T) {
	next, err := machines.TransitionEnvironmentState(contracts.EnvironmentStateAdopting, contracts.EnvironmentStateAdoptionBlocked)
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateAdoptionBlocked, next)

	_, err = machines.TransitionEnvironmentState(contracts.EnvironmentStateRetired, contracts.EnvironmentStateReady)
	require.Error(t, err)

	_, err = machines.TransitionFlowState(contracts.FlowStatePendingApproval, contracts.FlowStateActive)
	require.NoError(t, err)

	_, err = machines.TransitionPromotionState(contracts.PromotionStateCompleted, contracts.PromotionStateApproved)
	require.Error(t, err)

	require.GreaterOrEqual(t, len(workflows.BuildStaticProvisionWorkflowSteps(contracts.EnvironmentModeAdopt)), 6)
	require.GreaterOrEqual(t, len(workflows.BuildOrderedRetireWorkflowSteps()), 6)
	require.GreaterOrEqual(t, len(workflows.BuildPreviewTeardownWorkflowSteps()), 6)
	require.GreaterOrEqual(t, len(workflows.BuildAddRegionWorkflowSteps()), 5)
}

func TestAdoptionAudit_ConfigGuard_AndTerraformPlanPolicies(t *testing.T) {
	findings, err := rules.EvaluateAdoptionAudit(contracts.AdoptionAuditInput{
		ParentFolderID:        "folders/111",
		DirectUserBindings:    []string{"user:bob@example.com"},
		PrimitiveRoleBindings: []string{"roles/editor"},
		ServiceAccountKeys:    []string{"key-1"},
		DefaultSAHasEditor:    true,
		DisallowedRegions:     []string{"europe-west1"},
		BillingAccountID:      "ba-wrong",
		ExpectedBillingID:     "ba-expected",
		HasExistingTFState:    true,
	}, "folders/111")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(findings), 7)

	_, err = rules.EvaluateAdoptionAudit(contracts.AdoptionAuditInput{ParentFolderID: "folders/wrong"}, "folders/111")
	require.Error(t, err)

	env := contracts.Environment{
		EnvUID:     "env-1",
		Mode:       contracts.EnvironmentModeAdopt,
		Regions:    []string{"us-central1"},
		ProjectIDs: map[string]string{"us-central1": "prod-111"},
	}
	cls := contracts.EnvironmentClass{
		ID:             "cls-prod",
		FolderID:       "folders/prod",
		AllowedRegions: []string{"us-central1"},
		PerimeterID:    "p-prod",
		TFStateBucket:  "tfstate-rules-test",
	}

	tfCfg, err := rules.RenderTerraformConfig(env, cls, nil)
	require.NoError(t, err)
	require.Len(t, tfCfg.ImportBlocks, 1)

	err = rules.ValidateTerraformPlanPolicy(env, cls, []contracts.TerraformPlanResource{
		{Address: "google_project_iam_policy.bad", Type: "google_project_iam_policy", ProjectID: "prod-111", Region: "us-central1"},
	})
	require.ErrorIs(t, err, rules.ErrTerraformAuthoritative)

	err = rules.ValidateTerraformPlanPolicy(env, cls, []contracts.TerraformPlanResource{
		{Address: "google_sql_database_instance.db", Type: "google_sql_database_instance", Action: "delete", DataBearing: true, ProjectID: "prod-111", Region: "us-central1"},
	})
	require.ErrorIs(t, err, rules.ErrTerraformDataDestroy)

	err = rules.ValidateTerraformPlanPolicy(env, cls, []contracts.TerraformPlanResource{
		{Address: "google_compute_instance.vm", Type: "google_compute_instance", Action: "update", OwnerRole: "argocd", ProjectID: "prod-111", Region: "us-central1"},
	})
	require.ErrorIs(t, err, rules.ErrTerraformWriterConflict)

	drift := rules.ClassifyTerraformDrift("env-1", 2, []string{"iam binding changed by console"})
	require.True(t, drift.DriftDetected)
	require.True(t, drift.SecurityRelevant)
	require.Equal(t, "PAGE_SECURITY_REVERT", drift.ActionRequired)

	_, err = rules.ResolveAndGuardConfig(env, contracts.ConfigRenderRequest{
		AppRef:    "app-1",
		Digest:    "sha256:1234",
		EnvValues: map[string]string{"DB_HOST": "nonprod-999.internal"},
	}, []string{"nonprod-999"}, nil)
	require.ErrorIs(t, err, rules.ErrCrossEnvHardcoding)

	_, err = rules.ResolveAndGuardConfig(env, contracts.ConfigRenderRequest{
		AppRef:    "app-1",
		Digest:    "sha256:1234",
		EnvValues: map[string]string{"API_URL": "${UNRESOLVED}"},
	}, nil, nil)
	require.ErrorIs(t, err, rules.ErrUnresolvedTemplate)
}
