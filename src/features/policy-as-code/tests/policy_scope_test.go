package tests

import (
	"context"
	"testing"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/policy-as-code/internal/service"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTFPScopeFilters(t *testing.T) {
	policy := createTestPolicy(TestTenantA, TestPolicyID1, TestPublicID1, TestExternalID1, contracts.LifecycleDeny)
	policy.RuleExpression = "encrypt"
	policy.AppliesToTiers = []string{"PROD"}
	policy.AppliesToProviders = []string{"AWS"}
	assert.Error(t, policy.Validate(), "a filter on a non-TFP policy would be ignored")
	policy.EnforcementPoint = contracts.EnforcementPointTFP
	require.NoError(t, policy.Validate())

	plan := contracts.TerraformPlanInput{Environment: "dev", Resources: []contracts.TerraformPlanResourceInput{
		{Address: "google_disk.a", ResourceType: "google_compute_disk", Attributes: map[string]string{"encrypted": "false"}},
	}}
	items, _ := rules.EvaluateTFPPolicies(plan, []contracts.PolicyRecord{policy})
	assert.Empty(t, items, "another tier")
	for _, environment := range []string{"prod", "production"} {
		plan.Environment = environment
		_, status := rules.EvaluateTFPPolicies(plan, []contracts.PolicyRecord{policy})
		assert.Equal(t, "PASSED", status, "another cloud")
	}
	plan.Resources[0].ResourceType = "aws_ebs_volume"
	_, status := rules.EvaluateTFPPolicies(plan, []contracts.PolicyRecord{policy})
	assert.Equal(t, "FAILED", status)

	policy.AppliesToProviders = []string{"AWS", "AWS"}
	assert.Error(t, policy.Validate())
}

func TestPostgresPolicyScopeSurvivesCreateAndUpdate(t *testing.T) {
	ctx := context.Background()
	svc := service.NewPolicyAsCodeService(adapters.NewPostgresPolicyRepositoryAdapter(openDatabase(t)))
	tenant, id := uniqueName("tenant-scope"), uuid.NewString()
	policy := createTestPolicy(tenant, id, uniqueName("pol"), uniqueName("ext"), contracts.LifecycleDraft)
	policy.EnforcementPoint = contracts.EnforcementPointTFP
	policy.AppliesToTiers = []string{"PROD"}
	created, err := svc.CreatePolicy(ctx, policy)
	require.NoError(t, err)
	id = created.ID

	stored, err := svc.GetPolicy(ctx, tenant, id)
	require.NoError(t, err)
	assert.Equal(t, []string{"PROD"}, stored.AppliesToTiers)

	providers := []string{"GCP"}
	updated, err := svc.UpdatePolicy(ctx, tenant, id, int64(stored.Version), service.PolicyPatch{AppliesToProviders: &providers})
	require.NoError(t, err)
	assert.Equal(t, providers, updated.AppliesToProviders)
	assert.Equal(t, []string{"PROD"}, updated.AppliesToTiers)

	_, err = svc.UpdatePolicy(ctx, tenant, id, int64(stored.Version), service.PolicyPatch{AppliesToProviders: &providers})
	assert.Error(t, err, "a stale version is refused")
}
