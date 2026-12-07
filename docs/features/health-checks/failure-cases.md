# Health Checks: Failure Modes & Recovery Catalog

> Failure modes covering Kubernetes liveness/readiness probes and dependency degradation handling (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **HC-01** | Readiness returns `503` (`service is unready`) | Downstream DB, Redis, or feature lifecycle reports unready (`CheckReadiness == false`) | Load balancer drains pod out of service endpoints without restarting container unnecessarily. | Inspect `/api/v1/health` component breakdown and restore failing dependency. | P1 |
| **HC-02** | Liveness returns `503` (`service is dead`) | Process watchdog / internal deadlock triggered `CheckLiveness == false` | Orchestrator restarts pod after `failureThreshold` exceeded. | Capture goroutine dump / OTel trace prior to eviction. | P0 |
| **HC-03** | Wrong HTTP verb on probe (`405`) | Client issues `POST` or `HEAD` outside `GET` route contract | `registerHealthGET` returns `405 Method Not Allowed`. | Configure probe / monitor exclusively with HTTP `GET`. | P3 |
