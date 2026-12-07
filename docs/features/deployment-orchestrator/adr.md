# Architecture Decision Records (ADRs) — `deployment-orchestrator`

---

## ADR-001: Parallel Pre-Deploy Safety Gates, Ecosystem Hooks, & Live Kubernetes Rollouts

- **Status:** Accepted
- **Context:** End-to-end service deployments require coordinated admission verification across multiple independent domains (image security scanning, policy-as-code admission, workload identity verification, and governance hooks) prior to applying workloads to live Kubernetes clusters.
- **Decision:**
  1. Compose `ParallelGateRunnerAdapter` (`gate_and_rollout.adapter.go`) combining `SecurityGateBridgeAdapter`, `PolicyGateBridgeAdapter`, and `IdentityGateBridgeAdapter` wired via root composition bridges (`orchestrator__imagesecurity`, `orchestrator__policy`, `orchestrator__identity`, `orchestrator__governance`).
  2. Orchestrate execution phases (`StartDeployment` -> `executeDeploymentPipeline` -> `executeRolloutAndFinalize`) inside `DeploymentOrchestratorService` (`deployment-orchestrator.service.go`).
  3. Apply live cluster workloads through `LiveKubernetesRolloutAdapter` (`deployment-orchestrator.module.go` / `gate_and_rollout.adapter.go`) with explicit liveness/readiness probes.
- **Consequences:** Pre-deploy gate failures short-circuit rollouts deterministically with recorded failure reasons before touching Kubernetes state.

---

## ADR-002: Resilience & Contract Hardening (`resilience.NewHTTPClient`, `<=30L`, `<=5p`, `context.yml`)

- **Status:** Accepted (`2026-12-07`, Issues `#130`, `#132`, `#134`, Commits `da816c0`, `5be28aa`, `b28f9b1`)
- **Context:** Outbound HTTP adapters in `gate_and_rollout.adapter.go` required unified hardened HTTP transports (`I-146`), while routers/handlers/services required `<=30L`/`<=5p`, `VerifyPrincipalMatch`, typed error envelopes, and `context.yml` parity.
- **Decision:**
  1. Migrate HTTP transports in `gate_and_rollout.adapter.go` onto `resilience.NewHTTPClient` with explicit timeout and redirect blocking (`5be28aa`).
  2. Enforce `RBACMiddleware` + `IdempotencyMiddleware.WrapRequired(constants.EndpointDeployments, ...)` on `POST /api/v1/deployments` (`deployment-orchestrator.router.go`) and refactor pipeline helpers to `<=30L`/`<=5p` (`b28f9b1`).
  3. Maintain `src/features/deployment-orchestrator/context.yml` declarations (`da816c0`).
- **Consequences:** All orchestration gates and rollout adapters share bounded timeouts, redirect SSRF protections, and fail-closed idempotent API behavior.

---

## Appendix A: Runtime Call Stacks

### A.1 Deployment Execution Pipeline (`POST /api/v1/deployments`)

```text
main() [src/main.go]
 └─► ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
      ├─► recoverMiddleware -> corsMiddleware -> rejectChainViolations (406 / 415 / rate / header bytes) -> MaxBytesReader
      └─► DeploymentOrchestratorRouter.RegisterRoutes(mux) [deployment-orchestrator.router.go]
           ├─► RBACMiddleware.RequirePermission(..., authz.ActionWrite, ...)
           └─► IdempotencyMiddleware.WrapRequired(constants.EndpointDeployments, ...) [PostgresIdempotencyStore]
                └─► DeploymentOrchestratorHandler.HandleCreateDeployment [deployment-orchestrator.rest.handler.go]
                     └─► DeploymentOrchestratorService.StartDeployment [deployment-orchestrator.service.go]
                          └─► executeDeploymentPipeline
                               ├─► EcosystemBridgeAdapter.PreDeployHook (orchestrator__governance.bridge.go)
                               ├─► ParallelGateRunnerAdapter (fan-out concurrent gates):
                               │    ├─► SecurityGateBridgeAdapter (orchestrator__imagesecurity.bridge.go)
                               │    ├─► PolicyGateBridgeAdapter (orchestrator__policy.bridge.go)
                               │    └─► IdentityGateBridgeAdapter (orchestrator__identity.bridge.go)
                               └─► executeRolloutAndFinalize
                                    ├─► LiveKubernetesRolloutAdapter [gate_and_rollout.adapter.go]
                                    └─► EcosystemBridgeAdapter.PostDeployHook -> Persist DeploymentRun
```

### A.2 Deployment Read & Listing Stack (`GET /api/v1/deployments`, `GET /api/v1/deployments/{id}`)

```text
ContractChain -> RBACMiddleware.RequirePermission(..., authz.ActionRead)
 └─► DeploymentOrchestratorHandler.HandleListDeployments / HandleGetDeploymentByID
      └─► DeploymentOrchestratorService.ListRuns / GetRun(ctx, tenantID, runID)
```
