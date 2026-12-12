# Centralized Observability: Diagrams

Logs, metrics and tracing are one feature: `centralized-observability`.

---

## Logs

Target pipeline diagrams for `centralized-observability` (logs) grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

---

### 1. End-to-End Log Capture, DLP Sanitization, Buffering & Indexing Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Pod as "Workload Pod (stdout/stderr)"
    participant CRI as "containerd / Kubelet CRI"
    participant Agent as "Node Log DaemonSet (FluentBit / Vector)"
    participant DLP as "DLP Redaction Filter"
    participant Limiter as "Tenant Rate Limiter & Queue (Kafka / Redis)"
    participant Hot as "Hot Search Store (OpenSearch / Loki SSD)"
    participant Archive as "Warm / Cold Object Storage (S3 Parquet / Glacier)"

    Pod->>CRI: "Write JSON or raw log line"
    CRI->>Agent: "Tail container log file"
    Agent->>Agent: "Enrich K8s metadata (Namespace, PodName, App, TenantID) + JSON parse"
    alt "Node Ring Buffer > 80%"
        Agent->>Agent: "Apply local disk queue backpressure"
    end
    Agent->>DLP: "Forward batch to Collector Gateway"
    DLP->>DLP: "Scan PAN, SSN, Bearer/JWT, Passwords -> [REDACTED_SECRET]"
    DLP->>Limiter: "Evaluate tenant/service quota (e.g. <= 10 MB/s)"
    alt "Quota Exceeded"
        Limiter->>Limiter: "Drop DEBUG first; preserve WARN/ERROR + emit throttle notice"
    end
    Limiter->>Hot: "Route to tenant index logs-<tenant>-YYYY.MM.DD (searchable < 3s)"
    Hot->>Archive: "Nightly Cron: 7d Hot -> 30d Warm Parquet -> 365d Cold Archive"
```

---

### 2. Ingestion Protection & Tenant Isolation Pipeline

```mermaid
flowchart TD
    Stdout["Pod /dev/stdout & /dev/stderr"] --> Parse{"Valid JSON?"}
    Parse -- "Yes" --> Extract["Extract level, message, trace_id, span_id"]
    Parse -- "No" --> Envelope["Wrap in { raw: log_line, level: UNKNOWN }"]
    Extract --> DLPCheck{"DLP Secret/PII Match? (P0-01)"}
    Envelope --> DLPCheck
    DLPCheck -- "Yes" --> Mask["Replace bytes with [REDACTED_SECRET] + Audit Metric"]
    DLPCheck -- "No" --> QuotaCheck{"Exceeds Tenant Quota?"}
    Mask --> QuotaCheck
    QuotaCheck -- "Yes" --> Shed["Drop DEBUG, keep WARN/ERROR + Emit Throttle Marker"]
    QuotaCheck -- "No" --> IndexWrite["Write to logs-<tenant>-YYYY.MM.DD (P0-02)"]
    Shed --> IndexWrite
    QueryReq["Portal Log Query"] --> InjectTenant["Inject tenant_id == :requester_tenant_id (unless SecOps)"]
    InjectTenant --> IndexWrite
```

---

## Metrics

Target architecture diagrams for `centralized-observability` (metrics) grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

---

### 1. Scrape, Cardinality Guard, Remote-Write Compaction & Alerting Flow

```mermaid
sequenceDiagram
    autonumber
    participant Pod as "Workload Pod (/metrics)"
    participant Agent as "Prometheus Scrape Agent (15s)"
    participant Guard as "Cardinality Guard & Tenant Quota"
    participant TSDB as "HA TSDB (Thanos / Mimir / VictoriaMetrics)"
    participant Eval as "PromQL Alert Evaluator (30s)"
    participant AM as "Alertmanager / Incident Management"

    Agent->>Pod: "Scrape /metrics via ServiceMonitor (timeout: 10s)"
    alt "Pod GC pause > 10s (Case 01)"
        Agent-->>Agent: "Increment scrape_samples_failed; emit up == 0 metric"
    else "200 OK metrics payload"
        Agent->>Guard: "Apply metric_relabel_configs"
        Guard->>Guard: "Drop forbidden labels (user_id, request_id, ip_address)"
        Guard->>Guard: "Check active series <= 10,000 tenant quota (P0-01)"
        Guard->>TSDB: "Remote-write accepted samples"
        TSDB->>TSDB: "Downsample background jobs: 15s (15d) -> 5m (90d) -> 1h (13mo)"
    end

    loop "Every 30s"
        Eval->>TSDB: "Evaluate PromQL rules"
        alt "Threshold breached continuously >= 2m (P0-02)"
            Eval->>AM: "Transition PENDING -> FIRING alert webhook"
        else "Transient spike resolved < 2m"
            Eval-->>Eval: "Reset to OK (zero noisy page)"
        end
    end
```

---

### 2. Cardinality Protection & Multi-Resolution Storage Architecture

```mermaid
flowchart TD
    Targets["K8s Endpoints (ServiceMonitor / PodMonitor)"] --> Collector["Prometheus Scrape Agent (15s interval)"]
    Collector --> DropLabels["Drop Unbounded Labels (user_id, request_id, ip_address)"]
    DropLabels --> Quota{"Active Series <= Tenant Quota?"}
    Quota -- "No (> 10,000)" --> RejectWrite["Reject Sample + Raise TSDB_QUOTA_EXCEEDED Alert"]
    Quota -- "Yes" --> RemoteWrite["HA Remote-Write Receiver"]
    RemoteWrite --> RawTier["Raw 15s Resolution (Retain 15 Days)"]
    RawTier --> MidTier["5m Downsampled Rollup (Retain 90 Days)"]
    MidTier --> LongTier["1h Downsampled Rollup (Retain 13 Months)"]
```

---

## Tracing

Target pipeline diagrams for `centralized-observability` (tracing) grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-observability/business-logic.md).

---

### 1. W3C Propagation, Tail-Based Sampling & Sanitized Persistence Flow

```mermaid
sequenceDiagram
    autonumber
    participant Client as "External Caller"
    participant GW as "API Gateway"
    participant SvcA as "Service A (gRPC / HTTP)"
    participant Broker as "Kafka / Async Queue"
    participant SvcB as "Service B Consumer"
    participant Collector as "OTel Tail-Sampling Collector (30s Buffer)"
    participant Tempo as "Grafana Tempo / ClickHouse"

    Client->>GW: "Inbound HTTP Request (no traceparent)"
    GW->>GW: "Generate 128-bit TraceID + Root SpanID"
    GW->>SvcA: "Forward request + W3C traceparent/tracestate"
    SvcA->>Collector: "Emit child spans asynchronously (OTLP gRPC)"
    SvcA->>Broker: "Publish event with injected traceparent header"
    Broker->>SvcB: "Consume event + extract traceparent (async child span)"
    SvcB->>Collector: "Emit consumer spans asynchronously"

    Collector->>Collector: "Hold spans in 30s TraceID Ring Buffer"
    alt "Any span ERROR / 5xx OR total latency > 1000ms (P0-02)"
        Collector->>Collector: "Redact SQL/Auth/PII attributes + enrich K8s metadata"
        Collector->>Tempo: "Keep 100% Trace via OTLP batch (1000 spans / 5s)"
    else "Fast & Healthy Trace"
        Collector->>Tempo: "Keep ~5% probabilistic sample; drop remaining 95%"
    end
    Collector-->>Collector: "Emit RED Service Graph metrics to Centralized Metrics"
```

---

### 2. Stateful Collector Buffering & Scrubbing Pipeline

```mermaid
flowchart TD
    Ingest["OTLP gRPC Receiver"] --> Route["TraceID Consistent Hash Router"]
    Route --> Buffer["30s Stateful Ring Buffer (Tail Sampler)"]
    Buffer --> ErrorCheck{"status == ERROR or 5xx?"}
    ErrorCheck -- "Yes" --> Keep["Retain 100% Trace"]
    ErrorCheck -- "No" --> LatencyCheck{"Duration > 1000ms?"}
    LatencyCheck -- "Yes" --> Keep
    LatencyCheck -- "No" --> Prob{"5% Probabilistic Roll or X-Force-Trace?"}
    Prob -- "Drop" --> Discard["Discard Normal Trace (Keep RED Metric Counter)"]
    Prob -- "Keep" --> Keep
    Keep --> Scrub["Scrub Auth Headers, Parameterize SQL, Mask PII"]
    Scrub --> Enrich["Inject K8s Pod/Deployment Metadata"]
    Enrich --> Export["Batch Export (1000 spans / 5s) -> Tempo / ClickHouse"]
```
