/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL OBSERVABILITY METRICS (OB-34, OB-62)

 1. Role:
    - Registers Prometheus and OpenTelemetry counters and histograms for webhook dead-letter transitions and local Git job outcomes with trace exemplars.
 2. Invariants:
    - Zero mid-function comments; handles registration and OTel meter errors without silent swallows.
*/
package observability

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

var (
	sciWebhookDeadLetterTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "idp_source_control_webhook_dead_lettered_total",
		Help: "Total source-control webhook deliveries transitioned to dead-letter queue.",
	}, []string{"event_type"})
	sciLocalGitJobsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "idp_source_control_local_git_jobs_total",
		Help: "Total local Git execution jobs by operation and status.",
	}, []string{"operation", "status"})
	sciLocalGitJobDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "idp_source_control_local_git_job_duration_seconds",
		Help:    "Local Git execution job duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"operation", "status"})
	sciOtelDLQCounter      = initSCIOtelCounter("idp.source_control.webhook.dead_lettered", "Total source-control webhook deliveries moved to dead-letter queue")
	sciOtelLocalGitCounter = initSCIOtelCounter("idp.source_control.local_git.jobs", "Total local Git execution jobs by operation and status")
	sciOtelLocalGitDur     = initSCIOtelHistogram("idp.source_control.local_git.job_duration_seconds", "Local Git execution job duration in seconds")
)

func initSCIOtelCounter(name, desc string) metric.Int64Counter {
	counter, err := otel.Meter("internal-developer-platform/source-control-integration").Int64Counter(name, metric.WithDescription(desc))
	if err != nil {
		GetLogger().Error(context.Background(), "failed to initialize source-control OTel counter", String("metric", name), String("error", err.Error()))
		return nil
	}
	return counter
}

func initSCIOtelHistogram(name, desc string) metric.Float64Histogram {
	hist, err := otel.Meter("internal-developer-platform/source-control-integration").Float64Histogram(name, metric.WithDescription(desc))
	if err != nil {
		GetLogger().Error(context.Background(), "failed to initialize source-control OTel histogram", String("metric", name), String("error", err.Error()))
		return nil
	}
	return hist
}

func registerSCICollector(c prometheus.Collector) {
	if err := prometheus.Register(c); err != nil {
		var already prometheus.AlreadyRegisteredError
		if !errors.As(err, &already) {
			GetLogger().Error(context.Background(), "failed to register source-control Prometheus metric", String("error", err.Error()))
		}
	}
}

func init() {
	registerSCICollector(sciWebhookDeadLetterTotal)
	registerSCICollector(sciLocalGitJobsTotal)
	registerSCICollector(sciLocalGitJobDuration)
}

func RecordWebhookDeadLetter(ctx context.Context, eventType string) {
	if eventType == "" {
		eventType = "unknown"
	}
	sciWebhookDeadLetterTotal.WithLabelValues(eventType).Inc()
	if sciOtelDLQCounter != nil {
		sciOtelDLQCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("event_type", eventType)))
	}
}

func RecordLocalGitJob(ctx context.Context, operation, status string, duration time.Duration) {
	secs := max(0.0, duration.Seconds())
	sciLocalGitJobsTotal.WithLabelValues(operation, status).Inc()
	observeDurationWithExemplar(ctx, operation, status, secs)
	attrs := metric.WithAttributes(attribute.String("operation", operation), attribute.String("status", status))
	if sciOtelLocalGitCounter != nil {
		sciOtelLocalGitCounter.Add(ctx, 1, attrs)
	}
	if sciOtelLocalGitDur != nil {
		sciOtelLocalGitDur.Record(ctx, secs, attrs)
	}
}

func observeDurationWithExemplar(ctx context.Context, operation, status string, secs float64) {
	obs := sciLocalGitJobDuration.WithLabelValues(operation, status)
	spanCtx := trace.SpanContextFromContext(ctx)
	if exObs, ok := obs.(prometheus.ExemplarObserver); ok && spanCtx.IsValid() {
		exObs.ObserveWithExemplar(secs, prometheus.Labels{"trace_id": spanCtx.TraceID().String()})
		return
	}
	obs.Observe(secs)
}
