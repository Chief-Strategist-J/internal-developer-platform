/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLOUT WORKFLOW OBSERVER (OB-11, OB-35, OB-40)

1. Purpose: opens the spans and events of workflow steps, rules and machine calls so the workflow stays free of tracing imports.
2. Invariants: the recorded code location is the workflow line calling the observer; zero inline comments below this header.
*/

package service

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type rolloutObserver struct{}

func (rolloutObserver) Step(ctx context.Context, step string, fn func(context.Context) error) error {
	if instrument.ActiveDepth(ctx) < instrument.D2 {
		return fn(ctx)
	}
	return instrument.HelperSpan(ctx, contracts.SpanWorkflowStepPrefix+step, func(ctx context.Context) error {
		instrument.SetAttrs(ctx, attribute.String("app.feature", contracts.FeatureName), attribute.String("app.role", contracts.RoleWorkflow))
		err := fn(ctx)
		instrument.AddEvent(ctx, "workflow.step", attribute.String("step", step), attribute.Bool("ok", err == nil))
		return err
	})
}

func (rolloutObserver) Rule(ctx context.Context, table string, fn func() error) error {
	if instrument.ActiveDepth(ctx) < instrument.D2 {
		return fn()
	}
	return instrument.HelperSpan(ctx, contracts.SpanRolePrefix+contracts.RoleRules+"."+table, func(ctx context.Context) error {
		instrument.SetAttrs(ctx, attribute.String("app.feature", contracts.FeatureName), attribute.String("app.role", contracts.RoleRules))
		err := instrument.FromExternal(fn())
		instrument.AddEvent(ctx, "rule.decision", attribute.String("rule.table", table), attribute.Bool("allowed", err == nil))
		return err
	})
}

func (rolloutObserver) Transition(ctx context.Context, from, to contracts.RolloutStatus) error {
	return checkTransition(ctx, from, to)
}

func (rolloutObserver) Recovered(ctx context.Context, kind string, err error) {
	origin := instrument.SpanID(ctx)
	var marked interface{ OriginSpanID() string }
	if errors.As(err, &marked) {
		origin = marked.OriginSpanID()
	}
	instrument.AddEvent(ctx, "error.recovered",
		attribute.String("app.error.origin_span_id", origin), attribute.String("recovery.kind", kind))
	instrument.Log(ctx, observability.LogLevelWarn, "rollout error recovered",
		observability.String("recovery.kind", kind), observability.String("error", err.Error()))
}
