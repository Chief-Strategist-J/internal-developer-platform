/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE <-> POLICY AS CODE BRIDGES (X-03, I-04)

 1. Role:
    - Wires policyascode.TerraformPlanLookupBridge to infrastructureascode.TerraformPlanBridgeProvider
    and infrastructureascode.TFPolicyCheckBridge to policyascode.TFPPolicyCheckBridgeProvider.
 2. Invariants:
    - Fail-closed when providers are nil, disabled, or caller budget is insufficient.
    - Functions <= 30 non-blank lines, <= 5 parameters, zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	policyascode "internal-developer-platform/src/features/policy-as-code"
)

type PolicyTerraformPlanBridge struct {
	provider   infrastructureascode.TerraformPlanBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewPolicyTerraformPlanBridge(provider infrastructureascode.TerraformPlanBridgeProvider, hopTimeout time.Duration) *PolicyTerraformPlanBridge {
	return &PolicyTerraformPlanBridge{provider: provider, hopTimeout: hopTimeout}
}

func (b *PolicyTerraformPlanBridge) GetTerraformPlan(ctx context.Context, tenantID, planID string) (policyascode.TFPPlanInput, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.policy_iac.get_plan", integrationID: "policy-as-code-iac-plan", operation: "get_plan",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: b.provider == nil, providerName: "infrastructure as code",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("plan.id", planID)},
	}
	return runBridgeCall(ctx, spec, policyascode.TFPPlanInput{}, func(callCtx context.Context) (policyascode.TFPPlanInput, error) {
		sum, err := b.provider.GetPlanForPolicyCheck(callCtx, tenantID, planID)
		if err != nil {
			return policyascode.TFPPlanInput{}, err
		}
		return mapPlanSummaryToTFPInput(sum), nil
	})
}

func mapPlanSummaryToTFPInput(sum infrastructureascode.PlanBridgeSummary) policyascode.TFPPlanInput {
	res := make([]policyascode.TFPResourceInput, 0, len(sum.Changes))
	for _, ch := range sum.Changes {
		res = append(res, policyascode.TFPResourceInput{
			Address: ch.Address, ResourceType: ch.ResourceType, Action: ch.Action, Attributes: ch.Attributes,
		})
	}
	return policyascode.TFPPlanInput{
		PlanID: sum.PlanID, WorkspaceID: sum.WorkspaceID, TenantID: sum.TenantID,
		Environment: sum.Environment, Expired: sum.Expired, Superseded: sum.Superseded, Resources: res,
	}
}

type IaCPolicyCheckBridge struct {
	provider   policyascode.TFPPolicyCheckBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewIaCPolicyCheckBridge(provider policyascode.TFPPolicyCheckBridgeProvider, hopTimeout time.Duration) *IaCPolicyCheckBridge {
	return &IaCPolicyCheckBridge{provider: provider, hopTimeout: hopTimeout}
}

func (b *IaCPolicyCheckBridge) CheckPlanPolicies(ctx context.Context, tenantID, planID string) (string, []any, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.iac_policy.check_plan", integrationID: "iac-policy-as-code-check", operation: "check_plan_policies",
		hopTimeout: b.hopTimeout, disabled: &b.disabled, providerNil: b.provider == nil, providerName: "policy as code",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("plan.id", planID)},
	}
	res, err := runBridgeCall(ctx, spec, policyascode.TFPEvaluationResult{}, func(callCtx context.Context) (policyascode.TFPEvaluationResult, error) {
		return b.provider.CheckPlanPolicies(callCtx, tenantID, planID)
	})
	if err != nil {
		return "", nil, err
	}
	findings := make([]any, 0, len(res.Results))
	for _, item := range res.Results {
		findings = append(findings, item)
	}
	return res.Status, findings, nil
}
