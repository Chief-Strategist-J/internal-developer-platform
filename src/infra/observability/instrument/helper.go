/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SPAN HELPERS FOR WRAPPED CALL SITES (OB-20, OB-32, IV.6)

 1. Role:
    - HelperSpan opens a span for a one-line feature helper and stamps the helper's caller as the code location.
    - Originate gives an error a stack and a stable error.type at the first place that receives it.
 2. Invariants:
    - An error that already has an origin or was already recorded is returned unchanged.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func HelperSpan(ctx context.Context, name string, fn func(context.Context) error) error {
	ctx, span := otel.Tracer(tracerName).Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindInternal), trace.WithAttributes(codeAttrs(2)...))
	defer span.End()
	if err := fn(ctx); err != nil {
		recordAtOriginOrFlag(span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func Originate(errType string, err error) error {
	var origin *OriginError
	var marked *markedError
	if err == nil || asOriginError(err, &origin) || isMarked(err, &marked) {
		return err
	}
	stack, fn, file, line := captureStack(2)
	return &OriginError{Type: errType, Message: err.Error(), Cause: err, Stack: stack, Function: fn, File: file, Line: line}
}
