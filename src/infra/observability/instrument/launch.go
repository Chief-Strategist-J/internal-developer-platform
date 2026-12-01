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

func Launch(ctx context.Context, fn func(context.Context)) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				stack := string(debug.Stack())
				span := trace.SpanFromContext(ctx)
				err := fmt.Errorf("panic: %v", r)
				span.RecordError(err, trace.WithAttributes(
					attribute.String("exception.stacktrace", stack),
					attribute.String("error.type", "panic"),
				))
				span.SetStatus(codes.Error, err.Error())
				observability.GetLogger().Error(ctx, "panic recovered in launched task",
					observability.String("error", err.Error()),
					observability.String("stack", stack),
				)
			}
		}()
		fn(ctx)
	}()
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
