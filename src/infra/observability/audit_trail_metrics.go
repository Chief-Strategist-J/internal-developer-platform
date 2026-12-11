package observability

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func LinkAuditOrigin(ctx context.Context, carrier map[string]string) {
	origin := trace.SpanContextFromContext(otel.GetTextMapPropagator().Extract(context.Background(), propagation.MapCarrier(carrier)))
	if origin.IsValid() {
		trace.SpanFromContext(ctx).AddLink(trace.Link{SpanContext: origin})
	}
}

var (
	auditOpsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "idp_platform_audit_trail_operations_total",
		Help: "Platform audit trail service operations by operation and outcome (OT-01 rate and errors).",
	}, []string{"operation", "outcome"})
	auditOpSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "idp_platform_audit_trail_operation_seconds",
		Help:    "Platform audit trail service operation duration (OT-01 duration).",
		Buckets: prometheus.DefBuckets,
	}, []string{"operation"})
	auditOutboxOldestSeconds = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "idp_platform_audit_trail_outbox_oldest_unpublished_seconds",
		Help: "Age of the oldest unpublished audit outbox row seen by the last relay claim (D-03 compliance metric).",
	})
	auditOutboxPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "idp_platform_audit_trail_outbox_pending",
		Help: "Unpublished audit outbox rows claimed by the last relay run.",
	})
)

func init() {
	prometheus.MustRegister(auditOpsTotal, auditOpSeconds, auditOutboxOldestSeconds, auditOutboxPending)
}

func RecordAuditOperation(operation, outcome string, d time.Duration) {
	auditOpsTotal.WithLabelValues(operation, outcome).Inc()
	auditOpSeconds.WithLabelValues(operation).Observe(d.Seconds())
}

func SetAuditOutboxLag(oldest time.Duration, pending int) {
	auditOutboxOldestSeconds.Set(oldest.Seconds())
	auditOutboxPending.Set(float64(pending))
}
