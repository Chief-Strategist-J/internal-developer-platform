# Architecture Decision Records (ADRs) — `distributed-tracing`

> [!NOTE]
> `src/features/distributed-tracing` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/distributed-tracing/business-logic.md).

## ADR-001: Standardized W3C Trace Context Propagation Across Sync & Async Boundaries
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Fragmented or proprietary tracing headers break parent-child relationships across heterogeneous HTTP services, gRPC streams, and Kafka message consumers (`P0-01`).
- **Decision**: Mandate W3C Trace Context (`traceparent`, `tracestate`) across every platform runtime SDK, API Gateway, and async message broker adapter:
  1. Gateway mints a 128-bit `TraceID` and 64-bit root `SpanID` when absent.
  2. Internal microservices extract upstream `traceparent` for child spans and inject `traceparent` onto outgoing HTTP, gRPC, and Kafka/RabbitMQ headers before dispatch.
- **Consequences**:
  - *Positive*: Preserves unbroken end-to-end flamegraphs across polyglot services and async event queues.
  - *Negative*: Legacy third-party webhooks lacking W3C headers terminate trace lineage unless explicitly bridged at ingress gateways.

---

## ADR-002: Hybrid Head + 30-Second Stateful Tail-Based Sampling in OTel Collector
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: 100% span retention exceeds storage budgets on high-QPS clusters, whereas naive 1% head sampling drops 99% of failing or slow outlier traces needed for production triage (`P0-02`).
- **Decision**: Deploy a stateful OpenTelemetry Collector sampling tier with a 30-second trace ring buffer grouped by `TraceID`:
  1. Retain **100%** of traces containing any span with `status == ERROR` or HTTP `5xx`.
  2. Retain **100%** of slow outlier traces with end-to-end duration `> 1000ms`.
  3. Apply configurable probabilistic sampling (`e.g., 5%`) strictly to healthy, fast traces, and optionally allow priority synthetic debug overrides via `X-Force-Trace: true` on non-prod / authorized tests.
- **Consequences**:
  - *Positive*: Guarantees full forensic visibility into errors and tail latency spikes while cutting normal trace storage by ~90–95%.
  - *Negative*: Requires `TraceID`-aware load-balancing (`groupbytrace` / trace-ID routing) across collector replicas so all spans of one trace hit the same 30s collector ring buffer.

---

## ADR-003: Mandatory Collector Attribute Scrubbing & Span Batching Before Persistence
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Instrumentation SDKs frequently attach raw SQL queries containing literal user filters, email addresses, or `Authorization` headers onto span attributes.
- **Decision**: Process all spans through the OpenTelemetry Collector sanitization processor prior to OTLP batch flush (`1,000` spans or `5s`) into Grafana Tempo / ClickHouse:
  1. Redact HTTP `Authorization`/`Cookie` attributes, parameterize raw SQL string literals (`WHERE email = ?`), and mask PII fields (`P0-01` / Scrubbing tier).
  2. Enrich spans with Kubernetes workload labels and publish Prometheus service-graph RED metrics alongside trace persistence.
- **Consequences**:
  - *Positive*: Prevents PII and credential leaks inside trace visualization UIs while automatically computing RED service dependency maps.
  - *Negative*: Developers lose literal parameter values in Slow SQL traces unless explicitly reproduced with structured sanitized identifiers.
