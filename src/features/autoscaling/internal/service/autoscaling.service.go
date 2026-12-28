/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOSCALING SERVICE (V.3 role 06)

1. Purpose:
   - Stateless orchestrator implementing AutoscalingServicePort: opens a service span, annotates it with the
     bounded plan context, strict-parses the input, runs the pure guardrail rules and returns the evaluation.
   - Explains itself in the trace (VIII.2): the span carries autoscaling.allowed, the violation count, the
     violated invariants and codes, and one "invariant.violated" event per violation; a rejected input
     carries autoscaling.validation.rejected and the reason. Schema and rules get D2 wrapper spans here;
     pure code itself never opens spans.
2. Invariants:
   - Holds no mutable state; performs no IO beyond span recording.
   - Malformed input is a validation error; a rule violation is a normal, successful Evaluation.
   - Span attributes are bounded in cardinality and never carry personal data or workload names.
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"sort"
	"strings"

	"internal-developer-platform/src/features/autoscaling/internal/contracts"
	"internal-developer-platform/src/features/autoscaling/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"

	"go.opentelemetry.io/otel/attribute"
)

type AutoscalingService struct{}

func NewAutoscalingService() *AutoscalingService {
	return &AutoscalingService{}
}

func (s *AutoscalingService) EvaluatePlan(ctx context.Context, input contracts.EvaluatePlanInput) (contracts.Evaluation, error) {
	return instrument.SpanResult(ctx, "autoscaling.service.evaluate_plan",
		func(ctx context.Context) (contracts.Evaluation, error) {
			observability.AnnotateSpan(ctx, mapPlanToAttributes(input)...)
			if err := ctx.Err(); err != nil {
				return contracts.Evaluation{}, instrument.FromExternal(err)
			}
			if err := validatePlan(ctx, input); err != nil {
				observability.RecordError(observability.CurrentSpan(ctx), err)
				observability.AnnotateSpan(ctx,
					attribute.Bool("autoscaling.validation.rejected", true),
					attribute.String("autoscaling.validation.reason", err.Error()))
				return contracts.Evaluation{}, err
			}
			evaluation, err := decidePlan(ctx, input)
			annotateEvaluation(ctx, evaluation)
			return evaluation, err
		}, attribute.String("app.feature", "autoscaling"), attribute.String("app.role", "service"))
}

func validatePlan(ctx context.Context, input contracts.EvaluatePlanInput) error {
	spec := instrument.RoleSpanSpec{Feature: "autoscaling", Role: "schema", Op: "evaluate_input", MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		if err := contracts.EvaluateInputSchema(input); err != nil {
			instrument.AddEvent(ctx, "validation.result", attribute.String("outcome", "rejected"))
			return errors.NewValidationError(err.Error())
		}
		instrument.AddEvent(ctx, "validation.result", attribute.String("outcome", "accepted"))
		return nil
	})
}

func decidePlan(ctx context.Context, input contracts.EvaluatePlanInput) (contracts.Evaluation, error) {
	var evaluation contracts.Evaluation
	spec := instrument.RoleSpanSpec{Feature: "autoscaling", Role: "rules", Op: "evaluate_all", MinDepth: instrument.D2}
	err := instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		evaluation = rules.EvaluateAll(input)
		invariants, _ := mapEvaluationToSummary(evaluation)
		instrument.AddEvent(ctx, "rule.decision",
			attribute.String("rule.table", "autoscaling"),
			attribute.String("rule.id", invariants),
			attribute.Bool("decision", evaluation.Allowed))
		return nil
	})
	return evaluation, err
}

func mapPlanToAttributes(input contracts.EvaluatePlanInput) []attribute.KeyValue {
	plan := input.Plan
	return []attribute.KeyValue{
		attribute.String("autoscaling.tier", plan.Tier),
		attribute.String("autoscaling.environment", string(plan.Environment)),
		attribute.String("k8s.namespace.name", plan.Workload.Namespace),
		attribute.String("k8s.workload.kind", plan.Workload.Kind),
		attribute.Int("autoscaling.min_replicas", int(plan.MinReplicas)),
		attribute.Int("autoscaling.max_replicas", int(plan.MaxReplicas)),
		attribute.Bool("autoscaling.scale_to_zero", plan.ScaleToZero),
	}
}

func mapEvaluationToSummary(evaluation contracts.Evaluation) (invariants, codes string) {
	seenInvariants := map[string]struct{}{}
	var violationCodes []string
	for _, violation := range evaluation.Violations {
		seenInvariants[violation.Invariant] = struct{}{}
		violationCodes = append(violationCodes, violation.Code)
	}
	names := make([]string, 0, len(seenInvariants))
	for name := range seenInvariants {
		names = append(names, name)
	}
	sort.Strings(names)
	sort.Strings(violationCodes)
	return strings.Join(names, ","), strings.Join(violationCodes, ",")
}

func annotateEvaluation(ctx context.Context, evaluation contracts.Evaluation) {
	invariants, violationCodes := mapEvaluationToSummary(evaluation)
	observability.AnnotateSpan(ctx,
		attribute.Bool("autoscaling.allowed", evaluation.Allowed),
		attribute.Int("autoscaling.violation.count", len(evaluation.Violations)),
		attribute.String("autoscaling.violation.invariants", invariants),
		attribute.String("autoscaling.violation.codes", violationCodes))
	for _, violation := range evaluation.Violations {
		observability.AddSpanEvent(ctx, "invariant.violated",
			attribute.String("invariant", violation.Invariant),
			attribute.String("code", violation.Code),
			attribute.String("severity", string(violation.Severity)),
			attribute.String("message", violation.Message))
	}
}
