# Architecture Decision Records (ADRs) — `centralized-logs`

> [!NOTE]
> `src/features/centralized-logs` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-logs/business-logic.md).

## ADR-001: Mandatory Stream-Time DLP Secret & PII Redaction Before Indexing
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

## ADR-002: Tenant-Partitioned Time-Series Indexes & Mandatory Query Isolation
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

## ADR-003: Priority-Aware Quota Shedding & Three-Tier Retention Lifecycle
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
