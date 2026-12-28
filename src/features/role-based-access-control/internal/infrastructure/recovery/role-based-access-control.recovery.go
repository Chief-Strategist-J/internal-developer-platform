// Package recovery records handled errors on the parent span (OB-34, OB-35).
package recovery

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func Note(ctx context.Context, kind string, err error) {
	if err == nil {
		return
	}
	origin := ""
	var marked interface{ OriginSpanID() string }
	if errors.As(err, &marked) {
		origin = marked.OriginSpanID()
	}
	instrument.AddEvent(ctx, "error.recovered",
		attribute.String("app.error.origin_span_id", origin), attribute.String("app.recovery.kind", kind))
	observability.GetLogger().Warn(ctx, "rbac recovered error",
		observability.String("recovery", kind), observability.String("error", err.Error()))
}
