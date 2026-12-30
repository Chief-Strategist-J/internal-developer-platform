# Mesh Routing (`routing`): Architectural & Runtime Diagrams

> Documents the `routing` module architecture, cross-feature bridges, and network-change state machine.

---

## 1. Module Architecture & Bridges

```mermaid
flowchart LR
    Client["API Client / Portal UI"] --> Router["RoutingRouter (RBAC + Idempotency)"]
    Orch["deployment-orchestrator"] --> BOrch["orchestrator__network.bridge.go"]
    Cat["service-catalog"] --> BCat["catalog__routing.bridge.go"]
    BOrch --> Svc["RoutingService"]
    BCat --> Svc
    Router --> Svc
    Svc --> PG["PostgresRoutingRepositoryAdapter"]
    PG --> DB[("routing schema (29 tables)")]
    Svc --> BMesh["routing__mesh.bridge.go"]
    Svc --> BStrat["routing__strategies.bridge.go"]
    Svc --> BObs["routing__observability.bridge.go"]
    Svc --> BApps["routing__orchestrator.bridge.go"]
    BMesh --> Mesh["mesh module"]
    BStrat --> Strat["deployment-strategies"]
    BObs --> Obs["centralized-observability"]
    BApps --> Orch
    Svc --> K8sGW["KubernetesGatewayAdapter (read-only)"]
    Lifecycle["routing_change-apply lifecycle"] --> Svc
    Svc --> Git["GitOpsManifestAdapter (gitexec)"]
    Svc --> Argo["ArgoCDSyncAdapter"]
```

---

## 2. Network Change State Machine

```mermaid
stateDiagram-v2
    [*] --> PLANNED: "write() creates change"
    PLANNED --> AWAITING_APPROVAL: "Environment requires approval"
    PLANNED --> APPROVED: "No approval required"
    AWAITING_APPROVAL --> APPROVED: "Approve (PlatformAdmin, approver != author, planHash)"
    AWAITING_APPROVAL --> EXPIRED: "Past expires_at"
    APPROVED --> COMMITTING: "Apply (planHash + lease + allowedHosts)"
    APPROVED --> EXPIRED: "Past expires_at"
    COMMITTING --> AWAITING_SYNC: "Git commit pushed"
    COMMITTING --> PENDING_CONFIRMATION: "Push outcome unknown"
    COMMITTING --> FAILED: "Non-application commit error"
    PENDING_CONFIRMATION --> AWAITING_SYNC: "Re-check confirms commit"
    PENDING_CONFIRMATION --> FAILED: "sync_timeout_seconds elapsed"
    AWAITING_SYNC --> VERIFYING: "Argo CD Synced + Healthy"
    AWAITING_SYNC --> FAILED: "Argo Degraded or sync_timeout_seconds"
    VERIFYING --> SUCCEEDED: "Traffic healthy for verify_timeout_seconds"
    VERIFYING --> FAILED: "Health check failed or provider nil"
    SUCCEEDED --> ROLLED_BACK: "Rollback change created"
    FAILED --> ROLLED_BACK: "Rollback change created"
```

---

## 3. Apply Tick Execution Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Life as "routing_change-apply"
    participant Svc as "RoutingService.Tick"
    participant DB as "Postgres (svc_platform_worker)"
    participant Git as "GitOpsManifestAdapter"
    participant Argo as "ArgoCDSyncAdapter"
    participant Obs as "TrafficHealth (Observability)"

    Life->>Svc: "Tick(ctx, owner)"
    Svc->>DB: "Platform() + ClaimChanges(owner, lease)"
    alt "State is COMMITTING or PENDING_CONFIRMATION"
        Svc->>DB: "BeginStep(commit) + allowedHosts"
        Svc->>Git: "CommitManifest (Clone -> Commit -> Push)"
        alt "Push timeout / ApplicationError"
            Svc->>DB: "SaveChange(PENDING_CONFIRMATION or FAILED)"
        else "Commit SHA returned"
            Svc->>DB: "SaveChange(AWAITING_SYNC)"
        end
    else "State is AWAITING_SYNC"
        Svc->>Argo: "Sync(argoApp, gitCommit)"
        Argo-->>Svc: "Done / Failed / In progress"
    else "State is VERIFYING"
        Svc->>Obs: "Sample(destination refs)"
        Obs-->>Svc: "ErrorRatio + P99LatencyMs"
        Svc->>DB: "SaveChange(SUCCEEDED or FAILED)"
    end
```
