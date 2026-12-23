/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 ASYNC CONTEXT CARRIERS & ROUTE TEMPLATE (OB-50, OB-51, OB-52, OB-10)

 1. Role:
    - InjectMap/ExtractMap store and restore W3C trace context inside outbox headers or event rows.
    - ProducerSpan/ConsumerSpan/LinkedRootSpan create the async-hop spans of Part VI (publish, process, lifecycle run).
    - RecordRoute stamps the matched route template (never the raw path) on the active server span.
 2. Invariants:
    - Only W3C traceparent/tracestate are carried; business payloads are never touched.
    - A missing or malformed carrier yields the unchanged context (a fresh root), never an error.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	AttrHTTPRoute  = "http.route"
	AttrLinkedKind = "app.link.kind"
	LinkKindOrigin = "origin"
)

func InjectMap(ctx context.Context, carrier map[string]string) {
	if carrier == nil {
		return
	}
	otel.GetTextMapPropagator().Inject(ctx, propagation.MapCarrier(carrier))
}

func ExtractMap(ctx context.Context, carrier map[string]string) context.Context {
	if len(carrier) == 0 {
		return ctx
	}
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(carrier))
}

func RecordRoute(r *http.Request) {
	if r == nil || r.Pattern == "" {
		return
	}
	trace.SpanFromContext(r.Context()).SetAttributes(attribute.String(AttrHTTPRoute, r.Pattern))
}

func AddLink(ctx context.Context, origin map[string]string) {
	if linked := trace.SpanContextFromContext(ExtractMap(context.Background(), origin)); linked.IsValid() {
		trace.SpanFromContext(ctx).AddLink(trace.Link{SpanContext: linked, Attributes: []attribute.KeyValue{attribute.String(AttrLinkedKind, LinkKindOrigin)}})
	}
}

func startKind(ctx context.Context, name string, kind trace.SpanKind, opts []trace.SpanStartOption, extra []attribute.KeyValue) (context.Context, trace.Span) {
	attrs := append(codeAttrs(2), extra...)
	opts = append(opts, trace.WithSpanKind(kind), trace.WithAttributes(attrs...))
	return start(ctx, name, opts...)
}

func finish(ctx context.Context, span trace.Span, err error) error {
	defer span.End()
	if err == nil {
		return nil
	}
	recordAtOriginOrFlag(ctx, span, err)
	return markError(err, span.SpanContext().SpanID().String())
}

func ProducerSpan(ctx context.Context, name string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	ctx, span := startKind(ctx, name, trace.SpanKindProducer, nil, extra)
	return finish(ctx, span, fn(ctx))
}

func ConsumerSpan(ctx context.Context, name string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	ctx, span := startKind(ctx, name, trace.SpanKindConsumer, nil, extra)
	return finish(ctx, span, fn(ctx))
}

func LinkedRootSpan(ctx context.Context, name string, origin map[string]string, fn func(context.Context) error, extra ...attribute.KeyValue) error {
	opts := []trace.SpanStartOption{trace.WithNewRoot()}
	if linked := trace.SpanContextFromContext(ExtractMap(context.Background(), origin)); linked.IsValid() {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: linked, Attributes: []attribute.KeyValue{attribute.String(AttrLinkedKind, LinkKindOrigin)}}))
	}
	ctx, span := startKind(ctx, name, trace.SpanKindInternal, opts, extra)
	return finish(ctx, span, fn(ctx))
}
