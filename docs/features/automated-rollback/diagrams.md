# Automated Rollback: Architectural & Runtime Diagrams

Runtime diagrams for `internal-developer-platform/src/features/automated-rollback` covering Tier 1–6 canary supervision, fail-closed peer-signal & forensics gates (`ADR-001`..`ADR-003`), Tier 3 traffic-before-pods abort, and Tier 4 Git revert reconciliation.

---

## 1. End-to-End Canary Supervision, Abort & Git Reconciliation Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Caller as "Argo Rollouts / CI / Operator"
    participant Router as "AutomatedRollbackRouter (v1)"
    participant RBAC as "RBAC & Idempotency Middleware"
    participant Service as "AutomatedRollbackService"
    participant Rules as "Domain Rules & Machine"
    participant Peers as "PeerSignalsPort"
    participant Rollout as "RolloutPort (Argo Rollouts)"
    participant Forensics as "ForensicPorts (K8s / Telemetry / S3-GCS)"
    participant Git as "GitRevertPort (GitHub / GitLab)"
    participant GitOps as "GitOpsPort (Argo CD)"
    participant Repo as "RepositoryPort (Postgres / Memory)"

    Caller->>Router: "POST /api/v1/automated-rollback/preflight:evaluate"
    Router->>RBAC: "RequirePermission(infrastructure, read) + WrapRequired(Idempotency-Key)"
    RBAC->>Service: "EvaluatePreflight(cmd)"
    Service->>Repo: "Check active freeze & repeat-rollback breaker"
    Service->>Rules: "EvaluateTier2Preflight (contract migration, config keys, analysis)"
    Rules-->>Caller: "200 Envelope (allowed) or 422 ProblemDetails (blocked)"

    Caller->>Router: "POST /api/v1/automated-rollback/signals:evaluate"
    Router->>Service: "EvaluateSignals(cmd)"
    Service->>Peers: "Query peer dependency error ratios (EC-R02)"
    Service->>Rules: "EvaluateTier1Signals (canary vs stable, min samples, fail-closed)"
    alt "External peer dependency outage (>= peer_min_degraded peers)"
        Rules-->>Caller: "200 Envelope (decision: PAUSE_CANARY)"
    else "Canary regression confirmed (error/latency/pod health)"
        Rules-->>Caller: "200 Envelope (decision: ABORT_CANARY)"
    end

    Caller->>Router: "POST /api/v1/automated-rollback/rollbacks (Idempotency-Key)"
    Router->>RBAC: "RequirePermission(infrastructure, write)"
    RBAC->>Service: "TriggerRollback(cmd)"
    Service->>Rollout: "Step 1 (Traffic-First): Abort / Route 100% traffic to stable (RB-03)"
    opt "quarantinePod requested (ADR-001)"
        Service->>Forensics: "Capture logs, OTel traces, CPU pprof to S3/GCS + Isolate 1 pod"
    end
    Service->>Git: "Open signed revert PR to targetSha (RB-04)"
    Service->>Repo: "Persist rollback_events, freeze abortedSha, increment breaker"
    Service-->>Caller: "202 Envelope (ABORTED_AWAITING_GIT)"

    Caller->>Router: "POST /api/v1/automated-rollback/rollbacks/{publicId}:reconcile-git"
    Router->>Service: "ReconcileGit(cmd)"
    Service->>GitOps: "Verify revert PR mergedSha == argocdSyncedSha & rolloutHealthy"
    Service->>Repo: "Transition rollback_events -> ROLLED_BACK"
    Service-->>Caller: "200 Envelope (ROLLED_BACK)"
```

---

## 2. Hexagonal Port & Decision Pipeline Topology

```mermaid
flowchart TD
    HTTP["REST v1 Router (/api/v1/automated-rollback/*)"] --> MW["RBAC + Idempotency Middleware"]
    Bridge["RollbackBridgeProvider (Cross-Feature Gate)"] --> Svc["AutomatedRollbackService"]
    MW --> Svc

    Svc --> PureRules["Pure Domain Rules (rules + machines + workflows)"]
    PureRules --> RepoPort["RepositoryPort (Postgres / Memory Ledger)"]
    Svc --> RolloutPort["RolloutPort (Argo Rollouts / Fake)"]
    Svc --> GitOpsPort["GitOpsPort (Argo CD / Fake)"]
    Svc --> GitRevertPort["GitRevertPort (GitHub / GitLab / Fake)"]
    Svc --> SignalsPort["SignalsPort (Prometheus / Fake)"]
    Svc --> PeerPort["PeerSignalsPort (ADR-002 / EC-R02)"]
    Svc --> FlagPort["FeatureFlagPort (ADR-003 / D-RB-FLAGS)"]
    Svc --> ForensicFlow["Forensic Pipeline (ADR-001 / RB-10, RB-11)"]

    ForensicFlow --> K8sForensic["ForensicPodPort (Pod Snapshot / Logs)"]
    ForensicFlow --> TelForensic["ForensicTelemetryPort (OTel Traces / pprof)"]
    ForensicFlow --> StoreForensic["ForensicStorePort (S3 / GCS / Fail-Closed)"]
```

---

## 3. Rollback Event Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> TRIGGERED : "TriggerRollback accepted"
    TRIGGERED --> ABORTED_AWAITING_GIT : "Traffic routed 100% to stable & signed revert PR opened"
    ABORTED_AWAITING_GIT --> RECONCILE_TIMED_OUT : "Revert PR or Argo CD sync exceeds timeout (CF-R07)"
    ABORTED_AWAITING_GIT --> ROLLED_BACK : "Signed revert merged, argocdSyncedSha == mergedSha & rolloutHealthy"
    RECONCILE_TIMED_OUT --> ROLLED_BACK : "Operator merges revert PR & ReconcileGit succeeds"
    TRIGGERED --> QUARANTINE_FAILED : "Best-effort forensics/quarantine partial failure recorded"
```

---

# Code-Verified Diagrams (`2026-12-09`)

> Sections 4 to 11 describe `src/features/automated-rollback` as it exists in code on `2026-12-09`. Sections 1 to 3 above are kept for history. Corrections to them:
> - Section 1 shows the trigger returning `ABORTED_AWAITING_GIT` after the Git step. In code the trigger returns `202` with status `ABORTING` immediately and the abort pipeline runs afterwards (section 5). `reconcile-git` takes `mergedSha`, `argocdSyncedSha` and `rolloutHealthy` from the request body and checks Argo CD for the synced SHA only.
> - Section 3 uses the statuses `TRIGGERED`, `ABORTED_AWAITING_GIT`, `RECONCILE_TIMED_OUT`, `QUARANTINE_FAILED`. They do not exist; see section 6 for the persisted statuses.
> - Items marked "Planned" in a diagram are not implemented.

---

## 4. Component View: Ports and Adapters, Composition Root Selection

```mermaid
flowchart LR
    subgraph API["REST v1 (RBAC infrastructure:read/write + Idempotency-Key)"]
        H["AutomatedRollbackHandler"]
    end
    subgraph CORE["Pure core"]
        R["rules (decision table)"]
        M["machines (rollback status)"]
        W["workflows (abort steps)"]
    end
    S["AutomatedRollbackService (spans, events, snapshots)"]
    H --> S
    S --> R
    S --> M
    S --> W

    S --> P1["RepositoryPort"]
    S --> P2["RolloutPort"]
    S --> P3["SignalsPort"]
    S --> P4["PeerSignalsPort"]
    S --> P5["GitRevertPort"]
    S --> P6["GitOpsPort"]
    S --> P7["FeatureFlagPort"]
    S --> P8["ForensicPodPort"]
    S --> P9["ForensicTelemetryPort"]
    S --> P10["ForensicStorePort"]
    S -->|"only when probe.url set"| P11["ProbePort"]
    S -->|"only when notify.routing_key set"| P12["NotifierPort"]

    P1 --> A1["Postgres adapter (RLS, version CAS, outbox)"]
    P1 --> A1b["Memory adapter (no DB pool)"]
    P2 --> A2["Argo Rollouts adapter (dynamic client)"]
    P3 --> A3["Prometheus HTTP adapter"]
    P4 --> A3
    P5 --> A4["GitHub revert adapter"]
    P5 --> A4b["GitLab revert adapter"]
    P6 --> A5["Argo CD HTTP adapter"]
    P7 --> A6["HTTP feature-flag adapter"]
    P8 --> A7["Kubernetes forensic pod adapter"]
    P9 --> A8["Tempo and pprof adapter"]
    P10 --> A9["S3 adapter"]
    P10 --> A9b["GCS adapter"]
    P11 --> A10["HTTP probe adapter"]
    P12 --> A11["PagerDuty and webhook adapters"]

    FC["FailClosedAdapter (any port, unconfigured or production without live clients)"]
    FK["FakeControlPlaneAdapter (non-production default)"]
    P2 -.-> FC
    P5 -.-> FC
    P2 -.-> FK
```

`ProbePort` and `NotifierPort` are `nil` (skipped, not fail-closed) when their settings are empty. Selection in `resolveControlPlanePorts`: live adapters when `feature_flags.enable_canary_rollouts` is true and the Kubernetes client builds; otherwise fake outside production and fail-closed in production. Each live port independently falls back to the fail-closed adapter when its settings are incomplete.

---

## 5. Request Sequence: Trigger, Abort Pipeline, Git Revert, Reconcile, Freeze

```mermaid
sequenceDiagram
    autonumber
    participant C as "Caller (Argo Rollouts, CI, operator)"
    participant H as "Handler + RBAC + Idempotency"
    participant S as "Service"
    participant DB as "Postgres (ledger + outbox)"
    participant K as "Argo Rollouts / Kubernetes"
    participant PR as "Prometheus"
    participant F as "Forensics (K8s, Tempo, S3/GCS)"
    participant FL as "Feature-flag provider"
    participant G as "Git host (GitHub / GitLab)"
    participant A as "Argo CD"

    C->>H: "POST /rollbacks (Idempotency-Key)"
    H->>S: "TriggerRollback"
    S->>S: "validate, RB-02 post-promotion rule, policy check, correlation check after persist"
    S->>DB: "SaveRollbackAndFreeze: rollback ABORTING, freeze and breaker, outbox initiated (one tx)"
    S-->>H: "rollback record"
    H-->>C: "202 Accepted (status ABORTING)"
    Note over S: "detached goroutine (context.WithoutCancel)"
    S->>K: "1 SetCanaryWeightZero"
    S->>PR: "2 wait drain_seconds, VerifyCanaryRPSZero"
    S->>K: "3 VerifyStableCapacity"
    opt "best-effort steps (failure only logged)"
        S->>F: "4 capture logs, traces, profiles to tenant-scoped object store"
        S->>F: "5 isolate one canary pod (if quarantinePod)"
        S->>FL: "6 disable listed feature flags"
    end
    S->>K: "7 ScaleDownCanary (needs abort and delay at least drain)"
    S->>DB: "ABORTING to ABORTED (outbox aborted)"
    S->>G: "OpenSignedRevertPR"
    alt "PR opened"
        S->>DB: "ABORTED to REVERT_PR_OPENED (revertPrUrl, outbox)"
    else "step failed or PR error"
        S->>DB: "to FAILED (outbox failed)"
    end
    C->>H: "POST /rollbacks/{publicId}:reconcile-git (mergedSha, argocdSyncedSha, rolloutHealthy)"
    H->>S: "ReconcileGit"
    S->>A: "VerifyRevisionSynced(service, argocdSyncedSha)"
    alt "healthy and synced and mergedSha equals argocdSyncedSha"
        S->>DB: "REVERT_PR_OPENED to ROLLED_BACK (outbox git_reconciled)"
    else "not yet"
        S->>DB: "stay REVERT_PR_OPENED, after git_sync_seconds ledger event git_sync_page and notifier call if configured"
    end
    S-->>C: "200 record"
```

Freeze and breaker are written at step 3 of the trigger (inside the same transaction as the rollback record), not at the end of the pipeline. Post-promotion mode skips steps 1 to 7 in the workflow list, opens the revert PR after the step loop and has no `verify_argocd_converge` handler (Known gap).

---

## 6. Rollback Event Status State Machine (as enforced by `machines.Transition`)

```mermaid
stateDiagram-v2
    [*] --> ABORTING : "TriggerRollback (record created here)"
    [*] --> DETECTED : "reserved, no code path creates it"
    DETECTED --> ABORTING : "allowed"
    DETECTED --> PAUSED_INCONCLUSIVE : "allowed, not persisted by service (Planned)"
    DETECTED --> FAILED : "allowed"
    PAUSED_INCONCLUSIVE --> ABORTING : "allowed"
    PAUSED_INCONCLUSIVE --> DETECTED : "allowed"
    PAUSED_INCONCLUSIVE --> FAILED : "allowed"
    ABORTING --> ABORTED : "canary weight zero, drained, stable capacity verified, scaled down"
    ABORTING --> FAILED : "fail-closed step error"
    ABORTED --> REVERT_PR_OPENED : "revert PR URL returned"
    ABORTED --> FAILED : "revert PR error"
    REVERT_PR_OPENED --> ROLLED_BACK : "reconcile: healthy, synced, merged equals synced"
    REVERT_PR_OPENED --> REVERT_PR_OPENED : "reconcile not yet converged (page after git_sync_seconds)"
    REVERT_PR_OPENED --> FAILED : "allowed"
    ROLLED_BACK --> [*]
    FAILED --> [*]
```

Any other edge (for example `ABORTING` to `ROLLED_BACK`) returns a `409` conflict. `FAILED` and `ROLLED_BACK` have no outgoing edges.

---

## 7. Freeze and Repeat-Rollback Breaker State Machine

```mermaid
stateDiagram-v2
    [*] --> CLOSED_UNFROZEN : "no service_freezes row"
    CLOSED_UNFROZEN --> CLOSED_FROZEN : "first rollback: SHA recorded, count 1"
    CLOSED_FROZEN --> CLOSED_FROZEN : "rollback inside window and count within max_per_window, or window elapsed (count restarts at 1)"
    CLOSED_FROZEN --> OPEN : "count in window above max_per_window"
    OPEN --> OPEN : "further rollbacks"
    OPEN --> CLOSED_UNFROZEN : "POST freezes/{service}/breaker:reset (approvedBy from body, count 0, frozen flag cleared)"
```

`CLOSED_UNFROZEN`, `CLOSED_FROZEN` are diagram labels for the combination of `breaker_state = CLOSED` with `frozen_until_new_sha` false or true. Pre-flight and the orchestrator freeze gate block while the breaker is `OPEN` or when the target SHA is in `rolled_back_shas`.

---

## 8. Quarantine and Reaper Flow

```mermaid
sequenceDiagram
    autonumber
    participant S as "Service (abort pipeline)"
    participant FP as "ForensicPodPort (Kubernetes)"
    participant O as "ForensicStorePort"
    participant R as "Quarantine reaper (lifecycle)"
    S->>FP: "ListCanaryPods (canary pods only, stable refused)"
    S->>O: "put logs.txt, traces.json, cpu.pprof (heap.pprof only with approval)"
    S->>FP: "IsolateCanaryPod(ttl = quarantine_seconds)"
    Note over FP: "deny-all NetworkPolicy first, then strip routing labels, set idp.io/quarantine and idp.io/quarantine-expires-at"
    loop "every quarantine_reap_interval_seconds (only when set)"
        R->>FP: "ListQuarantinedPods (informer cache)"
        alt "expiry readable and passed"
            R->>FP: "DeleteQuarantinedPod (policy owned by pod, garbage collected)"
        else "expiry unreadable"
            R-->>R: "report error EC-R15 and never delete"
        end
    end
```

---

## 9. Data Model (from migrations `20261208120000`, `20261208130000`; checked against the live `idp_db`)

```mermaid
erDiagram
    tenant_ref ||--o{ rollback_events : "tenant_id FK (RESTRICT)"
    tenant_ref ||--o{ service_freezes : "tenant_id FK (RESTRICT)"
    tenant_ref {
        varchar tenant_id PK
        varchar status "ACTIVE or SUSPENDED"
        timestamptz updated_at
    }
    rollback_events {
        varchar tenant_id PK
        varchar id PK
        varchar public_id "unique per tenant, rbevt_ prefix"
        varchar service_name
        varchar rollout_id
        varchar aborted_sha
        varchar target_sha
        varchar mode "CANARY_ABORT or POST_PROMOTION"
        varchar status "7 values"
        text reason
        text revert_pr_url
        varchar argocd_synced_sha
        varchar quarantined_pod
        text forensic_bundle_ref
        uuid correlation_id "immutable"
        bigint version "CAS"
        timestamptz created_at
        timestamptz updated_at
    }
    service_freezes {
        varchar tenant_id PK
        varchar id PK
        varchar service_name "unique per tenant"
        boolean frozen_until_new_sha
        varchar last_rolled_back_sha
        jsonb rolled_back_shas
        integer rollback_count_in_window
        timestamptz window_started_at
        varchar breaker_state "CLOSED or OPEN"
        varchar last_reset_by
        text last_reset_reason
        uuid correlation_id "immutable"
        bigint version "CAS"
    }
    outbox {
        varchar id PK
        varchar tenant_id "added by 20261208130000, RLS"
        varchar aggregate_id
        varchar event_type
        jsonb payload
        timestamptz occurred_at
        timestamptz published_at "set by OutboxRelayLifecycle"
        int attempts "added by 20261209151000"
        timestamptz parked_at "poison parking (20261209151000)"
        varchar last_error "added by 20261209151000"
    }
    processed_events {
        varchar event_id PK
        varchar tenant_id
        timestamptz processed_at
    }
```

RLS (verified in `pg_policies`): `rollback_events`, `service_freezes`, `outbox`, `processed_events` and `tenant_ref` each have a policy `tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform'`, forced for the table owner. Triggers forbid changing `id`, `tenant_id` and `correlation_id` on the two ledger tables. The outbox rows have no foreign key to the ledger rows; `aggregate_id` is the rollback id or freeze id.

---

## 10. Outbox and Event Flow

```mermaid
flowchart LR
    T["TriggerRollback"] --> TX1["tx: rollback + freeze + outbox initiated"]
    P["abort pipeline"] --> TX2["tx per transition: status update + outbox aborted, revert_pr_opened or failed"]
    RC["ReconcileGit"] --> TX3["tx: status update + outbox git_reconciled or git_sync_page"]
    BR["ResetBreaker"] --> TX4["tx: freeze update + outbox breaker_reset"]
    CORR["correlation rule fires after a trigger"] --> TX5["append outbox platform_incident"]
    TX1 --> OB[("automated_rollback.outbox")]
    TX2 --> OB
    TX3 --> OB
    TX4 --> OB
    TX5 --> OB
    OB -->|"OutboxRelayLifecycle (db.Exclusive, batch/interval config)"| PUB["rollbackEvents(mw.broker) publisher"]
    PUB --> BUS["event bus (when messaging.url is configured)"]
    OB --> AUD["audit and trace correlation (traceparent in payload)"]
```

`OutboxRelayLifecycle` (`automated-rollback-outbox-relay`) and `rollbackEvents(mw.broker)` (`src/app/compose.go:347`) relay and mark `published_at` when `rollback.outbox.relay_interval_seconds > 0`, `batch_size > 0`, and `messaging.url` is set. `context.yml` still declares `events.produces: []` and `EventHandlers()` returns `nil`.

---

## 11. Config-Resolution Flow

```mermaid
flowchart TD
    CM["ConfigMap internal-developer-platform-config (default.yaml key)"] --> LOAD["config.Load"]
    DF["config/default.yaml (local and tests)"] --> LOAD
    ENV["Environment overrides: ARGOCD_*, GIT_REVERT_*, ROLLBACK_FORENSICS_*, ROLLBACK_FEATURE_FLAGS_*, ROLLBACK_NOTIFY_*, ROLLBACK_PROBE_URL"] --> LOAD
    LOAD --> RC["RollbackConfig (rollback: block)"]
    RC --> POL["policyFromConfig to RollbackPolicyConfig"]
    RC --> PORTS["per-port resolvers (endpoint, token, timeout checks)"]
    POL --> VAL{"Policy.Validate"}
    VAL -->|"all core values set"| OK["service evaluates and acts"]
    VAL -->|"any value missing"| E503["503 naming each missing key (signals, trigger, reconcile)"]
    PORTS --> CHK{"settings complete?"}
    CHK -->|"yes"| LIVE["live adapter"]
    CHK -->|"no"| FCA["fail-closed adapter (step errors, best-effort steps degrade)"]
    CM -.->|"Known gap: ConfigMap block lacks forensics, feature_flags, peer, saturation, reaper keys"| RC
    API["Planned: audited configuration API for critical sections with gold-standard defaults"] -.-> RC
```

The dotted edges are not complete: the ConfigMap `rollback:` block carries only part of the keys, and no configuration API exists (ADR-011, Proposed).
