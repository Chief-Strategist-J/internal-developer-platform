# Deployment Orchestrator: Failure Modes & Recovery Catalog

> Failure modes covering parallel pre-deploy gates, Kubernetes rollout adapters, HTTP client transport safety, and idempotency guarantees (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **DO-01** | Parallel admission gate blocks deployment | Image vulnerability scan (`orchestrator__imagesecurity`), policy rule (`orchestrator__policy`), or workload identity check (`orchestrator__identity`) fails | `executeDeploymentPipeline` transitions `DeploymentRun` via `failRun` without modifying Kubernetes cluster state. | Inspect `failure_reason` in `GET /api/v1/deployments/{id}`, resolve CVE/policy/identity block, and re-submit with fresh `Idempotency-Key`. | P1 |
| **DO-02** | Governance or bridge transport unavailable | Bridge disabled or downstream HTTP endpoint triggers `resilience.NewHTTPClient` timeout / redirect block (`5be28aa`) | Deployment fails closed (`503`/`500`) prior to cluster rollout. | Verify dependent feature module health (`/api/v1/health`) and bridge enablement flags. | P1 |
| **DO-03** | Live Kubernetes rollout timeout / readiness failure | `LiveKubernetesRolloutAdapter` fails apply or pod fails `/health` readiness probe | `executeRolloutAndFinalize` records `FAILED` status; rollout halts. | Check Kubernetes pod events and `/health` probe logs; roll back image tag or fix workload manifest. | P0 |
| **DO-04** | Duplicate concurrent `POST /api/v1/deployments` | Retry storm or double webhook dispatch | `IdempotencyMiddleware.WrapRequired` returns original `DeploymentRun` result or `409 Conflict` on mismatched payload. | Preserve same `Idempotency-Key` only for identical retries; never mutate payload under reused key. | P2 |
