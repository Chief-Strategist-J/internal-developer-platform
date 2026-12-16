# Centralized Observability: Architecture Decision Records

Logs, metrics and tracing are one feature: `centralized-observability`.

---

## Logs

> [!NOTE]
> `src/features/centralized-observability` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/overview.md).

### ADR-001: Mandatory Stream-Time DLP Secret & PII Redaction Before Indexing
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Applications writing to `/dev/stdout` and `/dev/stderr` can inadvertently log Bearer tokens, JWTs, API credentials, or payment/PII fields. Storing cleartext credentials in central log indexes creates high-blast-radius internal compromise exposure (`P0-01`).
- **Decision**: Enforce irreversible Data Loss Prevention (DLP) pattern redaction in the Central Log Collector pipeline prior to queue persistence or index write:
  1. Inspect parsed JSON fields (`message`, headers, structured payload) and unstructured raw envelopes against regex detectors (PAN, SSN, Bearer/JWT tokens, private keys, password fields).
  2. Replace matched substrings deterministically with `[REDACTED_SECRET]` and increment DLP audit metrics.
- **Consequences**:
  - *Positive*: Cleartext tokens and PII never land in hot search indexes or long-term cold archives.
  - *Negative*: Regex DLP filters add CPU overhead on high-throughput collector pods and cannot un-redact accidentally masked non-secret strings after ingestion.

---

### ADR-002: Tenant-Partitioned Time-Series Indexes & Mandatory Query Isolation
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Multi-tenant workloads share node collectors and downstream storage backends (OpenSearch / Elasticsearch / Grafana Loki). Unfiltered queries across shared indexes risk cross-tenant log leakage (`P0-02`).
- **Decision**:
  1. Enrich every log record at node DaemonSet capture (`FluentBit`/`Vector`) with immutable Kubernetes metadata (`Namespace`, `PodName`, `Container`, `App`, `Version`, `TenantID`).
  2. Route writes into tenant-scoped daily partitions (`logs-<tenant>-YYYY.MM.DD`).
  3. Inject mandatory `tenant_id == :requester_tenant_id` predicates inside the query gateway; global cross-tenant queries are restricted to Platform SecOps identities with audit trails.
- **Consequences**:
  - *Positive*: Isolates retention lifecycles, shard sizing, and query blast radius per tenant.
  - *Negative*: High tenant counts increase shard/stream count in hot storage clusters, requiring nightly lifecycle rollovers.

---

### ADR-003: Priority-Aware Quota Shedding & Three-Tier Retention Lifecycle
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Runaway debug loops emitting `100,000+` lines/sec exhaust worker node disk (`DiskPressure`), saturate ingestion queues, and spike SSD index costs.
- **Decision**:
  1. Cap per-tenant/service ingestion rate (e.g., `10 MB/sec`); when exceeded, shed `DEBUG` logs first while preserving `WARN`/`ERROR` records and emitting `[LOG_QUOTA_EXCEEDED: ... lines dropped]`.
  2. Enforce CRI container log rotation + local ring-buffer disk spill (`> 80%`) with backpressure before dropping records.
  3. Tier storage automatically: Hot SSD (`7 days`), Warm compressed Parquet in Object Storage (`30 days`), Cold archive in Glacier/Coldline (`365 days`).
- **Consequences**:
  - *Positive*: Protects control plane and node stability during noisy-neighbor log storms while preserving error visibility and 365-day audit compliance.
  - *Negative*: Verbose `DEBUG` telemetry during severe traffic spikes requires explicit 15-minute on-demand debug elevation.

---

## Metrics

> [!NOTE]
> `src/features/centralized-observability` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/overview.md).

### ADR-001: Bounded High-Cardinality Label Drop & Per-Tenant Active Series Quotas
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Unbounded Prometheus labels such as `user_id`, `request_id`, or `ip_address` trigger exponential active-series explosion ("cardinality bomb"), causing Prometheus/TSDB OOM crashes and total telemetry blindness during production incidents (`P0-01`).
- **Decision**: Enforce pre-ingestion metric relabeling and tenant quotas at the Prometheus Agent scrape pipeline:
  1. Automatically drop prohibited unbounded labels (`user_id`, `request_id`, `ip_address`) via `metric_relabel_configs` before remote-write ingestion.
  2. Cap active time series per tenant/service at quota ceiling (e.g., `10,000` active series). Reject excess writes with `TSDB_QUOTA_EXCEEDED` alerts to the service owner.
- **Consequences**:
  - *Positive*: Protects shared TSDB clusters against OOM failures from single-service misconfigurations.
  - *Negative*: Per-user/per-request debugging must use [centralized-observability](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/overview.md) or [centralized-observability](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/overview.md) rather than metric labels.

---

### ADR-002: Edge Prometheus Agent Scrape -> HA Remote-Write & Automated Compaction
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Long-term SLO trending, fleet capacity planning, and financial chargeback require 13 months of queryable metrics without overloading primary 15-second scrape nodes.
- **Decision**: Separate short-lived scraping from long-term storage via Prometheus Agents writing via HA Remote-Write to Thanos / Grafana Mimir / VictoriaMetrics:
  1. Scrape annotated targets (`prometheus.io/scrape: "true"`) or `ServiceMonitor`/`PodMonitor` CRDs every `15s` with bounded `10s` scrape timeouts.
  2. Compact and downsample asynchronously: raw `15s` resolution (`15 days`) -> `5m` rollups (`90 days`) -> `1h` rollups (`13 months`).
- **Consequences**:
  - *Positive*: Stateless scrape collectors survive OOM/restarts; historical PromQL queries remain fast across 13-month windows.
  - *Negative*: Introduces remote-write WAL buffering latency between metric emission and global query visibility.

---

### ADR-003: Mandatory Hysteresis (`for >= 2m`) on Alert Evaluation Rules
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Microservice garbage collection pauses, single packet drops, or readiness hiccups cause momentary metric spikes. Paging engineers immediately on single-eval breaches creates alert fatigue and missed real incidents (`P0-02`).
- **Decision**: Require every production alerting rule in the Alert Evaluator (`30s` cycle) to evaluate continuous threshold breaches for a minimum stabilization period (`for: 2m`, or multi-window burn-rate gates for SLO alerts) prior to transitioning from `PENDING` to `FIRING`.
- **Consequences**:
  - *Positive*: Eliminates transient-spike noise and establishes high confidence when `FIRING` webhooks reach Alertmanager / Incident Management.
  - *Negative*: Adds a deterministic minimum 2-minute detection delay for sustained abrupt outages unless paired with fast multi-burn critical alerts.

---

## Tracing

> [!NOTE]
> `src/features/centralized-observability` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [overview.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/overview.md).

### ADR-001: Standardized W3C Trace Context Propagation Across Sync & Async Boundaries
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

### ADR-002: Hybrid Head + 30-Second Stateful Tail-Based Sampling in OTel Collector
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

### ADR-003: Mandatory Collector Attribute Scrubbing & Span Batching Before Persistence
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Instrumentation SDKs frequently attach raw SQL queries containing literal user filters, email addresses, or `Authorization` headers onto span attributes.
- **Decision**: Process all spans through the OpenTelemetry Collector sanitization processor prior to OTLP batch flush (`1,000` spans or `5s`) into Grafana Tempo / ClickHouse:
  1. Redact HTTP `Authorization`/`Cookie` attributes, parameterize raw SQL string literals (`WHERE email = ?`), and mask PII fields (`P0-01` / Scrubbing tier).
  2. Enrich spans with Kubernetes workload labels and publish Prometheus service-graph RED metrics alongside trace persistence.
- **Consequences**:
  - *Positive*: Prevents PII and credential leaks inside trace visualization UIs while automatically computing RED service dependency maps.
  - *Negative*: Developers lose literal parameter values in Slow SQL traces unless explicitly reproduced with structured sanitized identifiers.

## Response cap source (I-147, A.1)
The decoded response cap is read from `Config.MaxResponseBytes`, not a code constant. The source value is `transport.max_response_bytes` (4194304) in `integration-policy.yml`; code previously held 16 MiB, four times the policy. The module rewrite in progress validates that the configured value is positive; wiring the policy value into the deployed configuration, and a test that compares the config default with the policy file, remain with that rewrite.
