package observability

import (
	"context"
	stdErrors "errors"
	"fmt"
	"strings"
	"time"

	appErrors "internal-developer-platform/src/shared/errors"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

type Tracer struct {
	tracer trace.Tracer
}

var defaultTracer *Tracer

func InitTracer(serviceName string, otlpEndpoint ...string) (*sdktrace.TracerProvider, func(context.Context) error, error) {
	ctx := context.Background()
	exporter, err := buildOTLPExporter(ctx, otlpEndpoint...)
	if err != nil {
		return nil, nil, err
	}
	res := buildTracerResource(ctx, serviceName)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(CodeLocationProcessor{}),
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(500*time.Millisecond)),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithResource(res),
	)
	configureGlobalTracer(tp, serviceName)
	stopLogs, err := initLogExport(ctx, res, otlpEndpoint...)
	if err != nil {
		return nil, nil, err
	}
	return tp, func(shutdownCtx context.Context) error {
		_ = stopLogs(shutdownCtx)
		_ = tp.ForceFlush(shutdownCtx)
		return tp.Shutdown(shutdownCtx)
	}, nil
}

func otlpHost(otlpEndpoint ...string) string {
	endpoint := "127.0.0.1:4318"
	if len(otlpEndpoint) > 0 && otlpEndpoint[0] != "" {
		endpoint = otlpEndpoint[0]
	}
	return strings.TrimPrefix(strings.TrimPrefix(endpoint, "http://"), "https://")
}

func buildOTLPExporter(ctx context.Context, otlpEndpoint ...string) (sdktrace.SpanExporter, error) {
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(otlpHost(otlpEndpoint...)),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(otlpExportTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create otlp trace exporter: %w", err)
	}
	return exporter, nil
}

func buildTracerResource(ctx context.Context, serviceName string) *resource.Resource {
	attrs := []attribute.KeyValue{
		semconv.ServiceNameKey.String(serviceName),
		semconv.DeploymentEnvironmentKey.String("dev"),
	}
	if serviceVersion != "" {
		attrs = append(attrs, semconv.ServiceVersionKey.String(serviceVersion))
	}
	if buildRevision != "" {
		attrs = append(attrs, attribute.String("app.build.revision", buildRevision))
	}
	res, err := resource.New(ctx, resource.WithAttributes(attrs...))
	if err != nil {
		return resource.Default()
	}
	return res
}

func configureGlobalTracer(tp *sdktrace.TracerProvider, serviceName string) {
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	defaultTracer = &Tracer{tracer: tp.Tracer(serviceName)}
}

func GetTracer() *Tracer {
	return &Tracer{tracer: otel.Tracer("internal-developer-platform")}
}

func (t *Tracer) StartSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...), trace.WithSpanKind(trace.SpanKindInternal))
}

func (t *Tracer) StartServerSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...), trace.WithSpanKind(trace.SpanKindServer))
}

func (t *Tracer) StartClientSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...), trace.WithSpanKind(trace.SpanKindClient))
}

func RecordError(span trace.Span, err error) {
	if span == nil {
		return
	}
	recordError(ledgerContext(span), span, err)
}

func recordError(ctx context.Context, span trace.Span, err error) {
	if span == nil || err == nil {
		return
	}
	var appErr *appErrors.ApplicationError
	if stdErrors.As(err, &appErr) && appErr.StatusCode == 404 {
		span.SetStatus(codes.Unset, "")
		span.SetAttributes(
			attribute.String(attrErrorType, ErrorKind(err)),
			attribute.Int("app.status_code", appErr.StatusCode),
			attribute.String("app.error_code", appErr.CanonicalCode),
			attribute.String("app.error_message", redactURLs(appErr.Message)),
		)
		return
	}
	RecordOrigin(ctx, span, err)
	span.SetAttributes(attribute.String("error.message", redactURLs(err.Error())))
	if stdErrors.As(err, &appErr) {
		span.SetAttributes(describeApplicationError(appErr)...)
	}
}

func describeApplicationError(appErr *appErrors.ApplicationError) []attribute.KeyValue {
	class := "server"
	if appErr.StatusCode >= 400 && appErr.StatusCode < 500 {
		class = "client"
	}
	return []attribute.KeyValue{
		attribute.Int("app.status_code", appErr.StatusCode),
		attribute.String("app.error_code", appErr.CanonicalCode),
		attribute.String("app.error_class", class),
		attribute.Bool("app.error_retryable", appErr.Retryable),
	}
}

func AnnotateSpan(ctx context.Context, attrs ...attribute.KeyValue) {
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}

func AddSpanEvent(ctx context.Context, name string, attrs ...attribute.KeyValue) {
	trace.SpanFromContext(ctx).AddEvent(name, trace.WithAttributes(attrs...))
}

func CurrentSpan(ctx context.Context) trace.Span {
	return trace.SpanFromContext(ctx)
}

func WithSpan(ctx context.Context, spanName string, fn func(ctx context.Context) error, attrs ...attribute.KeyValue) error {
	ctx, span := GetTracer().StartSpan(WithErrorLedger(ctx), spanName, attrs...)
	defer span.End()
	if err := fn(ctx); err != nil {
		recordError(ctx, span, err)
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func RunTraced[T any](ctx context.Context, spanName string, fn func(ctx context.Context) (T, error), attrs ...attribute.KeyValue) (T, error) {
	ctx, span := GetTracer().StartSpan(WithErrorLedger(ctx), spanName, attrs...)
	defer span.End()
	val, err := fn(ctx)
	if err != nil {
		recordError(ctx, span, err)
		return val, err
	}
	span.SetStatus(codes.Ok, "")
	return val, nil
}

func WithClientSpan(ctx context.Context, spanName string, fn func(ctx context.Context) error, attrs ...attribute.KeyValue) error {
	ctx, span := GetTracer().StartClientSpan(WithErrorLedger(ctx), spanName, attrs...)
	defer span.End()
	if err := fn(ctx); err != nil {
		recordError(ctx, span, err)
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func RunTracedClient[T any](ctx context.Context, spanName string, fn func(ctx context.Context) (T, error), attrs ...attribute.KeyValue) (T, error) {
	ctx, span := GetTracer().StartClientSpan(WithErrorLedger(ctx), spanName, attrs...)
	defer span.End()
	val, err := fn(ctx)
	if err != nil {
		recordError(ctx, span, err)
		return val, err
	}
	span.SetStatus(codes.Ok, "")
	return val, nil
}
