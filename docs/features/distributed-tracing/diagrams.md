# Distributed Tracing: Architectural & Runtime Diagrams

Target pipeline diagrams for `distributed-tracing` grounded in [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/distributed-tracing/business-logic.md).

---

## 1. W3C Propagation, Tail-Based Sampling & Sanitized Persistence Flow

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

## 2. Stateful Collector Buffering & Scrubbing Pipeline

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
