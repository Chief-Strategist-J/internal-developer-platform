# Architecture Decision Records (ADRs) — `centralized-metrics`

> [!NOTE]
> `src/features/centralized-metrics` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-metrics/business-logic.md).

## ADR-001: Bounded High-Cardinality Label Drop & Per-Tenant Active Series Quotas
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Unbounded Prometheus labels such as `user_id`, `request_id`, or `ip_address` trigger exponential active-series explosion ("cardinality bomb"), causing Prometheus/TSDB OOM crashes and total telemetry blindness during production incidents (`P0-01`).
- **Decision**: Enforce pre-ingestion metric relabeling and tenant quotas at the Prometheus Agent scrape pipeline:
  1. Automatically drop prohibited unbounded labels (`user_id`, `request_id`, `ip_address`) via `metric_relabel_configs` before remote-write ingestion.
  2. Cap active time series per tenant/service at quota ceiling (e.g., `10,000` active series). Reject excess writes with `TSDB_QUOTA_EXCEEDED` alerts to the service owner.
- **Consequences**:
  - *Positive*: Protects shared TSDB clusters against OOM failures from single-service misconfigurations.
  - *Negative*: Per-user/per-request debugging must use [distributed-tracing](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/distributed-tracing/business-logic.md) or [centralized-logs](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-logs/business-logic.md) rather than metric labels.

---

## ADR-002: Edge Prometheus Agent Scrape -> HA Remote-Write & Automated Compaction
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

## ADR-003: Mandatory Hysteresis (`for >= 2m`) on Alert Evaluation Rules
- **Status**: Proposed
- **Date**: 2026-12-09
- **Context**: Microservice garbage collection pauses, single packet drops, or readiness hiccups cause momentary metric spikes. Paging engineers immediately on single-eval breaches creates alert fatigue and missed real incidents (`P0-02`).
- **Decision**: Require every production alerting rule in the Alert Evaluator (`30s` cycle) to evaluate continuous threshold breaches for a minimum stabilization period (`for: 2m`, or multi-window burn-rate gates for SLO alerts) prior to transitioning from `PENDING` to `FIRING`.
- **Consequences**:
  - *Positive*: Eliminates transient-spike noise and establishes high confidence when `FIRING` webhooks reach Alertmanager / Incident Management.
  - *Negative*: Adds a deterministic minimum 2-minute detection delay for sustained abrupt outages unless paired with fast multi-burn critical alerts.
