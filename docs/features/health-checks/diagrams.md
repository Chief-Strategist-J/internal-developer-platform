# Health Checks: Architectural & Runtime Diagrams

> Documents the probe-exempt ingress path, OTel handler tracing, and readiness decision flow for `health-checks` (`2026-12-07`).

---

## 1. Liveness & Readiness Runtime Call Stack

```mermaid
flowchart TD
    KUBE["kubelet / Load Balancer Probe (GET /healthz, /livez, /readyz)"] --> CC["ContractChain (recover -> cors -> MaxBytesReader)"]
    CC --> EXEMPT["rejectChainViolations (Health Probe Bypass for preAuthLimiter)"]
    EXEMPT --> RTR["HealthCheckRouter.registerHealthGET"]
    RTR -->|"Method != GET"| MNA["405 Method Not Allowed"]
    RTR -->|"Method == GET"| HDL["HealthCheckHandler (HandleLiveness / HandleReadiness / HandleSystemHealth)"]
    HDL --> SVC["HealthCheckService (CheckLiveness / CheckReadiness / EvaluateSystemHealth)"]
    SVC -->|"Healthy"| OK200["200 OK (JSON Envelope)"]
    SVC -->|"Unhealthy / Unready"| ERR503["503 DEPENDENCY_UNAVAILABLE"]
```

---

## 2. System Health Aggregation Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Probe as "Platform Monitor"
    participant Handler as "HealthCheckHandler.HandleSystemHealth"
    participant Svc as "HealthCheckService"
    participant Adapter as "MemoryHealthCheckerAdapter"

    Probe->>Handler: "GET /api/v1/health"
    Handler->>Svc: "EvaluateSystemHealth(ctx)"
    Svc->>Adapter: "Inspect Dependency Checkers"
    Adapter-->>Svc: "SystemHealthReport (Status)"
    alt "report.Status == UNHEALTHY"
        Handler-->>Probe: "503 DEPENDENCY_UNAVAILABLE"
    else "Healthy / Degraded"
        Handler-->>Probe: "200 OK (report)"
    end
```
