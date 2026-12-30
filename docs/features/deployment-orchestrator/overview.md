# Deployment Orchestrator — Single-Command Release Pipeline

## Purpose & Scope

`deployment-orchestrator` is the single-command ingress (`POST /api/v1/deployments`, `GET /api/v1/deployments`, `GET /api/v1/deployments/{id}`) that turns a developer's container image digest and service metadata into a policy-checked, security-scanned, and observable Kubernetes rollout without requiring raw manifests.

## Core Business Flow

1. **Ingress & Identity Binding:**
   - Extracts `tenant_id`, `service_name`, `namespace`, `environment`, `image_repository`, `image_digest` (`sha256:<64-hex>`), `port`, `replicas`, `strategy`, and optional caller attribution (`session_id`, `repository_id`, `ref`, `agent_id`, `delegating_subject`).
   - Enforces `VerifyPrincipalMatch` so `tenant_id` matches the authenticated JWT tenant (`403 TENANT_MISMATCH` otherwise).
2. **Synchronous Parallel Pre-Deploy Gates:**
   - **Image Security (`image-security`):** Verifies the image digest is scanned and admitted (no unwaived critical vulnerabilities).
   - **Policy as Code (`policy-as-code`):** Evaluates workload admission policies and active exceptions.
   - **Identity Gate (`identity-integration`):** Enforces ID-05 caller/session/agent attribution when configured.
   - **Ecosystem Governance (`OrchestratorEcosystemBridge`):** Evaluates `platform-regime` compliance, `disaster-recovery` fencing, `automated-rollback` (`RB-05` SHA freeze & `RB-06` breaker), and `health-checks` readiness.
3. **Provisioning & Live Rollout:**
   - Reconciles the Kubernetes `Namespace`, `Deployment`, and `Service` via `LiveKubernetesRolloutAdapter` (`k8s.io/client-go`).
   - Runs post-deploy governance hooks (`environment-management`, `self-service-provisioning`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, `deployment-strategies`, `autoscaling`, `cost-allocation`).
4. **State Persistence & Audit:**
   - Persists each `drun_*` run record and per-stage `StageResult` (`PASSED`, `BLOCKED`, `FAILED`, `QUEUED`) in `deployment_orchestrator.deployment_runs`.

## Key Invariants

- **Fail-Closed Gates:** Any nil, erroring, or unconfigured security/policy/governance bridge blocks deployment (`403`/`422`/`503`) rather than allowing unverified workloads into the cluster.
- **Digest-Only Images:** `image_digest` must match `^sha256:[0-9a-f]{64}$`; mutable tags are rejected.
- **Tenant Isolation:** Every run is tenant-scoped (`do_runs_tenant_id_uq`) and only visible to principals matching `tenant_id`.

## Current Composition & Extended Pipeline

Verified against `src/app/compose.go:363-392`, `src/app/compose_build.go`, `src/features/deployment-orchestrator/deployment-orchestrator.module.go`, `deployment-orchestrator.router.go`, and `context.yml`:

- **Build modes & image tags:** `resolveImageBuilder` (`src/app/compose_build.go`) selects `host` (`OrchestratorImageBuilder`) or `isolated` (`OrchestratorIsolatedBuilder`, requiring a configured `NetworkPolicy`) when `build.server_enabled` is true and `build.Validate(cfg.Environment)` succeeds; otherwise it fails closed (`nil`). `CIBuild` is wired via `OrchestratorCIBuilder`. `AllowImageTags` is enabled only for non-empty local/dev environments (`src/app/compose.go:374`).
- **Additional wired bridges:** `StrategyPlans`, `DockerRuntime` (`OrchestratorDockerBridge`), `AppSource` (`OrchestratorAppSourceBridge`), `RegistryLookup` (`OrchestratorRegistryLookupBridge`), and `AppAudit` (`OrchestratorAppAuditBridge`). `OrchestratorEcosystemBridge` also includes `Rollback` and `SLO` alongside `Regime`, `DR`, `Health`, `Catalog`, `Environment`, `Provisioning`, `Workload`, `GitOps`, `Strategies`, `Autoscaling`, and `Cost`.
- **Extended routes & events:** Beyond `/api/v1/deployments`, the router registers app catalog, environment, approval, settings, workload, build-option, and build endpoints (`deployment-orchestrator.router.go`). Outbox events are relayed via `Broker` (`deployment_orchestrator.outbox`, tested by `src/app/outbox_relay_wiring_test.go`).
- **Server deployments:** Bare-metal/VM server deployments live in the separate `server-deployment` module wired in `src/app/compose.go:151` (`src/app/compose_server_deployment.go`).
