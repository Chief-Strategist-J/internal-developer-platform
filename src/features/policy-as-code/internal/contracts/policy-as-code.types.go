/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE DOMAIN TYPES (AP-72, V.3 role 04)

 1. Role:
    - Holds Terraform plan policy evaluation domain types (TFP enforcement point)
    matching policy-check-result.json exactly.
 2. Invariants:
    - Pure domain contracts only: zero HTTP, SQL, or infra imports (DM-11, G-11).
    - Zero inline comments below this header.
*/
package contracts

import (
	"time"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

const EnforcementPointTFP EnforcementPoint = "TFP"

func NewPlanSupersededError() error {
	return &sharedErrors.ApplicationError{StatusCode: 409, CanonicalCode: "IAC_PLAN_SUPERSEDED", Message: "terraform plan has been superseded"}
}

func NewPlanExpiredError() error {
	return &sharedErrors.ApplicationError{StatusCode: 410, CanonicalCode: "IAC_PLAN_EXPIRED", Message: "terraform plan has expired"}
}

type TerraformPlanResourceInput struct {
	Address      string
	ResourceType string
	Action       string
	Attributes   map[string]string
}

type TerraformPlanInput struct {
	PlanID      string
	WorkspaceID string
	TenantID    string
	Environment string
	Expired     bool
	Superseded  bool
	Resources   []TerraformPlanResourceInput
}

type PolicyCheckResultItem struct {
	PolicyID        string `json:"policyId"`
	PolicyName      string `json:"policyName"`
	PolicyVersion   int64  `json:"policyVersion"`
	LifecycleState  string `json:"lifecycleState"`
	Severity        string `json:"severity"`
	Outcome         string `json:"outcome"`
	Blocking        bool   `json:"blocking"`
	ResourceAddress string `json:"resourceAddress,omitempty"`
	Message         string `json:"message"`
}

type PolicyCheckResult struct {
	TenantID    string                  `json:"tenantId"`
	PlanID      string                  `json:"planId"`
	Status      string                  `json:"status"`
	EvaluatedAt time.Time               `json:"evaluatedAt"`
	Results     []PolicyCheckResultItem `json:"results"`
}

const (
	SpanHandlerCheckTerraformPlan = "policy.handler.check_terraform_plan"
	SpanServiceGetActiveException = "policy.service.get_active_exception_for_workload"
	SpanRulesCELExpression        = "policy.rules.cel_rule_expression"
	SpanRulesExceptionEligibility = "policy.rules.exception_eligibility"
	SpanRulesTFPPlanID            = "policy.rules.tfp_plan_id"
	SpanRulesTFPEvaluation        = "policy.rules.tfp_evaluation"
	SpanMachineTransition         = "policy.machine.transition"
	SpanWorkflowAdmission         = "policy.workflow.admission_evaluation"
	SpanWorkflowAuditScan         = "policy.workflow.audit_scan"
	SpanPortTerraformPlan         = "policy.port.terraform_plan"
	SpanOutboxAppend              = "policy.outbox.append"
	EventValidationResult         = "validation.result"
	EventRuleDecision             = "rule.decision"
	EventStateTransition          = "state.transition"
	EventWorkflowStep             = "workflow.step"
	EventErrorRecovered           = "error.recovered"
	EventOutboxAppended           = "outbox.appended"
)
