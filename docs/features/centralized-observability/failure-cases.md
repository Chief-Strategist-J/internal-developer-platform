# Centralized Observability: Failure Modes & Recovery

Logs, metrics and tracing are one feature: `centralized-observability`.

---

## Logs

Catalog of ingestion, security redaction, multi-tenant isolation, and node stability failures derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| `P0-01` | Credentials or PII persisted in searchable log indexes | Service logs `Authorization: Bearer ...`, JSON request cards, or secrets before collector DLP stripping | Compromises active session tokens or violates PII compliance across log viewers and archives | Execute stream-level regex/checksum DLP redaction (`[REDACTED_SECRET]`) before queue write and indexing; purge affected index partition and revoke leaked tokens immediately upon DLP miss detection. | Critical |
| `P0-02` | Cross-tenant log leakage on search query | Portal or API query omits `tenant_id` filter against shared OpenSearch/Loki backend | Tenant A user views Tenant B payloads and stacktraces | Route data into `logs-<tenant>-YYYY.MM.DD` indexes and enforce mandatory gateway filter injection (`tenant_id == :requester_tenant_id`); audit SecOps cross-tenant queries separately. | Critical |
| `Case 01` | Worker node enters `DiskPressure` and evicts pods | Runaway infinite stacktrace fills `/var/log` past 85% disk usage before log rotation completes | Unrelated tenant pods evicted from node, causing workload outages | Configure CRI container log size rotation limits and local ring-buffer backpressure (`> 80%`); throttle container stdout/stderr emission and alert owning team. | High |
| `LOG-STORM-01` | Log burst starves Kafka/OpenSearch pipeline for other tenants | Misconfigured microservice logs at `DEBUG` at `100,000+` lines/sec (`> 10 MB/s` quota) | Search lag degrades beyond 3 seconds or hot cluster rejects bulk writes | Apply per-tenant/service token-bucket rate limiter shedding `DEBUG` records first while preserving `WARN`/`ERROR`; emit `[LOG_QUOTA_EXCEEDED: ... lines dropped]` marker for owner visibility. | High |
| `LOG-TIER-01` | Hot SSD index deleted before S3 Warm/Cold Parquet archive verifies | Nightly storage tiering job drops 7-day hot index when object-storage multipart upload silently fails | Permanent loss of 30-day/365-day compliance audit logs | Gate hot index deletion strictly on verified object-storage write + checksum confirmation; retry failed archive uploads and alert platform SRE before retention expiry. | Medium |
| `LOG-PARSE-01` | Unstructured stacktraces fail indexing or drop `trace_id` correlation | Application emits multi-line plain-text logs instead of structured JSON (`level`, `trace_id`, `span_id`) | Broken Portal log-to-trace correlation and degraded filtering | Wrap non-JSON lines cleanly in `{ "raw": log_line, "level": "UNKNOWN" }` without dropping records; remediate service logger config via Golden Path templates. | Low |

---

## Metrics

Catalog of cardinality bombs, scrape timeouts, alert flapping, and TSDB storage failures derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| `P0-01` | Active time-series explosion ("cardinality bomb") OOMs TSDB | Instrumentation adds unbounded label (`user_id`, `request_id`, `ip_address`, raw URL path) creating millions of unique series | Prometheus/TSDB OOMs; entire cluster loses metrics visibility and alerts stop firing | Drop banned labels via `metric_relabel_configs` at scrape time; enforce `10,000` active-series cap per tenant/service (`TSDB_QUOTA_EXCEEDED`). Owner must remove high-cardinality label before quota lift. | Critical |
| `P0-02` | Alert storm / noisy on-call paging on transient micro-spikes | Alert rules evaluate without hysteresis (`for: 0s`), firing on 1–2 second GC hiccups or brief packet loss | On-call engineer paged repeatedly for non-actionable blips; fatigue hides real outages | Enforce `for >= 2m` continuous threshold duration (`PENDING -> FIRING`) across alert rules (`P0-02`); aggregate flapping alerts in Alertmanager grouping rules. | High |
| `Case 01` | Repeated scrape timeouts (`context deadline exceeded`) | Target application JVM/Go GC pause (`> 10s`) or synchronous heavy `/metrics` serialization stalls scrape HTTP call | Target marked `up == 0` falsely; real latency/error gauges have scrape gaps | Cap `scrape_timeout: 10s` (< `15s` interval) so threads don't queue; alert only when consecutive failures `>= 3` (`for: 45s`) rather than single missed scrape (`up == 0`). Optimize app `/metrics` handler lock contention. | Medium |
| `MET-WAL-01` | Remote-write WAL disk exhaustion during TSDB backend outage | Thanos/Mimir/VictoriaMetrics ingesters unreachable while Prometheus agents continue 15s scraping | Local agent WAL fills ephemeral volume, dropping recent samples when rotated | Allocate sized WAL buffer, enable out-of-band remote-write queue saturation alert, and scale TSDB distributor/ingester replicas before WAL wrap-around. | High |
| `MET-COMP-01` | Compactor lag breaks 90-day / 13-month PromQL historical queries | Downsampling compactor fails on overlapping tenant blocks or OOMs on large raw chunks | Dashboards and SLO rollups return incomplete gaps or query timeouts | Isolate per-tenant compaction jobs, increase compactor memory/disk scratch allocation, and alert on `compactor_blocks_failed_total > 0`. | Medium |

---

## Tracing

Catalog of trace context fragmentation, tail-sampling loss, clock skew, and PII leakage failures derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| `P0-01` | Broken / orphaned spans across microservice hops or async Kafka events | Middleware strips `traceparent`, custom HTTP client omits OTel transport wrapper, or Kafka producer drops headers | Single user transaction splinters into disconnected root traces, preventing root-cause debugging | Mandate OTel instrumentation interceptors in all Golden Path templates; run CI contract checks verifying `traceparent` injection across HTTP/gRPC/Kafka wrappers. | High |
| `P0-02` | Failing or slow outlier traces dropped under load | Collector falls back to naive head-only sampling or inconsistent hashing splits spans of one `TraceID` across different collector replicas | Incident responders lack traces for active `5xx` or `> 1000ms` latency spikes | Enforce `TraceID` consistent-hash routing ahead of the 30s stateful tail-sampling collector (`P0-02`); page platform SRE if collector ring-buffer eviction rate exceeds 1%. | High |
| `Case 01` | Child span appears chronologically earlier than parent span | Worker node NTP/Chrony clock drift causes child node monotonic/wall clock to trail parent node (`-500ms`) | Distorted waterfall timelines and negative latency calculations in trace viewer | Enable NTP/Chrony drift alerting across Kubernetes nodes; apply trace-viewer clock-skew normalization anchored on synchronous parent-send/child-receive bounds. | Low |
| `TRC-PII-01` | Raw SQL literals or `Authorization` tokens stored in span attributes | ORM or HTTP middleware captures unmasked query parameters or header maps on error spans | Credentials or customer PII exposed to every engineer viewing distributed traces | Enforce collector-tier attribute scrubbing (strip `Authorization`/`Cookie`, parameterize SQL literals, mask email/PAN regexes) before Tempo/ClickHouse persistence. | Critical |
| `TRC-OOM-01` | Tail-sampling OTel Collector OOMs during high-QPS traffic surge | Heavy traffic spike inflates active `TraceID` map inside 30s in-memory buffer past container memory limit | Collector crash-loops and drops in-flight spans cluster-wide | Size collector `memory_limiter` with circuit-breaking drop-normal fallback (preserving `ERROR` spans first) and scale stateful collector shards horizontally via HPA. | High |
