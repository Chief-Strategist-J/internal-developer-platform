# Architecture Decision Records (ADRs) — `routing`

> Documents architectural decisions directly observable in `src/features/routing/`, `src/app/compose_network.go`, bridges, and SQL migrations. Historical design discussions not present in the repository are marked accordingly.

---

## ADR-001: GitOps-Only Mutations via Planned Network Changes

- **Status:** Accepted (observed in `routing.service.go`, `routing_change_service.go`, `routing.kubernetes.gateway.adapter.go`)
- **Context:** Direct imperative writes to Istio CRDs bypass peer review, diffing, audit history, and reconciliation. Historical ADR rationale beyond header blueprints is not documented in code.
- **Decision:**
  1. Keep `KubernetesGatewayAdapter` strictly read-only (`Status` and `Addresses`).
  2. Convert every resource mutation, child edit, traffic policy change, domain attachment, and app route publication into a `network_changes` record with SHA-256 `planHash`, `manifestBefore`, and `manifestAfter`.
  3. Require `If-Match` version checks and `planHash` equality on `Approve` and `Apply`; enforce separation of duties (`approverId != authorId`) and `PlatformAdmin` role in approval-gated environments.
  4. Represent rollbacks as forward `ROLLBACK` network changes restoring the embedded `manifestBefore` resource.
- **Consequences:** All routing mutations carry deterministic diffs, optimistic locking, and GitOps auditability, at the cost of asynchronous `202 Accepted` convergence via `routing_change-apply`.

---

## ADR-002: `PENDING_CONFIRMATION` State for Unknown Git Push Outcomes

- **Status:** Accepted (observed in `routing.gitops.manifest.adapter.go`, `routing_apply_workflow.go`, and migrations `20261228140000`, `20261229100200`, `20261229100300`)
- **Context:** When `gitexec.Client.Push` fails or times out, the remote repository may or may not have accepted the commit. Reporting `FAILED` prematurely risks split-brain state or duplicate reverts.
- **Decision:**
  1. Return `NewDeadlineExceededError` on push failure in `GitOpsManifestAdapter.CommitManifest`.
  2. Transition `COMMITTING -> PENDING_CONFIRMATION` on `ApplicationError` instead of `FAILED`.
  3. Extend `routing.network_change_transitions` and runner RLS policy `network_changes_runner` (`20261229100300`) so `routing_change-apply` can claim `PENDING_CONFIRMATION` rows, transition them to `AWAITING_SYNC` when confirmed, or to `FAILED` once `sync_timeout_seconds` elapses (`TestUnconfirmedChangeFailsAfterTimeout`).
- **Consequences:** Transient Git push timeouts no longer trigger premature failures while still bounding indefinite hangs with `sync_timeout_seconds`.

---

## ADR-003: Fail-Closed Cross-Feature Bridges & Platform Settings

- **Status:** Accepted (observed in `compose_network.go`, `routing_validation_service.go`, `routing_platform_service.go`, `routing_delivery_service.go`)
- **Context:** `routing` depends on four sibling features and explicit operator configuration for GitOps delivery; silent fallbacks could route traffic to unready pods, steal hosts from active rollouts, or send Git tokens to unapproved hosts.
- **Decision:**
  1. Wire `Mesh`, `Rollouts`, `Health`, and `Apps` through `src/app/bridges/routing__*.bridge.go`; fail closed (`503` / `false`) whenever any provider is `nil` or errors.
  2. Store no defaults for per-cluster `delivery_settings`, global `platform_settings` (`apply_lease_seconds`, `egress_gateway_selector`), or `gitops_allowed_hosts`; refuse `Apply` and manifest commits until a `PlatformAdmin` configures them.
  3. Execute `routing_change-apply` under dedicated DB worker role `svc_platform_worker` with `app.routing_runner = 'on'`.
- **Consequences:** Misconfigured or degraded environments halt safely instead of applying unverified routing changes.

---

## Appendix A: Runtime Call Stacks

### A.1 Planned Change Creation (`POST /api/v1/clusters/{clusterId}/mesh/virtual-services`)

```text
buildNetworkModules() [src/app/compose_network.go]
 └─► RoutingRouter.registerResource() [routing.router.go] (RBAC + Idempotency)
      └─► RoutingHandler.create() [routing.rest.handler.go]
           └─► RoutingService.Create -> write() [routing.service.go / routing_change_service.go]
                ├─► check() [routing_validation_service.go]
                │    ├─► rules.Validate()
                │    ├─► guardNamespaces -> routing__mesh.bridge.go
                │    ├─► guardRollouts   -> routing__strategies.bridge.go
                │    └─► guardEndpoints  -> routing__mesh.bridge.go
                ├─► render() -> Istio YAML + SHA-256 planHash
                └─► PostgresRoutingRepositoryAdapter.Commit (resource + network_changes + diff) -> 202 Accepted
```

### A.2 Background Apply Workflow (`routing_change-apply`)

```text
changeApplyLifecycle.run() [routing.change-apply.lifecycle.go]
 └─► RoutingService.Tick(ctx, owner) [routing_apply_workflow.go]
      ├─► Repository.Platform() (checks apply_lease_seconds != nil)
      ├─► Repository.ClaimChanges(owner, lease, handled) [svc_platform_worker RLS]
      └─► advance()
           ├─► COMMITTING / PENDING_CONFIRMATION -> GitOpsManifestAdapter.CommitManifest (gitexec + allowedHosts)
           ├─► AWAITING_SYNC -> ArgoCDSyncAdapter.Sync (GetApplication / TriggerSync)
           └─► VERIFYING -> TrafficHealth.Sample (routing__observability.bridge.go) -> SUCCEEDED / FAILED
```
