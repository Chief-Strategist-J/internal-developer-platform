/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY AS CODE INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports only PolicyAsCodeModule, BuildModule, and PolicyBridgeProvider.
    - Internal services, adapters, and ports stay behind internal/.
*/
package policyascode

import "context"

type ActiveWorkloadException struct {
	PublicID   string
	ApproverID string
}

type WorkloadAdmissionInput struct {
	TenantID     string
	Namespace    string
	WorkloadName string
	ResourceJSON string
}

type WorkloadAdmission struct {
	Allowed          bool
	DenialReason     string
	ExceptionApplied bool
}

type PolicyBridgeProvider interface {
	EvaluateWorkloadAdmission(ctx context.Context, in WorkloadAdmissionInput) (WorkloadAdmission, error)
	GetActiveExceptionForWorkload(ctx context.Context, tenantID string, namespace string, workloadName string) (*ActiveWorkloadException, error)
}

type TFPResourceInput struct {
	Address      string
	ResourceType string
	Action       string
	Attributes   map[string]string
}

type TFPPlanInput struct {
	PlanID      string
	WorkspaceID string
	TenantID    string
	Environment string
	Expired     bool
	Superseded  bool
	Resources   []TFPResourceInput
}

type TerraformPlanLookupBridge interface {
	GetTerraformPlan(ctx context.Context, tenantID, planID string) (TFPPlanInput, error)
}

type TFPEvaluationOutcomeItem struct {
	PolicyID        string
	PolicyName      string
	Severity        string
	LifecycleState  string
	Outcome         string
	Blocking        bool
	ResourceAddress string
	Message         string
}

type TFPEvaluationResult struct {
	Status  string
	Results []TFPEvaluationOutcomeItem
}

type TFPPolicyCheckBridgeProvider interface {
	CheckPlanPolicies(ctx context.Context, tenantID, planID string) (TFPEvaluationResult, error)
}

func NewModule(deps ModuleDeps) *PolicyAsCodeModule {
	return BuildModule(deps)
}
