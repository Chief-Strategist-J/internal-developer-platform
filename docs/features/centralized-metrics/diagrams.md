# Centralized Metrics: Architectural & Runtime Diagrams

Target architecture diagrams for `centralized-metrics` grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-metrics/business-logic.md).

---

## 1. Scrape, Cardinality Guard, Remote-Write Compaction & Alerting Flow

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

## 2. Cardinality Protection & Multi-Resolution Storage Architecture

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
