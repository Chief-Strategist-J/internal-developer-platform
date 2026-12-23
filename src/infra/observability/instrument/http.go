/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 HANDLER SPAN WRAPPER (OB-10, OB-11, IV.2)

 1. Role:
    - TracedHandler opens one INTERNAL handler span per request under the ingress server span,
    stamps the matched route template and the response status class, and flags 5xx as ERROR.
 2. Invariants:
    - The span name is supplied by the feature from its contract constants; the raw path is never recorded.
    - 4xx leaves the span status unset and records error.type only, per the HTTP semantic conventions.
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	AttrHTTPMethod     = "http.request.method"
	AttrHTTPStatusCode = "http.response.status_code"
	AttrErrorType      = "error.type"
	ErrorTypeServer    = "internal"
	ErrorTypeClient    = "rejected"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func TracedHandler(name string, next http.HandlerFunc) http.HandlerFunc {
	location := codeAttrs(1)
	return func(w http.ResponseWriter, r *http.Request) {
		RecordRoute(r)
		attrs := append([]attribute.KeyValue{attribute.String(AttrHTTPRoute, r.Pattern), attribute.String(AttrHTTPMethod, r.Method)}, location...)
		ctx, span := start(r.Context(), name, trace.WithSpanKind(trace.SpanKindInternal), trace.WithAttributes(attrs...))
		defer span.End()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r.WithContext(ctx))
		span.SetAttributes(attribute.Int(AttrHTTPStatusCode, rec.status))
		markStatus(span, rec.status)
	}
}

func markStatus(span trace.Span, status int) {
	switch {
	case status >= http.StatusInternalServerError:
		span.SetAttributes(attribute.String(AttrErrorType, ErrorTypeServer))
		span.SetStatus(codes.Error, ErrorTypeServer)
	case status >= http.StatusBadRequest:
		span.SetAttributes(attribute.String(AttrErrorType, ErrorTypeClient))
	}
}

func Step(ctx context.Context, name string, fn func(context.Context) string) {
	if !trace.SpanContextFromContext(ctx).IsValid() || ActiveDepth(ctx) < D2 {
		fn(ctx)
		return
	}
	ctx, span := start(ctx, name, trace.WithAttributes(codeAttrs(1)...))
	defer span.End()
	if errType := fn(ctx); errType != "" {
		span.SetAttributes(attribute.String(AttrErrorType, errType))
		span.SetStatus(codes.Error, errType)
	}
}
