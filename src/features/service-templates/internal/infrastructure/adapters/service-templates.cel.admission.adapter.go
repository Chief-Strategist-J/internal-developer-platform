/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CEL ADMISSION & GOLDEN PATH POLICY ADAPTER (T-2, P0-04)

 1. Role:
    - Implements ports.PolicyEvaluatorPort using src/infra/clients/admission.CELEvaluator
    and domain/rules.EvaluateGoldenPathCompliance at the enforced policy SHA.
 2. Invariants:
    - Fails closed if CEL evaluator initialization fails or any violation is detected.
    - Zero comments below the package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"context"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/domain/rules"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/admission"
	"internal-developer-platform/src/infra/observability/instrument"
)

type CELAdmissionPolicyAdapter struct {
	evaluator *admission.CELEvaluator
}

var _ ports.PolicyEvaluatorPort = (*CELAdmissionPolicyAdapter)(nil)

func NewCELAdmissionPolicyAdapter() (*CELAdmissionPolicyAdapter, error) {
	eval, err := admission.NewDefaultGovernmentCELEvaluator()
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return &CELAdmissionPolicyAdapter{evaluator: eval}, nil
}

func (a *CELAdmissionPolicyAdapter) EvaluateRendered(ctx context.Context, in ports.PolicyEvalInput) (ports.PolicyEvalResult, error) {
	return instrument.ClientSpanResult(ctx, "policy.service_templates.cel_evaluate", func(c context.Context) (ports.PolicyEvalResult, error) {
		if err := instrument.WrapRole(c, instrument.RoleSpanSpec{Feature: "service-templates", Role: "rules", Op: "golden_path", MinDepth: instrument.D3}, func(context.Context) error {
			return instrument.FromExternal(rules.EvaluateGoldenPathCompliance(in.Variant, in.Evidence))
		}); err != nil {
			return ports.PolicyEvalResult{Allowed: false, Summary: err.Error()}, instrument.FromExternal(err)
		}
		res, err := a.evaluator.Evaluate(c, buildAdmissionInput(in))
		if err != nil {
			return ports.PolicyEvalResult{}, instrument.FromExternal(err)
		}
		return mapAdmissionResult(res), nil
	}, attribute.String("tenant.id", in.TenantID), attribute.String("policy.sha", in.PolicySHA))
}

func buildAdmissionInput(in ports.PolicyEvalInput) admission.WorkloadAdmissionInput {
	podSec := "baseline"
	if in.Evidence.RunAsNonRoot && !in.Evidence.AllowPrivEscalation && in.Evidence.CapabilitiesDroppedAll {
		podSec = admission.PodSecurityLevelRestricted
	}
	labels := map[string]string{}
	if in.Evidence.HasGovernanceLabels {
		labels[admission.LabelRequestID] = in.RequestID
		labels[admission.LabelOwner] = in.OwnerGroup
		labels[admission.LabelCostCenter] = in.CostCenter
	}
	return admission.WorkloadAdmissionInput{
		Namespace: in.Namespace, WorkloadName: in.Service, Image: in.ImageRef,
		Replicas: 2, Privileged: in.Evidence.AllowPrivEscalation,
		PodSecurityLevel: podSec, DefaultDenyNetPol: in.Evidence.HasNetworkPolicyAllow,
		MeshInjection: !in.Evidence.HasEnvoyOrWasmFilter, Labels: labels,
	}
}

func mapAdmissionResult(res *admission.AdmissionEvaluationResult) ports.PolicyEvalResult {
	if res == nil {
		return ports.PolicyEvalResult{Allowed: false, Summary: "nil admission result"}
	}
	failing := make([]string, 0, len(res.Violations))
	for _, v := range res.Violations {
		failing = append(failing, v.PolicyID)
	}
	summary := "policy evaluation passed"
	if !res.Allowed {
		summary = "policy evaluation failed"
	}
	return ports.PolicyEvalResult{Allowed: res.Allowed, FailingRuleIDs: failing, Summary: summary}
}
