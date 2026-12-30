# Architecture Decision Records (ADRs) — `mesh`

> Documents architectural decisions directly observable in `src/features/mesh/`, `src/app/compose_network.go`, and migrations. Historical design discussions not present in the repository are marked accordingly.

---

## ADR-001: Stateless Live Read Model (No Mesh State Tables)

- **Status:** Accepted (observed in `src/features/mesh/context.yml` and `src/features/mesh/database/migrations/`)
- **Context:** `mesh` surfaces Istio control-plane health, namespaces, workloads, services, endpoints, routes, and traffic metrics from live Kubernetes and Prometheus APIs. Historical ADR rationale beyond `context.yml` deviations is not documented in code.
- **Decision:** Persist only two tables under schema `mesh`:
  1. `mesh.platform_settings` — global singleton storing query limits (`request_timeout_seconds`, `max_items`, `default_window_seconds`, `max_window_seconds`, `window_choices_minutes`).
  2. `mesh.outbox` — tenant-scoped audit outbox recording enrollment and settings changes.
- **Consequences:** Read endpoints always reflect live cluster state with no cache-staleness drift, at the cost of live Kubernetes/Prometheus dependency (`503` when unreachable) and explicit truncation flags when `max_items` is exceeded.

---

## ADR-002: Synchronous Namespace Enrollment with Pre-Patch Audit Record

- **Status:** Accepted (observed in `src/features/mesh/context.yml`, `mesh.router.go`, and `mesh.enrollment.service.go`)
- **Context:** `context.yml` records three explicit deviations from general API conventions:
  1. `POST /namespaces/{namespace}/validate` keeps `/validate` instead of `:validate`.
  2. Enroll and unenroll execute synchronous namespace label patches and return `200`, not `202`.
  3. Settings live in a global singleton without `tenant_id`, written by `PlatformAdmin` only.
- **Decision:**
  1. Enforce `IdempotencyMiddleware.WrapRequired` and `PlatformAdmin` check on `/enroll` and `/unenroll`, plus `confirmNamespace == namespace` on enroll.
  2. Fail closed with `MESH-PROTECTED-NAMESPACE` or `MESH-APPROVAL-REQUIRED` when targeting protected namespaces or approval-gated environments.
  3. Write the audit event to `mesh.outbox` *before* sending the Kubernetes server-side apply patch (`types.ApplyPatchType`, `fieldManager: "idp-mesh"`).
- **Consequences:** Operators cannot execute an un-audited enrollment if Postgres is down. Conversely, if the Kubernetes patch fails after the outbox insert commits, the outbox retains an event for the failed attempt (no distributed rollback). Note also that `MeshModule.Lifecycles()` returns `nil`, so outbox relaying relies on an external relay for `cdc_mesh` (none is wired inside `src/app/compose_messaging.go` or `mesh.module.go`).

---

## ADR-003: Hardened Cluster & Prometheus Adapters with Fail-Closed Limits

- **Status:** Accepted (observed in `mesh.kubernetes.cluster.adapter.go` and `mesh.prometheus.telemetry.adapter.go`)
- **Context:** All live reads hit external Kubernetes API servers or Prometheus HTTP endpoints and must respect operator-configured timeouts, byte limits, and SSRF redirect blocks.
- **Decision:**
  1. Wrap both `KubernetesClusterAdapter` and `PrometheusTelemetryAdapter` calls with `resilience.ResilienceExecutor` and `instrument.ClientSpan`.
  2. Reject HTTP redirects in Prometheus `boundedTransport` and cap response bodies with `http.MaxBytesReader(..., cfg.Mesh.MaxResponseBytes)`.
  3. Require saved `mesh.platform_settings` on every adapter call; unsaved settings return `409 Conflict` rather than falling back to hardcoded defaults.
  4. Resolve cross-feature `PlatformLimits` for `centralized-observability` lazily per call via `NewObservabilityMeshLimits` (`src/app/bridges/observability__mesh.bridge.go`), failing closed if `MeshModule` is `nil`.
- **Consequences:** No unconfigured defaults mask missing operator setup, and outbound requests have bounded timeouts, response sizes, and trace propagation.

---

## Appendix A: Runtime Call Stacks

### A.1 Mesh Read & Topology Stack

```text
buildNetworkModules() [src/app/compose_network.go]
 └─► MeshModule.RegisterRoutes(mux) [src/features/mesh/mesh.module.go]
      └─► MeshRouter.route() [mesh.router.go] (RBAC infrastructure:read + TracedHandler)
           └─► MeshHandler [mesh.rest.handler.go] (Decode path/query, PaginateSlice, ETag on Service)
                └─► MeshService [mesh.service.go / mesh.overview.service.go / mesh.catalog.service.go / mesh.traffic.service.go]
                     ├─► KubernetesClusterAdapter [mesh.kubernetes.cluster.adapter.go]
                     │    └─► PostgresRepositoryAdapter.Limits() -> mesh.platform_settings
                     └─► PrometheusTelemetryAdapter [mesh.prometheus.telemetry.adapter.go]
                          └─► boundedTransport (no redirects, MaxBytesReader) -> istio_requests_total
```

### A.2 Namespace Enrollment Stack

```text
POST /api/v1/clusters/{clusterId}/mesh/namespaces/{namespace}/enroll
 └─► RBACMiddleware (infrastructure:write) -> IdempotencyMiddleware.WrapRequired -> MeshHandler.Enroll
      └─► MeshService.Enroll -> MeshService.change [mesh.enrollment.service.go]
           ├─► guardChange (PlatformAdmin, visible namespace, not protected, no approval env, Istio installed)
           ├─► PostgresRepositoryAdapter.Record -> mesh.outbox (mesh.namespace.enroll.v1)
           └─► KubernetesClusterAdapter.LabelNamespace (ApplyPatchType, fieldManager="idp-mesh")
```
