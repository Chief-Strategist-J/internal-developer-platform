# Centralized Logs: Architectural & Runtime Diagrams

Target pipeline diagrams for `centralized-logs` grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/centralized-logs/business-logic.md).

---

## 1. End-to-End Log Capture, DLP Sanitization, Buffering & Indexing Sequence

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

## 2. Ingestion Protection & Tenant Isolation Pipeline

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
