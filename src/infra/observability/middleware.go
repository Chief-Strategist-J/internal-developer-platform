package observability

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type statusLoggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusLoggingResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusLoggingResponseWriter) Write(b []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusLoggingResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusLoggingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func NameRoute(r *http.Request) {
	if r.Pattern == "" {
		return
	}
	route := r.Pattern[strings.Index(r.Pattern, " ")+1:]
	span := trace.SpanFromContext(r.Context())
	span.SetName(r.Method + " " + route)
	span.SetAttributes(attribute.String("http.route", route))
}

func Routed(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		NameRoute(r)
	})
}

func IngressTelemetryMiddleware(next http.Handler) http.Handler {
	location := locationAttrs()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx := otel.GetTextMapPropagator().Extract(WithRequestTenantSlot(r.Context()), propagation.HeaderCarrier(r.Header))
		attrs := append([]attribute.KeyValue{attribute.String("http.method", r.Method), attribute.String("http.target", r.URL.Path)}, location...)
		ctx, span := GetTracer().StartServerSpan(ctx, r.Method, attrs...)
		defer span.End()
		if sc := span.SpanContext(); sc.IsValid() {
			w.Header().Set("X-Trace-Id", sc.TraceID().String())
			w.Header().Set("X-Span-Id", sc.SpanID().String())
			propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(w.Header()))
		}
		wrappedWriter := &statusLoggingResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		req := r.WithContext(ctx)
		next.ServeHTTP(wrappedWriter, req)
		NameRoute(req)
		recordIngressOutcome(ctx, r, wrappedWriter.statusCode, time.Since(start).Milliseconds(), span)
	})
}

func recordIngressOutcome(ctx context.Context, r *http.Request, status int, durationMs int64, span interface {
	SetAttributes(...attribute.KeyValue)
	SetStatus(codes.Code, string)
}) {
	span.SetAttributes(attribute.Int("http.status_code", status), attribute.Int64("duration_ms", durationMs))
	if status >= 400 {
		span.SetAttributes(attribute.String(attrErrorType, kindForStatus(status)))
	}
	if tenant := ExtractTenantID(ctx); tenant != "" {
		span.SetAttributes(attribute.String("tenant.id", tenant))
	}
	logger := GetLogger()
	logFields := []Field{String("method", r.Method), String("path", r.URL.Path), Int("status_code", status), Int64("duration_ms", durationMs)}
	if status >= 500 {
		span.SetStatus(codes.Error, http.StatusText(status))
		logger.Error(ctx, "HTTP 5xx Server Error", logFields...)
		return
	}
	if status >= 400 {
		logger.Warn(ctx, "HTTP 4xx Client Request Failure", logFields...)
		return
	}
	logger.Info(ctx, "HTTP Ingress Request Handled", logFields...)
}
