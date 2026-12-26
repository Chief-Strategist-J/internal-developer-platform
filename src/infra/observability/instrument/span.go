/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 INSTRUMENTATION LIBRARY (OB-03, OB-20, OB-21)

 1. Role:
    - Single entry-point for all spans, events, snapshots and error records across the platform.
    - Feature code NEVER imports the tracing SDK directly; every span goes through this package.
    - Captures code.function.name, code.file.path, code.line.number via runtime.Caller at span
    start so a trace reader can go from a span directly to the source line without opening files.
 2. Invariants:
    - Every exported Span/ClientSpan/ServerSpan wrapper calls runtime.Caller(1) to stamp location.
    - recordAtOriginOrFlag records exception + stack once; ancestors only set status + origin_span_id.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"errors"
	"net/http"
	"runtime"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/infra/observability"
)

const tracerName = "internal-developer-platform"

type rootSpanKey struct{}

type markedError struct {
	wrapped      error
	originSpanID string
}

func (m *markedError) Error() string { return m.wrapped.Error() }
func (m *markedError) Unwrap() error { return m.wrapped }

func (m *markedError) OriginSpanID() string { return m.originSpanID }

func codeAttrs(skip int) []attribute.KeyValue {
	pc, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return nil
	}
	fn := runtime.FuncForPC(pc)
	name := ""
	if fn != nil {
		name = fn.Name()
	}
	return []attribute.KeyValue{
		attribute.String("code.function.name", name),
		attribute.String("code.file.path", observability.RepoRelative(file)),
		attribute.Int("code.line.number", line),
	}
}

func start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	parent := trace.SpanContextFromContext(ctx)
	config := trace.NewSpanStartConfig(opts...)
	ctx, span := otel.Tracer(tracerName).Start(observability.WithErrorLedger(ctx), name, opts...)
	if !parent.IsValid() || parent.IsRemote() || config.NewRoot() {
		ctx = context.WithValue(ctx, rootSpanKey{}, span)
	}
	return ctx, span
}

func recordAtOriginOrFlag(ctx context.Context, span trace.Span, err error) {
	if err != nil {
		observability.RecordOrigin(ctx, span, err)
	}
}

func asOriginError(err error, out **OriginError) bool { return errors.As(err, out) }

func isMarked(err error, out **markedError) bool { return errors.As(err, out) }

func markError(err error, spanID string) error {
	if err == nil {
		return nil
	}
	var already *markedError
	if isMarked(err, &already) {
		return err
	}
	return &markedError{wrapped: err, originSpanID: spanID}
}

func SpanWithDepth(ctx context.Context, name string, minDepth Depth, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	if ActiveDepth(ctx) < minDepth {
		return fn(ctx)
	}
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func SpanResultWithDepth[T any](ctx context.Context, name string, minDepth Depth, fn func(context.Context) (T, error), extra ...attribute.KeyValue) (T, error) {
	if ActiveDepth(ctx) < minDepth {
		return fn(ctx)
	}
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	val, err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return val, markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return val, nil
}

type RoleSpanSpec struct {
	Feature  string
	Role     string
	Op       string
	MinDepth Depth
	Skip     int
}

func WrapRole(ctx context.Context, spec RoleSpanSpec, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	if ActiveDepth(ctx) < spec.MinDepth {
		return fn(ctx)
	}
	attrs := append(codeAttrs(1+spec.Skip), attribute.String("app.feature", spec.Feature), attribute.String("app.role", spec.Role))
	attrs = append(attrs, extra...)
	ctx, span := start(ctx, spec.Feature+"."+spec.Role+"."+spec.Op,
		trace.WithSpanKind(trace.SpanKindInternal), trace.WithAttributes(attrs...))
	defer span.End()
	if err := fn(ctx); err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func Span(ctx context.Context, name string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func SpanResult[T any](ctx context.Context, name string, fn func(context.Context) (T, error), extra ...attribute.KeyValue) (T, error) {
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	val, err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return val, markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return val, nil
}

func ClientSpan(ctx context.Context, name string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func ClientSpanResult[T any](ctx context.Context, name string, fn func(context.Context) (T, error), extra ...attribute.KeyValue) (T, error) {
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	val, err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return val, markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return val, nil
}

func ServerSpan(ctx context.Context, name string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	attrs := append(codeAttrs(1), extra...)
	ctx, span := start(ctx, name,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attrs...),
	)
	defer span.End()
	err := fn(ctx)
	if err != nil {
		recordAtOriginOrFlag(ctx, span, err)
		return markError(err, span.SpanContext().SpanID().String())
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func AddEvent(ctx context.Context, name string, attrs ...attribute.KeyValue) {
	trace.SpanFromContext(ctx).AddEvent(name, trace.WithAttributes(attrs...))
}

func SetAttrs(ctx context.Context, attrs ...attribute.KeyValue) {
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}

func SpanID(ctx context.Context) string {
	return trace.SpanFromContext(ctx).SpanContext().SpanID().String()
}

func TraceID(ctx context.Context) string {
	return trace.SpanFromContext(ctx).SpanContext().TraceID().String()
}

func InjectHTTPHeaders(ctx context.Context, header http.Header) {
	if header == nil {
		return
	}
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(header))
}
