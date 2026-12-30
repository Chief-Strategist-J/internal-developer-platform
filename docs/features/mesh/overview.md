# Service Mesh (`mesh`) — Istio Read Model & Namespace Enrollment

## Purpose & Scope

`mesh` provides the live read model over Istio control-plane deployments, enrolled namespaces, workloads, services, endpoints, routes, topology, and request telemetry, plus explicit `PlatformAdmin`-only namespace sidecar enrollment and platform-wide query limits.

- **Public module surface:** `src/features/mesh/mesh.module.go` (`MeshModule`) and `src/features/mesh/index.go`.
- **Exposed cross-feature methods:** `ReadyEndpoints`, `CheckNamespace`, and `PlatformLimits` (`src/features/mesh/context.yml` lists `ReadyEndpoints` and `PlatformLimits`; `CheckNamespace` is also consumed by `src/app/bridges/routing__mesh.bridge.go`).
- **OpenAPI contract:** `src/api/contracts/openapi/mesh/v1/openapi.yaml` (21 path entries, 22 HTTP operations).
- **Frontend module:** `typescript-modules/src/features/mesh/` (UI views for data, namespaces, services, settings, and main mesh view, plus `context.yml`, `adapter/`, `controller/`, `state/`, `models/`, and `tests/mesh.controller.test.ts`).

## REST Surface (`src/features/mesh/internal/api/rest/v1/mesh.router.go`)

Every route requires `authz.ResourceInfrastructure` (`ActionRead` for `GET`, `ActionWrite` for `POST`/`PUT`). All routes are wrapped with `instrument.TracedHandler`.

| Method & Path | Handler / Service | Guard Notes |
|---|---|---|
| `GET /api/v1/clusters/{clusterId}/mesh` | `MeshService.Overview` | Reports `truncated` when cluster lists return a `Continue` token. |
| `GET /api/v1/clusters/{clusterId}/mesh/status` | `MeshService.Status` | Reads control-plane and ingress-gateway Deployments. |
| `GET /api/v1/clusters/{clusterId}/mesh/version` | `MeshService.Version` | Control-plane tag + sidecar proxy version counts. |
| `GET /api/v1/clusters/{clusterId}/mesh/capabilities` | `MeshService.Capabilities` | Checks installation, ingress gateway, Prometheus availability, and `enrollBlockedBy`. |
| `GET /api/v1/clusters/{clusterId}/mesh/control-plane` | `MeshService.ControlPlane` | Requires Istio installed (`409` otherwise). |
| `GET /api/v1/clusters/{clusterId}/mesh/namespaces` | `MeshService.Namespaces` | Signed cursor pagination (`middleware.PaginateSlice`). |
| `GET /api/v1/clusters/{clusterId}/mesh/workloads` | `MeshService.Workloads` | Optional `?namespace=`; signed cursor pagination. |
| `GET /api/v1/clusters/{clusterId}/mesh/services` | `MeshService.Services` | Optional `?namespace=`; signed cursor pagination. |
| `GET /api/v1/clusters/{clusterId}/mesh/topology` | `MeshHandler.Topology` | Optional `?window=` (positive seconds). |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}` | `MeshHandler.Service` | Sets `ETag` from Kubernetes `resourceVersion`. |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/versions` | `MeshService.Versions` | Groups backing pods and matches `DestinationRule` subsets. |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/endpoints` | `MeshService.Endpoints` | Reads `discovery.k8s.io/v1` `EndpointSlices`. |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/routes` | `MeshService.Routes` | Matches `VirtualService` and `DestinationRule` objects in visible namespaces. |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/dependencies` | `MeshService.Dependencies` | Outbound Istio request flows (`reporter="source"`). |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/callers` | `MeshService.Callers` | Inbound Istio request flows (`reporter="destination"`). |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/traffic` | `MeshService.Traffic` | RPS, error ratio (5xx or response code `"0"`), and breakdown by response code. |
| `GET /api/v1/clusters/{clusterId}/mesh/services/{id}/health` | `MeshService.Health` | Computes `HEALTHY`, `DEGRADED`, or `UNHEALTHY` from ready endpoints + telemetry. |
| `POST /api/v1/clusters/{clusterId}/mesh/namespaces/{namespace}/validate` | `MeshHandler.Validate` | Returns `valid` + `findings` (`MESH-NOT-INSTALLED`, `MESH-PROTECTED-NAMESPACE`, `MESH-APPROVAL-REQUIRED`, `MESH-RESTART-REQUIRED`). |
| `POST /api/v1/clusters/{clusterId}/mesh/namespaces/{namespace}/enroll` | `MeshHandler.Enroll` | `IdempotencyMiddleware.WrapRequired`; closed JSON body `{confirmNamespace}`; `PlatformAdmin` only; returns `200`. |
| `POST /api/v1/clusters/{clusterId}/mesh/namespaces/{namespace}/unenroll` | `MeshHandler.Unenroll` | `IdempotencyMiddleware.WrapRequired`; `PlatformAdmin` only; returns `200`. |
| `GET /api/v1/mesh/settings` | `MeshService.PlatformSettings` | Readable by any principal with `infrastructure:read`. |
| `PUT /api/v1/mesh/settings` | `MeshHandler.SaveSettings` | Closed JSON body; `PlatformAdmin` only; optimistic `version` check. |

## Core Business Flow

1. **Cluster & Tenant Scoping:**
   - Every cluster-scoped call checks `scope.ClusterID` against `cfg.Mesh.ClusterIDs` (`404` otherwise).
   - Non-platform principals only see namespaces whose `app.kubernetes.io/tenant` label (configured via `cfg.Kubernetes.ClusterInfo.TenantLabelKey`) matches `scope.TenantID`. Missing or hidden services/namespaces return `404`.
2. **Live Read Model & Telemetry:**
   - Reads Kubernetes `Deployments`, `Namespaces`, `Pods`, `Services`, `EndpointSlices`, and Istio CRDs (`networking.istio.io/v1` `virtualservices` and `destinationrules`) via `KubernetesClusterAdapter` bounded by `mesh.platform_settings` (`max_items`, `request_timeout_seconds`).
   - Queries Prometheus instant vectors over `istio_requests_total` via `PrometheusTelemetryAdapter`. If no URL is configured or no series exist, `telemetry.collected` is `false` with an explicit `reason` and nil rates.
3. **Synchronous Namespace Enrollment:**
   - Validates DNS label syntax, `confirmNamespace == namespace` (enroll), `PlatformAdmin` scope, non-protected namespace, approval-environment block, and Istio installation.
   - Writes an audit event (`mesh.namespace.enroll.v1` or `mesh.namespace.unenroll.v1`) to `mesh.outbox` before issuing a server-side apply label patch (`fieldManager: "idp-mesh"`) on the Kubernetes `Namespace`.

## Persistence & Configuration

- **PostgreSQL schema / role:** `mesh` / `svc_mesh` (plus `cdc_mesh` outbox relay grant).
- **Tables:**
  - `mesh.outbox` (`20261228120000_create_mesh_outbox.up.sql`): tenant-scoped append-only audit outbox with forced RLS via `idp_shared.apply_tenant_isolation` and relay policy via `idp_shared.apply_outbox_relay_policy`.
  - `mesh.platform_settings` (`20261228120010_create_mesh_platform_settings.up.sql`): global singleton row (no `tenant_id`) storing `request_timeout_seconds`, `max_items`, `default_window_seconds`, `max_window_seconds`, `window_choices_minutes`, `updated_by`, and monotonic `version` enforced by trigger `mesh.touch_row()`.
- **Events declared in `context.yml`:** `mesh.namespace.enroll.v1`, `mesh.namespace.unenroll.v1`, `mesh.platform-settings.updated.v1`.
- **Configuration (`src/infra/config/mesh.config.go`):** `cluster_ids`, `control_plane_namespace`, `control_plane_selector`, `gateway_selector`, `proxy_container_name`, `cluster_domain`, `injection_label_key`, `injection_label_value`, `protected_namespaces`, `approval_environments`, `max_response_bytes`. `BuildModule` fails startup if required fields are empty, `cluster_ids` is empty, or `max_response_bytes <= 0`.

## Cross-Feature Wiring

- **Composition:** Built inside `buildNetworkModules` (`src/app/compose_network.go`, called from `src/app/compose.go:148`).
- **Bridges consumed by other features:**
  - `src/app/bridges/routing__mesh.bridge.go`: adapts `ReadyEndpoints` and `CheckNamespace` for `routing`.
  - `src/app/bridges/observability__mesh.bridge.go`: adapts `PlatformLimits` lazily via provider callback for `centralized-observability`.

## Key Invariants

- **No Mesh State Persistence:** Cluster and mesh resource state is never persisted; only `mesh.platform_settings` and `mesh.outbox` exist in Postgres.
- **No Fabricated Telemetry:** Missing Prometheus URL or absent `istio_requests_total` series yields `collected: false` and nil rates/ratios.
- **Fail-Closed Unsaved Limits:** Calling `Limits` before a `PlatformAdmin` saves `mesh.platform_settings` returns `409 Conflict`.
- **Safe Identifiers:** Service IDs are base64url-encoded `<namespace>/<name>` validated against `^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$` before reaching Kubernetes selectors or PromQL matchers.
- **Architecture Enforcement:** `src/features/mesh/tests/mesh_architecture_test.go` enforces no cross-feature imports (`G-02`), `<=30` lines/function, `<=5` params, zero body comments, and `context.yml` declaration.
