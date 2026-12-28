/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 CONTEXT-CARRYING LAUNCH & LOGGING (OB-33, OB-50, OB-60)

 1. Role:
    - Launch starts concurrent goroutines carrying the active context and recovering panics.
    - Log emits structured logs through observability.GetLogger() with trace/span correlation.
 2. Invariants:
    - Panics inside Launch are recorded on the active span with stack before recovery.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"fmt"
	"runtime/debug"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/infra/observability"
)

const panicSpan = "task.panic"

func Launch(ctx context.Context, fn func(context.Context)) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				stack := string(debug.Stack())
				span := trace.SpanFromContext(ctx)
				if !span.IsRecording() {
					_, span = start(context.WithoutCancel(ctx), panicSpan, trace.WithNewRoot())
					defer span.End()
				}
				err := NewError("panic", fmt.Sprintf("%v", r))
				observability.RecordError(span, err)
				if root, ok := ctx.Value(rootSpanKey{}).(trace.Span); ok {
					root.SetStatus(codes.Error, "panic")
				}
				observability.GetLogger().Error(ctx, "panic recovered in launched task",
					observability.String("error", err.Error()),
					observability.String("stack", stack),
				)
			}
		}()
		fn(ctx)
	}()
}

// Note records a handled error on the current span, pointing at the span that recorded it (OB-34, OB-35).
func Note(ctx context.Context, kind string, err error) {
	if err == nil {
		return
	}
	origin := ""
	var marked *markedError
	if isMarked(err, &marked) {
		origin = marked.OriginSpanID()
	}
	AddEvent(ctx, "error.recovered",
		attribute.String("app.error.origin_span_id", origin), attribute.String("app.recovery.kind", kind))
	observability.GetLogger().Warn(ctx, "recovered error",
		observability.String("recovery", kind), observability.String("error", err.Error()))
}

func Log(ctx context.Context, level observability.LogLevel, template string, fields ...observability.Field) {
	logger := observability.GetLogger()
	switch level {
	case observability.LogLevelDebug:
		logger.Debug(ctx, template, fields...)
	case observability.LogLevelWarn:
		logger.Warn(ctx, template, fields...)
	case observability.LogLevelError:
		logger.Error(ctx, template, fields...)
	default:
		logger.Info(ctx, template, fields...)
	}
}
