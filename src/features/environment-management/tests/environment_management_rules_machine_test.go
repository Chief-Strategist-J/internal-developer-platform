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
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/machines"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/domain/workflows"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/environment-management/internal/service"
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

func TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock(t *testing.T) {
	sfx := testSuffix(t)
	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	settings := contracts.DefaultRegistrySettings()
	settings.PromoSoakSeconds = 300
	settings.PerimeterSoakSeconds = 0
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, settings)

	ttl := int64(1800)
	cls, err := regSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID:                     "cls-np" + sfx,
		Name:                   "nonprod" + sfx,
		FolderID:               "folders/1",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "p-np",
		TFStateBucket:          "tfstate-machine-test",
		TTLMaxSeconds:          &ttl,
		GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev" + sfx, Name: "dev" + sfx, ClassRef: cls.ID})
	require.NoError(t, err)
	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-stg" + sfx, Name: "staging" + sfx, ClassRef: cls.ID, PromotionFrom: []string{"dev" + sfx}})
	require.NoError(t, err)

	devEnv, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "app-1", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	stgEnv, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "app-1", TypeRef: "typ-stg" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)

	_, err = regSvc.CreatePromotion(ctx, stgEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:0123456789abcdef", PlanHash: "ph-1", Requester: "dev@ex.com", FreezeActive: true,
	})
	require.ErrorIs(t, err, rules.ErrPromotionFreeze)

	promo, err := regSvc.CreatePromotion(ctx, stgEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:0123456789abcdef", PlanHash: "ph-1", Requester: "dev@ex.com",
		FreezeActive: true, Emergency: true, IncidentLink: "INC-999", BreakGlassApprovers: []string{"bg1@ex.com", "bg2@ex.com"},
	})
	require.NoError(t, err)
	require.True(t, promo.Emergency)

	repOK, err := regSvc.VerifyEnvironmentPosture(ctx, stgEnv.EnvUID, nil)
	require.NoError(t, err)
	require.True(t, repOK.Passed)

	cp.PostureOverride = &contracts.PostureCheckInput{ProjectExists: true, BillingLinked: true, HasExternalIPs: true}
	rep, err := regSvc.VerifyEnvironmentPosture(ctx, stgEnv.EnvUID, nil)
	require.NoError(t, err)
	require.False(t, rep.Passed)

	adoptedBlocked, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef:          "t-1" + sfx,
		AppRef:             "app-2",
		TypeRef:            "typ-dev" + sfx,
		Mode:               contracts.EnvironmentModeAdopt,
		Regions:            []string{"us-central1"},
		ExistingProjectIDs: map[string]string{"us-central1": "legacy-proj-1" + sfx},
		AdoptionAudit: &contracts.AdoptionAuditInput{
			ParentFolderID:     "folders/1",
			DirectUserBindings: []string{"user:alice@ex.com"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateAdoptionBlocked, adoptedBlocked.State)
	require.NotEmpty(t, adoptedBlocked.AuditFindings)

	flow, err := regSvc.CreateFlow(ctx, contracts.CreateFlowRequest{
		SourceEnv: devEnv.EnvUID, TargetEnv: stgEnv.EnvUID, Kind: contracts.FlowKindSharedService,
		Services: []string{"storage.googleapis.com"}, Methods: []string{"Get"}, Identities: []string{"sa@proj"},
		Direction: "egress", TTLSeconds: 300,
	})
	require.NoError(t, err)
	approvedFlow, err := regSvc.ApproveFlow(ctx, flow.ID, contracts.ApproveFlowRequest{Approver: "sec@ex.com"})
	require.NoError(t, err)
	require.Len(t, approvedFlow.RenderedControls, 3)

	renderedCfg, err := regSvc.RenderEnvironmentConfig(ctx, devEnv.EnvUID, contracts.ConfigRenderRequest{
		AppRef: "app-1", Digest: "sha256:0123", EnvValues: map[string]string{"TARGET": stgEnv.ProjectIDs["us-central1"]},
	})
	require.NoError(t, err)
	require.NotEmpty(t, renderedCfg.SecretRefs["secret_store_path"])

	revokedFlow, err := regSvc.RevokeFlow(ctx, flow.ID)
	require.NoError(t, err)
	require.Empty(t, revokedFlow.RenderedControls)

	_, err = regSvc.RenderEnvironmentConfig(ctx, devEnv.EnvUID, contracts.ConfigRenderRequest{
		AppRef: "app-1", Digest: "sha256:0123", EnvValues: map[string]string{"TARGET": stgEnv.ProjectIDs["us-central1"]},
	})
	require.ErrorIs(t, err, rules.ErrCrossEnvHardcoding)

	require.NoError(t, regRepo.SavePreview(ctx, contracts.EphemeralPreview{
		ID: "prv-td" + sfx, TenantRef: "t-1" + sfx, AppRef: "app-1", PRRef: "pr-99",
		EnvUID: devEnv.EnvUID, TTLSeconds: 600, ReapAt: time.Now().UTC().Add(time.Hour),
		State: contracts.EnvironmentStateTearingDown,
	}))
	_, err = regSvc.CreatePreview(ctx, contracts.CreatePreviewRequest{
		TenantRef: "t-1" + sfx, AppRef: "app-1", PRRef: "pr-99", TypeRef: "typ-dev" + sfx, TTLSeconds: 600,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "teardown in progress")

	lc := lifecycle.NewPreviewReaperLifecycle(regSvc, 50*time.Millisecond)
	require.Equal(t, "preview-reaper", lc.Name())
	lc.SetDriftInterval(time.Minute)
	require.NoError(t, lc.Start(ctx))
	require.True(t, lc.Ready())
	require.NoError(t, lc.Stop(ctx))
	require.False(t, lc.Ready())
}
