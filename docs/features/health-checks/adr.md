# Architecture Decision Records (ADRs) — `health-checks`

---

## ADR-001: Probe-Exempt Ingress Health Endpoints & Dependency Readiness Checks

- **Status:** Accepted
- **Context:** Kubernetes liveness/readiness probes and load balancer health checks must execute with low overhead and must remain exempt from pre-auth rate limiting (`rejectChainViolations` in `http_chain.middleware.go`) and RBAC token walls while accurately reporting downstream dependency health.
- **Decision:**
  1. Register unauthenticated `GET` routes via `HealthCheckRouter.RegisterRoutes` (`health-checks.router.go`) for `EndpointHealthz`, `EndpointLivez`, `EndpointReadyz`, `EndpointHealthLive`, and `EndpointHealthReady`.
  2. Delegate probe evaluation to `HealthCheckService` (`CheckLiveness`, `CheckReadiness`, `EvaluateSystemHealth` in `health-checks.service.go`) returning HTTP `200` on healthy state or `503 DEPENDENCY_UNAVAILABLE` when degraded/unhealthy.
  3. Expose `HealthBridgeProvider` from `HealthChecksModule` (`health-checks.module.go` / `index.go`).
- **Consequences:** Orchestrator probes never fail due to RBAC headers or ingress rate-limiter throttling while surfacing real dependency degradation cleanly via `503`.

---

## ADR-002: Function Size / Signature Hardening & `context.yml` Contract Parity

- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#134`, Commits `da816c0`, `b28f9b1`)
- **Context:** Platform contract compliance gates require every Go function to remain `<=30` lines and `<=5` parameters (`LEN-30`, `PARAM-5`), alongside complete `context.yml` capability/ingestion declarations (`DC-10`/`DC-11`/`DC-12`/`DC-18`).
- **Decision:**
  1. Refactor helper functions across `health-checks` (`registerHealthGET`, `observability.WithSpan` wrappers) to strictly `<=30L` and `<=5p` (`b28f9b1`).
  2. Synchronize `src/features/health-checks/context.yml` with active ingress contracts and zero-persistence declarations (`da816c0`).
- **Consequences:** Probe handlers maintain uniform OTel Tier-2 spans (`health.handler.liveness`, `health.handler.readiness`, `health.handler.system_health`) and pass static contract gates.

---

## Appendix A: Runtime Call Stacks

### A.1 Kubernetes Liveness / Readiness Probe Call Stack (`GET /healthz`, `/livez`, `/readyz`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      ├─► recoverMiddleware -> corsMiddleware
      ├─► rejectChainViolations (health probe paths bypass preAuthLimiter)
      └─► HealthCheckRouter.RegisterRoutes(mux) [health-checks.router.go]
           └─► registerHealthGET (method check GET only, RBAC-exempt for platform probes)
                └─► HealthCheckHandler.HandleLiveness / HandleReadiness / HandleSystemHealth [health-checks.rest.handler.go]
                     ├─► observability.WithSpan("health.handler.liveness|readiness|system_health")
                     └─► HealthCheckService.CheckLiveness / CheckReadiness / EvaluateSystemHealth [health-checks.service.go]
                          └─► Returns 200 OK or 503 DEPENDENCY_UNAVAILABLE
```
