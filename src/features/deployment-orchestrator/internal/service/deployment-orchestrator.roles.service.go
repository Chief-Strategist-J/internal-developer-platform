/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR ROLE SPANS (OB-11, OB-35, OB-40)

 1. Role:
    - Wraps the pure machine and rules in spans and records errors the service recovers from.
 2. Invariants:
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

const featureName = "deployment-orchestrator"

func transition(ctx context.Context, run *contracts.DeploymentRun, to contracts.RunStatus) error {
	spec := instrument.RoleSpanSpec{Feature: featureName, Role: "machine", Op: "deployment_run", MinDepth: instrument.D1}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		from := run.Status
		err := machines.Transition(run, to)
		instrument.AddEvent(ctx, "state.transition", attribute.String("from", string(from)), attribute.String("to", string(to)), attribute.Bool("allowed", err == nil))
		return err
	})
}

func applyRequestRules(ctx context.Context, raw contracts.DeployRequest, policy rules.BuildPolicy) (req contracts.DeployRequest, err error) {
	spec := instrument.RoleSpanSpec{Feature: featureName, Role: "rules", Op: "normalize_request", MinDepth: instrument.D1}
	err = instrument.WrapRole(ctx, spec, func(ctx context.Context) (ruleErr error) {
		req, ruleErr = rules.NormalizeAndValidateWith(raw, policy)
		instrument.AddEvent(ctx, "validation.result", attribute.Bool("valid", ruleErr == nil))
		return ruleErr
	})
	return req, err
}

func recovered(ctx context.Context, kind string, err error) {
	if err != nil {
		instrument.AddEvent(ctx, "error.recovered", attribute.String("recovery.kind", kind), attribute.String("error.message", err.Error()))
	}
}
