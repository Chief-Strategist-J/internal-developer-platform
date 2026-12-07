package admission

import (
	"context"
	"fmt"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/interpreter"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type compiledRule struct {
	rule    CELPolicyRule
	program cel.Program
}

type CELEvaluator struct {
	env   *cel.Env
	rules []compiledRule
}

type workloadActivation struct {
	input WorkloadAdmissionInput
}

func (a workloadActivation) Parent() interpreter.Activation {
	return nil
}

func (a workloadActivation) ResolveName(name string) (any, bool) {
	switch name {
	case VarPodSecurityLevel:
		return a.input.PodSecurityLevel, true
	case VarMeshInjection:
		return a.input.MeshInjection, true
	case VarDefaultDenyNetPol:
		return a.input.DefaultDenyNetPol, true
	case VarImage:
		return a.input.Image, true
	case VarPrivileged:
		return a.input.Privileged, true
	case VarLabels:
		return a.input.Labels, true
	case VarAnnotations:
		return a.input.Annotations, true
	default:
		return nil, false
	}
}

func NewCELEvaluator(rules []CELPolicyRule) (*CELEvaluator, error) {
	env, err := newCELEnv()
	if err != nil {
		return nil, err
	}

	compiledRules := make([]compiledRule, 0, len(rules))
	for _, r := range rules {
		cr, compileErr := compileCELRule(env, r)
		if compileErr != nil {
			return nil, compileErr
		}
		compiledRules = append(compiledRules, cr)
	}

	return &CELEvaluator{
		env:   env,
		rules: compiledRules,
	}, nil
}

func newCELEnv() (*cel.Env, error) {
	env, err := cel.NewEnv(
		cel.Variable(VarPodSecurityLevel, cel.StringType),
		cel.Variable(VarMeshInjection, cel.BoolType),
		cel.Variable(VarDefaultDenyNetPol, cel.BoolType),
		cel.Variable(VarImage, cel.StringType),
		cel.Variable(VarPrivileged, cel.BoolType),
		cel.Variable(VarLabels, cel.MapType(cel.StringType, cel.StringType)),
		cel.Variable(VarAnnotations, cel.MapType(cel.StringType, cel.StringType)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create CEL env: %w", err)
	}
	return env, nil
}

func compileCELRule(env *cel.Env, r CELPolicyRule) (compiledRule, error) {
	ast, iss := env.Compile(r.Expression)
	if iss.Err() != nil {
		return compiledRule{}, errors.NewValidationError(fmt.Sprintf("invalid CEL rule %s expression: %v", r.ID, iss.Err()))
	}

	prg, err := env.Program(ast)
	if err != nil {
		return compiledRule{}, fmt.Errorf("failed to compile CEL program for %s: %w", r.ID, err)
	}

	return compiledRule{rule: r, program: prg}, nil
}

func NewDefaultGovernmentCELEvaluator() (*CELEvaluator, error) {
	return NewCELEvaluator(DefaultGovernmentPolicies)
}

func (e *CELEvaluator) Evaluate(ctx context.Context, input WorkloadAdmissionInput) (*AdmissionEvaluationResult, error) {
	tracer := observability.GetTracer()
	_, span := tracer.StartSpan(ctx, SpanAdmissionEvaluate,
		attribute.String(AttrWorkloadName, input.WorkloadName),
		attribute.String(AttrNamespace, input.Namespace),
	)
	defer span.End()

	act := workloadActivation{input: normalizeAdmissionInput(input)}
	violations := make([]ViolationDetail, 0)
	for _, cr := range e.rules {
		if v := evaluateRule(span, cr, act); v != nil {
			violations = append(violations, *v)
		}
	}

	allowed := len(violations) == 0
	span.SetAttributes(
		attribute.Bool(AttrAdmissionAllowed, allowed),
		attribute.Int(AttrAdmissionViolationsCount, len(violations)),
		attribute.Int(AttrAdmissionEvaluatedCount, len(e.rules)),
	)

	return &AdmissionEvaluationResult{
		Allowed:        allowed,
		Violations:     violations,
		EvaluatedCount: len(e.rules),
	}, nil
}

func normalizeAdmissionInput(input WorkloadAdmissionInput) WorkloadAdmissionInput {
	if input.Labels == nil {
		input.Labels = make(map[string]string)
	}
	if input.Annotations == nil {
		input.Annotations = make(map[string]string)
	}
	return input
}

func evaluateRule(span trace.Span, cr compiledRule, act interpreter.Activation) *ViolationDetail {
	val, _, err := cr.program.Eval(act)
	if err != nil {
		evalErr := errors.NewValidationError(fmt.Sprintf(ErrMsgEvalPrefix, cr.rule.ID, err))
		observability.RecordError(span, evalErr)
		return &ViolationDetail{
			PolicyID:       cr.rule.ID,
			RuleName:       cr.rule.Name,
			Severity:       cr.rule.Severity,
			FailureMessage: fmt.Sprintf(ErrMsgEvalFailure, err),
		}
	}

	passed, ok := val.Value().(bool)
	if !ok || !passed {
		return &ViolationDetail{
			PolicyID:       cr.rule.ID,
			RuleName:       cr.rule.Name,
			Severity:       cr.rule.Severity,
			FailureMessage: cr.rule.FailureMessage,
		}
	}
	return nil
}
