/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED BRIDGE CALL EXECUTOR (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Centralizes fail-closed bridge guards (kill switch, nil provider, deadline budget, derived hop timeout),
    OTel client spans, and integration metric recording for cross-module bridges.
 2. Invariants:
    - Always fails closed when provider unavailable, disabled, or deadline insufficient; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type bridgeCallSpec struct {
	spanName      string
	integrationID string
	operation     string
	hopTimeout    time.Duration
	disabled      *atomic.Bool
	providerNil   bool
	providerName  string
	attrs         []attribute.KeyValue
}

func runBridgeCall[T any](ctx context.Context, spec bridgeCallSpec, fallback T, call func(context.Context) (T, error)) (T, error) {
	start := time.Now()
	out := fallback
	allAttrs := append([]attribute.KeyValue{attribute.String("integration.id", spec.integrationID)}, spec.attrs...)
	err := observability.WithClientSpan(ctx, spec.spanName, func(spanCtx context.Context) error {
		return executeGuardedBridgeFn(spanCtx, spec, &out, call)
	}, allAttrs...)
	if err != nil {
		observability.RecordIntegrationCall(spec.integrationID, spec.operation, "error", "unavailable", time.Since(start))
		return fallback, err
	}
	observability.RecordIntegrationCall(spec.integrationID, spec.operation, "success", "", time.Since(start))
	return out, nil
}

func executeGuardedBridgeFn[T any](ctx context.Context, spec bridgeCallSpec, out *T, call func(context.Context) (T, error)) error {
	if (spec.disabled != nil && spec.disabled.Load()) || resilience.IsIntegrationDisabled(spec.integrationID, "") {
		return errors.NewDownstreamUnavailableError(spec.providerName + " bridge disabled by runtime kill switch: fail-closed")
	}
	if spec.providerNil {
		return errors.NewDownstreamUnavailableError(spec.providerName + " bridge provider unavailable: fail-closed")
	}
	if err := resilience.ValidateDeadlineBudget(ctx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
		return err
	}
	callCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline && spec.hopTimeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, spec.hopTimeout)
		defer cancel()
	}
	res, err := call(callCtx)
	if err != nil {
		return err
	}
	*out = res
	return nil
}
