/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY ADMISSION EVALUATION WORKFLOW

1. Architecture Role:
  - Step 05 Domain Workflow: Executes multi-stage admission evaluation against active policies (§3 in overview.md).
  - Execution Sequence:
  - Stage 1 (Namespace & Identity Exemption): Rejects unauthorized tenant attempts to deploy into platform namespaces.
  - Stage 2 (Exception Lookup): Matches against active, unexpired exception grants. Non-exceptable rules bypass exception check.
  - Stage 3 (Enforcement Dispatch): Evaluates lifecycle ring behaviour (DENY rejects; WARN admits with warning; AUDIT admits with audit metric).

2. Invariant & Performance Adherence:
  - Rule 07 (Loops L2, L9, L25): Single-pass O(M) exception index build followed by linear O(N) evaluation loop.
    Exception invariant: at iteration i, activeExceptions contains all unexpired active grants from input.Exceptions[0..i-1].
    Policy invariant: at iteration j, verdict contains all verified violations from input.Policies[0..j-1].
  - Rule 04 (Performance P75, P76): Pre-allocates map and slice capacities based on input sizes to eliminate reallocation churn.
  - Rule 06 (Conditions C8, C11, C46): Guard clauses first, parenthesized compound conditions, fail-closed default for DENY violations.
  - Zero inline comments inside method bodies; pure deterministic domain workflow.
*/
package workflows

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
)

type AdmissionEvaluationInput struct {
	TenantID     string
	Namespace    string
	WorkloadID   string
	CallerRole   string
	ResourceJSON string
	Policies     []contracts.PolicyRecord
	Exceptions   []contracts.PolicyExceptionRecord
	Timestamp    time.Time
}

type PolicyViolation struct {
	PolicyID      string                     `json:"policyId"`
	ExternalID    string                     `json:"externalId"`
	Severity      contracts.PolicySeverity   `json:"severity"`
	Enforcement   contracts.EnforcementPoint `json:"enforcement"`
	Message       string                     `json:"message"`
	DetectionPair string                     `json:"detectionPair"`
}

type AdmissionVerdict struct {
	Allowed            bool              `json:"allowed"`
	DenialReason       string            `json:"denialReason,omitempty"`
	Violations         []PolicyViolation `json:"violations"`
	Warnings           []string          `json:"warnings"`
	AuditViolations    []PolicyViolation `json:"auditViolations"`
	AppliedExceptions  []string          `json:"appliedExceptions"`
	EvaluatedRuleCount int               `json:"evaluatedRuleCount"`
}

var platformNamespaces = map[string]bool{
	"kube-system":       true,
	"gatekeeper-system": true,
	"istio-system":      true,
	"argocd":            true,
}

func ExecuteAdmissionEvaluation(input AdmissionEvaluationInput) AdmissionVerdict {
	verdict := AdmissionVerdict{
		Allowed:           true,
		Violations:        make([]PolicyViolation, 0, len(input.Policies)),
		Warnings:          make([]string, 0, len(input.Policies)),
		AuditViolations:   make([]PolicyViolation, 0, len(input.Policies)),
		AppliedExceptions: make([]string, 0, len(input.Exceptions)),
	}

	if isProtectedNamespaceBlocked(input) {
		verdict.Allowed = false
		verdict.DenialReason = fmt.Sprintf("unauthorized tenant attempt to target protected platform namespace: %s", input.Namespace)
		return verdict
	}

	activeExceptions := buildActiveExceptionSet(input.Exceptions, input.Timestamp)
	for _, policy := range input.Policies {
		evaluatePolicyForAdmission(&verdict, policy, input, activeExceptions)
	}

	if (!verdict.Allowed) && (len(verdict.Violations) > 0) {
		verdict.DenialReason = verdict.Violations[0].Message
	}
	return verdict
}

func isProtectedNamespaceBlocked(input AdmissionEvaluationInput) bool {
	cleanNamespace := strings.ToLower(strings.TrimSpace(input.Namespace))
	return platformNamespaces[cleanNamespace] && !strings.EqualFold(input.CallerRole, "PlatformAdmin")
}

func evaluatePolicyForAdmission(verdict *AdmissionVerdict, policy contracts.PolicyRecord, input AdmissionEvaluationInput, activeExceptions map[string]bool) {
	if !isEvaluableAdmissionPolicy(policy.LifecycleState) {
		return
	}
	verdict.EvaluatedRuleCount++
	if hasActiveWorkloadException(policy, input.WorkloadID, activeExceptions) {
		verdict.AppliedExceptions = append(verdict.AppliedExceptions, policy.ExternalID)
		return
	}
	if policy.LifecycleState == contracts.LifecycleDeny && !isSupportedRuleExpression(policy.RuleExpression) {
		applyAdmissionViolation(verdict, policy)
		return
	}
	if !evaluateManifestViolation(policy.RuleExpression, input.ResourceJSON) {
		return
	}
	applyAdmissionViolation(verdict, policy)
}

func isEvaluableAdmissionPolicy(state contracts.PolicyLifecycleState) bool {
	return (state != contracts.LifecycleDraft) &&
		(state != contracts.LifecycleCIOnly) &&
		(state != contracts.LifecycleRolledBack) &&
		(state != contracts.LifecycleRetired)
}

func applyAdmissionViolation(verdict *AdmissionVerdict, policy contracts.PolicyRecord) {
	violation := PolicyViolation{
		PolicyID:      policy.ID,
		ExternalID:    policy.ExternalID,
		Severity:      policy.Severity,
		Enforcement:   policy.EnforcementPoint,
		Message:       fmt.Sprintf("policy %s violation: %s", policy.ExternalID, policy.Description),
		DetectionPair: policy.DetectionPair,
	}
	switch policy.LifecycleState {
	case contracts.LifecycleDeny:
		verdict.Violations = append(verdict.Violations, violation)
		verdict.Allowed = false
	case contracts.LifecycleWarn:
		verdict.Violations = append(verdict.Violations, violation)
		verdict.Warnings = append(verdict.Warnings, violation.Message)
	case contracts.LifecycleAudit:
		verdict.Violations = append(verdict.Violations, violation)
		verdict.AuditViolations = append(verdict.AuditViolations, violation)
	}
}

// The markers the evaluators below understand; a DENY rule with none of them cannot be checked, so it blocks.
var supportedRuleMarkers = []string{
	"privileged == false", "runAsNonRoot == true", "allowPrivilegeEscalation == false", "readOnlyRootFilesystem == true",
	"hostNetwork == false", "hostPath == false", "capabilities.drop", "seccompProfile", "imagePullPolicy",
	"approved_registries", "labels.owner", "mTLS == STRICT", "cluster_scoped == false",
}

func isSupportedRuleExpression(expr string) bool {
	return slices.ContainsFunc(supportedRuleMarkers, func(marker string) bool { return strings.Contains(expr, marker) })
}

func evaluateManifestViolation(ruleExpression, resourceJSON string) bool {
	if evaluatePodSecurityViolation(ruleExpression, resourceJSON) {
		return true
	}
	return evaluatePlatformGovernanceViolation(ruleExpression, resourceJSON)
}

func evaluatePodSecurityViolation(ruleExpression, resourceJSON string) bool {
	if strings.Contains(ruleExpression, "privileged == false") && strings.Contains(resourceJSON, `"privileged":true`) {
		return true
	}
	if strings.Contains(ruleExpression, "runAsNonRoot == true") && strings.Contains(resourceJSON, `"runAsNonRoot":false`) {
		return true
	}
	if strings.Contains(ruleExpression, "allowPrivilegeEscalation == false") && strings.Contains(resourceJSON, `"allowPrivilegeEscalation":true`) {
		return true
	}
	if strings.Contains(ruleExpression, "readOnlyRootFilesystem == true") && strings.Contains(resourceJSON, `"readOnlyRootFilesystem":false`) {
		return true
	}
	if strings.Contains(ruleExpression, "hostNetwork == false") && (strings.Contains(resourceJSON, `"hostNetwork":true`) || strings.Contains(resourceJSON, `"hostPID":true`) || strings.Contains(resourceJSON, `"hostIPC":true`)) {
		return true
	}
	if strings.Contains(ruleExpression, "hostPath == false") && strings.Contains(resourceJSON, `"hostPath"`) {
		return true
	}
	if strings.Contains(ruleExpression, "capabilities.drop") && !strings.Contains(resourceJSON, `"drop":["ALL"]`) && strings.Contains(resourceJSON, `"capabilities"`) {
		return true
	}
	if strings.Contains(ruleExpression, "seccompProfile") && strings.Contains(resourceJSON, `"type":"Unconfined"`) {
		return true
	}
	return false
}

func evaluatePlatformGovernanceViolation(ruleExpression, resourceJSON string) bool {
	if strings.Contains(ruleExpression, "imagePullPolicy") && strings.Contains(resourceJSON, `"imagePullPolicy":""`) {
		return true
	}
	if strings.Contains(ruleExpression, "approved_registries") && !strings.Contains(resourceJSON, "gcr.io") && !strings.Contains(resourceJSON, "pkg.dev") && strings.Contains(resourceJSON, `"image"`) {
		return true
	}
	if strings.Contains(ruleExpression, "labels.owner") && !strings.Contains(resourceJSON, `"owner"`) && !strings.Contains(resourceJSON, `"platform.gov/owner"`) {
		return true
	}
	if strings.Contains(ruleExpression, "mTLS == STRICT") && strings.Contains(resourceJSON, `"mtls":"PERMISSIVE"`) {
		return true
	}
	if strings.Contains(ruleExpression, "cluster_scoped == false") && (strings.Contains(resourceJSON, `"ClusterRole"`) || strings.Contains(resourceJSON, `"ClusterRoleBinding"`) || strings.Contains(resourceJSON, `"CustomResourceDefinition"`)) {
		return true
	}
	return false
}
