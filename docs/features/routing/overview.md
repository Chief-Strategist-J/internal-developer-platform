# Mesh Routing (`routing`) — GitOps-Backed Istio Traffic & Change Control

## Purpose & Scope

`routing` manages Istio routing configuration (`Gateway`, `VirtualService`, `DestinationRule`, `ServiceEntry`, `EgressGateway`, and per-app `AppTrafficPolicy`) through a planned, hash-locked, approval-gated, GitOps-backed network change pipeline (`routing_change-apply`) that commits manifests to Git, syncs via Argo CD, and verifies traffic health via `centralized-observability`.

- **Public module surface:** `src/features/routing/routing.module.go` (`RoutingModule`), `src/features/routing/index.go` (`ServiceRef`, `HealthSample`, `MeshServices`, `RolloutHosts`, `TrafficHealth`, `AppDirectory`), and `src/features/routing/routing.app-route.go` (`EnsureAppGateway`, `PublishAppRoute`, `RemoveAppRoute`).
- **Exposed cross-feature surface:** `AttachDomain` / `DetachDomain` (`GatewayAttachment` in `context.yml`) plus `EnsureAppGateway` / `PublishAppRoute` / `RemoveAppRoute`.
- **Contracts:**
  - OpenAPI: `src/api/contracts/openapi/routing/v1/openapi.yaml` (42 paths).
  - AsyncAPI events: `src/api/contracts/asyncapi/routing/v1/` (`network-change.state-changed.json`, `platform-settings.updated.json`, `gitops-host.added.json`, `gitops-host.removed.json`).
- **Frontend module:** `typescript-modules/src/features/routing/` (`context.yml`, `adapter/`, `controller/`, `models/`, `state/`, `ui/`, `tests/routing.controller.test.ts`).

## REST Surface (`src/features/routing/internal/api/rest/v1/routing.router.go`)

Every route requires `authz.ResourceInfrastructure` (`ActionRead`, `ActionWrite`, `ActionDelete`, or `ActionExecute` for approve/apply/rollback). Resource mutations return `202 Accepted` with an `op_*` operation pointing to `/api/v1/network-changes/{id}/status`. `POST` and `PATCH` changes require `Idempotency-Key`; conditional updates/deletes/approvals/settings saves require `If-Match`.

| Group | Endpoints (`src/shared/constants/routing.constants.go`) | Notes |
|---|---|---|
| **Resource CRUD (5 kinds)** | `/api/v1/clusters/{clusterId}/mesh/{gateways,virtual-services,destination-rules,service-entries,egress-gateways}` and `/{id}`, plus `/validate` on the first 4 kinds (`egress-gateways` has no `/validate`). | Prefixes: `mgw_`, `vsvc_`, `drul_`, `sent_`, `egw_`. `PATCH`/`DELETE` enforce `If-Match`. |
| **Gateway Views** | `/gateways/{id}/{listeners,routes,status,addresses}` | `status` and `addresses` read live cluster state via `KubernetesGatewayAdapter` (read-only). |
| **VirtualService Children** | `/virtual-services/{id}/routes`, `/routes/{routeId}`, `/routes/order`, `/history` | Route IDs prefixed `rte_`; edits create a planned network change. |
| **DestinationRule Children** | `/destination-rules/{id}/{subsets,traffic-policy}` | `PUT` edits create a planned network change. |
| **ServiceEntry Children** | `/service-entries/{id}/endpoints` | Read-only paginated endpoint list. |
| **App Traffic Policy** | `/api/v1/apps/{appId}/traffic-policy` and `/{timeouts,retries,load-balancing,circuit-breaker,history}` | Requires `?environment=`; prefix `tpol_`; `PUT` requires `If-Match`. |
| **Network Changes** | `/api/v1/network-changes`, `/{id}`, `/{id}/diff`, `/{id}/status`, `/{id}/approve`, `/{id}/apply`, `/{id}/rollback` | `approve` requires `PlatformAdmin`, `approver != author`, `If-Match`, and matching `planHash`. `apply` and `rollback` require `ActionExecute`. |
| **Delivery Settings** | `/api/v1/clusters/{clusterId}/mesh/delivery-settings` | `GET`/`PUT`; writes require `PlatformAdmin` + `If-Match`. Per-cluster Git URL, ref, manifest path, Argo app, timeouts, error/latency thresholds. |
| **Platform Settings & GitOps Hosts** | `/api/v1/routing/platform-settings`, `/api/v1/routing/git-hosts`, `/api/v1/routing/git-hosts/{host}` | `PlatformAdmin` only; controls `apply_lease_seconds`, `egress_gateway_selector`, and GitOps host allow-list. |

## Core Business Flow

1. **Plan Creation (`write`):** Every resource create/update/delete/policy edit/app route publication validates static rules, checks namespace ownership (`Mesh.NamespaceAccess`), checks rollout ownership (`Rollouts.HostOwnedByRollout`), checks endpoint readiness (`Mesh.ReadyEndpoints`), renders the Istio YAML manifest, hashes `(resourceID, before, after)` with SHA-256 (`planHash`), and commits resource + `network_changes` (`nchg_`) + diff atomically.
2. **Approval & Apply Trigger:** Changes in `approval_required_environments` (or when `platformEnvironment` matches) enter `AWAITING_APPROVAL`; otherwise `APPROVED`. `Approve` enforces separation of duties (`approverId != authorId`) and matching `planHash`. `Apply` moves `APPROVED -> COMMITTING` after verifying `apply_lease_seconds` and at least one allowed GitOps host exist.
3. **Background Apply Lifecycle (`routing_change-apply`):** Runs every `routing.request_timeout_seconds` when `> 0`, claiming changes under a Postgres lease (`app.routing_runner = 'on'`, role `svc_platform_worker`):
   - **Commit (`COMMITTING` / `PENDING_CONFIRMATION`):** Clones, commits, and pushes via `GitOpsManifestAdapter` (`gitexec`, host-allow-listed). Timeout/application errors during push transition to `PENDING_CONFIRMATION` (never immediately `FAILED`). Re-checks on subsequent ticks until confirmed (`AWAITING_SYNC`) or `sync_timeout_seconds` elapses (`FAILED`).
   - **Sync (`AWAITING_SYNC`):** Calls `ArgoCDSyncAdapter.Sync`; moves to `VERIFYING` when `Synced` + `Healthy`, or `FAILED` on `Degraded` or `sync_timeout_seconds`.
   - **Verify (`VERIFYING`):** Samples `TrafficHealth` for destination hosts; fails closed if `Health` provider is nil, errors, or exceeds `max_error_ratio` / `max_p99_latency_ms`. Moves to `SUCCEEDED` after `verify_timeout_seconds`.
4. **Rollback:** `Rollback` creates a *new* change restoring the embedded `manifestBefore` resource (or deleting if created from scratch), referencing `rollbackOf`.

## Persistence & Configuration

- **PostgreSQL schema / roles:** `routing` / `svc_routing` (plus `svc_platform_worker` runner RLS policy from migration `20261229100300`).
- **Tables (29 `CREATE TABLE` statements across 34 `.up.sql` migrations):**
  - Resources & children: `gateways`, `gateway_servers`, `gateway_server_hosts`, `virtual_services`, `virtual_service_hosts`, `virtual_service_gateways`, `virtual_service_routes`, `route_matches`, `route_destinations`, `destination_rules`, `destination_rule_subsets`, `subset_labels`, `service_entries`, `service_entry_hosts`, `service_entry_ports`, `service_entry_endpoints`, `egress_gateways`, `egress_gateway_servers`, `egress_gateway_hosts`, `app_traffic_policies`, `app_traffic_policy_retry_conditions`.
  - Change workflow & relay: `network_changes`, `network_change_transitions`, `operation_ledger`, `outbox`.
  - Settings: `delivery_settings`, `platform_settings` (global singleton), `gitops_allowed_hosts` (global host allow-list).
  - Unreferenced legacy/unused table: `namespace_enrollments` (`20261226150190_create_namespace_enrollments.up.sql` exists in migrations and `context.yml`, but is not queried by any `.go` file in `src/features/routing/`).
- **Events declared in `context.yml`:** `routing.network-change.state-changed.v1`, `routing.platform-settings.updated.v1`, `routing.gitops-host.added.v1`, `routing.gitops-host.removed.v1`.
- **Configuration (`src/infra/config/routing.config.go`):** `enabled`, `retry_max_attempts`, `request_timeout_seconds`, `max_response_bytes`, `approval_required_environments`, `gitops_token`.

## Cross-Feature Wiring

- **Composition:** Built inside `buildNetworkModules` (`src/app/compose_network.go`, called from `src/app/compose.go:148`).
- **Inbound bridges (asks):**
  - `src/app/bridges/routing__mesh.bridge.go` (`mesh` -> `ReadyEndpoints`, `CheckNamespace`).
  - `src/app/bridges/routing__strategies.bridge.go` (`deployment-strategies` -> `HostOwnedByRollout`).
  - `src/app/bridges/routing__observability.bridge.go` (`centralized-observability` -> `TrafficSample`).
  - `src/app/bridges/routing__orchestrator.bridge.go` (`deployment-orchestrator` -> `AppExists`).
- **Outbound bridges (consumers):**
  - `src/app/bridges/orchestrator__network.bridge.go` (`deployment-orchestrator` calls `EnsureAppGateway`, `PublishAppRoute`, `RemoveAppRoute`).
  - `src/app/bridges/catalog__routing.bridge.go` (`service-catalog` uses `AttachDomain` / `DetachDomain`).

## Key Invariants

- **Every Write Is a Planned Change:** No direct Kubernetes writes exist in `routing`; `KubernetesGatewayAdapter` is strictly read-only.
- **No Defaults for Delivery or Platform Settings:** Missing cluster `delivery_settings`, unset `apply_lease_seconds`, unset `egress_gateway_selector`, or empty `gitops_allowed_hosts` fail closed with `RuleNotConfigured`.
- **Host Allow-List Before Token Use:** `GitOpsManifestAdapter` refuses to clone/push with an empty `AllowedHosts` list.
- **Unknown Push Outcome Stays `PENDING_CONFIRMATION`:** Failed pushes never lie as `FAILED` immediately; they re-check until confirmed or timed out.
- **Architecture Enforcement:** `src/features/routing/tests/routing_architecture_test.go` enforces `G-02` isolation, `<=30` lines/function, `<=5` params, zero body comments, and `context.yml` declaration.
