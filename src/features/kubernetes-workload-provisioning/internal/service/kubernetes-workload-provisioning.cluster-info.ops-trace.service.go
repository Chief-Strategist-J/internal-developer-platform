/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER OPERATIONS TRACE HELPERS (V.3 role 06)

 1. Role:
    - Opens one service-layer span per cluster operation under the handler span and stamps operation and result.
 2. Invariants:
    - Span and attribute names come from contracts constants; only ids, namespaces and kinds are recorded, never payloads or secret values.
    - Every function <= 30 non-blank lines and <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func resultLabel(err error) string {
	if err != nil {
		return contracts.ResultError
	}
	return contracts.ResultOK
}

func traceOp[T any](ctx context.Context, op string, fn func(context.Context) (T, error)) (T, error) {
	return instrument.SpanResult(ctx, contracts.SpanClusterOpsPrefix+op, func(c context.Context) (T, error) {
		instrument.SetAttrs(c, attribute.String(contracts.AttrOperation, op))
		v, err := fn(c)
		instrument.SetAttrs(c, attribute.String(contracts.AttrResult, resultLabel(err)))
		return v, err
	})
}

func traceOpErr(ctx context.Context, op string, fn func(context.Context) error) error {
	_, err := traceOp(ctx, op, func(c context.Context) (struct{}, error) { return struct{}{}, fn(c) })
	return err
}

func tagCluster(ctx context.Context, clusterID string) {
	instrument.SetAttrs(ctx, attribute.String(contracts.AttrClusterID, clusterID))
}

func tagNamespace(ctx context.Context, namespace string) {
	if namespace != "" {
		instrument.SetAttrs(ctx, attribute.String(contracts.AttrNamespace, namespace))
	}
}
