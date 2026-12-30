# Environment Management: Code-Verified Diagrams (`2026-12-09`, updated `2026-12-30`)

> [!IMPORTANT]
> **Status: Canonical Code-Verified Diagram Set (Sections 12–20).** Sections 1–11 live separately in the archival [diagrams.md](./diagrams.md) (kept intact for history). Key corrections vs `diagrams.md`:
> - Section 6 labels the environment key column `tenant_id` and shows composite `(tenant_id, id)` keys on `operation_ledger` and `cross_env_flows`. In the schema these tables use `tenant_ref` and a single-column primary key; only `cidr_allocations`, `project_onboarding_transitions`, `tenant_projects`, `app_env_states`, and `app_env_variables` use `tenant_id`. Section 20 is the data model.
> - Section 1 shows `READY` to `TEARING_DOWN` and `RETIRING`; the code also allows `READY` to `RETIRED` directly and `FAILED_NEEDS_HUMAN` to `TEARING_DOWN`. Section 14 lists every edge.
> - Post-`2026-12-09` code changes noted inline in Sections 16–20 (strict RLS migrations, `messaging.NewOutboxRelay`, and 3 new tables). Items marked "Known gap" are verified unimplemented/open.

---

## 12. Component View: Layers, Ports and Adapters

```mermaid
flowchart LR
    subgraph REST["REST (RBAC + Idempotency-Key on unsafe methods)"]
        H1["EnvironmentManagementHandler (projects)"]
        H2["EnvironmentRegistryHandler (registry, environments, previews, flows, promotions, access)"]
    end
    subgraph SVC["Services"]
        S1["EnvironmentManagementService (project onboarding)"]
        S2["EnvironmentRegistryService"]
    end
    subgraph DOM["Pure domain"]
        RU["rules (quota, region, sovereignty, promotion, flow, TTL)"]
        TF["rules.terraform (HCL-JSON render, plan policy)"]
        MA["machines (environment, flow, promotion, onboarding)"]
        WF["workflows (provision, retire, preview teardown, add region)"]
    end
    H1 --> S1
    H2 --> S2
    S1 --> RU
    S1 --> MA
    S2 --> RU
    S2 --> TF
    S2 --> MA
    S2 --> WF

    S1 --> PR1["ProjectRepositoryPort"]
    S1 --> PR2["GCPProjectProvisionerPort"]
    S2 --> PR3["EnvironmentRegistryRepositoryPort"]
    S2 --> PR4["ControlPlanePort"]
    S2 --> PR5["TenantBillingPort"]
    S2 --> PR6["ArtifactAttestationPort"]
    S2 --> PR7["GitHostPort"]

    PR1 --> AD1["Postgres repository adapter"]
    PR3 --> AD2["Postgres registry adapter"]
    PR3 --> AD2b["Memory adapter (tests and non-production)"]
    PR2 --> AD3["GCP HTTP provisioner adapter"]
    PR4 --> AD4["Control-plane HTTP adapter (WIF, STS, IAM, Cloud Build, Argo CD, posture, PAM)"]
    PR4 --> AD5["DNS and IAP adapter"]
    PR4 --> AD6["Bootstrap HTTP adapter"]
    PR7 --> AD7["Git host adapter (GitHub App, PAT, GitLab)"]
    PR5 --> BR1["EnvCostBridge (cost-allocation)"]
    PR6 --> BR2["EnvImageSecurityBridge (image-security)"]

    LC["PreviewReaperLifecycle (reaper, flows, drift, outbox relay)"] --> S2
```

---

## 13. Request Sequences for the Main API Flows

### 13.1 Plan, create (apply) and verify an environment

```mermaid
sequenceDiagram
    autonumber
    participant C as "Client"
    participant H as "Registry handler"
    participant S as "Registry service"
    participant DB as "Postgres"
    participant B as "EnvCostBridge"
    participant CP as "Control plane (GCP, Git host, Cloud Build)"
    C->>H: "POST /v1/environments:plan"
    H->>S: "PlanEnvironment"
    S->>DB: "read type and class"
    S-->>C: "200 plan (project ids, identities, regions)"
    C->>H: "POST /v1/environments (Idempotency-Key)"
    H->>H: "VerifyPrincipalMatch(tenant_ref), default requester"
    H->>S: "CreateOrAdoptEnvironment"
    S->>DB: "quota, retired project ids"
    alt "mode adopt"
        S->>CP: "AuditProject (IAM, bindings, SA keys, tfstate, billing)"
        S->>DB: "state ADOPTING or ADOPTION_BLOCKED or PROVISIONING"
    else "mode create"
        S->>B: "ResolveTenantBillingAccount (fail-closed)"
    end
    S->>DB: "save environment, allocate CIDR per region, save again"
    S->>CP: "regional KMS key and GKE cluster per region"
    S->>CP: "render HCL-JSON, commit and open PR"
    S->>CP: "workflow steps: validate, ledger intent, tf generate"
    S->>CP: "terraform plan (Cloud Build, saved tfplan.binary, plan_hash)"
    S->>CP: "terraform apply with saved plan_hash"
    S->>CP: "VerifyPosture (also a workflow step)"
    alt "posture passed"
        S->>DB: "state READY, outbox environment.provisioned"
    else "any step failed"
        S->>DB: "state FAILED_NEEDS_HUMAN, ledger error"
    end
    S-->>C: "202 environment (state in body, ETag from version)"
```

### 13.2 Promotion: create, approve, roll out

```mermaid
sequenceDiagram
    autonumber
    participant C as "Client"
    participant S as "Registry service"
    participant DB as "Postgres"
    participant IS as "EnvImageSecurityBridge"
    participant CP as "Control plane (Git host, Cloud Build, Argo CD)"
    C->>S: "POST /v1/environments/{env_uid}/promotions (source_env, sha256 digest, plan_hash)"
    S->>DB: "load source and target environment, class, type"
    S->>S: "same tenant and app, digest-only, promotion_from, freeze window, vulnerabilities, soak"
    S->>IS: "VerifyArtifactForPromotion (skipped when emergency)"
    S->>DB: "save promotion PENDING_APPROVAL"
    S-->>C: "202 promotion"
    C->>S: "POST /v1/promotions/{id}:approve (approver, plan_hash)"
    S->>S: "approver differs from requester, plan_hash equal, role allowed"
    S->>CP: "commit promotion payload and open PR"
    S->>DB: "state APPROVED, outbox promotion.approved"
    C->>S: "POST /v1/promotions/{id}:rollout (failed flag from body)"
    S->>CP: "ExecuteStepWithPlan (hash-checked) or automated rollback step"
    S->>DB: "state COMPLETED or REJECTED, outbox promotion.rollout"
```

### 13.3 Preview create, extend and teardown

```mermaid
sequenceDiagram
    autonumber
    participant C as "Client or CI"
    participant S as "Registry service"
    participant DB as "Postgres"
    participant CP as "Control plane (DNS, IAP, Argo CD, GCP)"
    participant R as "Reaper"
    C->>S: "POST /v1/previews (tenant_ref, app_ref, pr_ref, type_ref, ttl_seconds)"
    S->>DB: "reject when same PR is TEARING_DOWN"
    S->>S: "clamp TTL to class ttl_max_seconds"
    S->>S: "create one-region environment via the create path"
    S->>DB: "save preview with reap_at, namespace preview-pr_ref"
    S-->>C: "202 preview"
    C->>S: "POST /v1/previews/{id}:extend"
    S->>DB: "reap_at moves forward, never past created_at plus ttl_max"
    R->>S: "every reaper tick: ReapExpiredPreviews"
    S->>DB: "preview TEARING_DOWN"
    S->>CP: "remove DNS, then ingress and IAP"
    S->>CP: "delete Argo CD application and namespace, cloud resources, identity bindings"
    S->>DB: "retire environment (ephemeral_destroy), preview RETIRED, outbox preview.reaped"
```

### 13.4 Cross-environment flow

```mermaid
sequenceDiagram
    autonumber
    participant C as "Client"
    participant S as "Registry service"
    participant CP as "Control plane (perimeter, IAM, mesh)"
    participant R as "Reaper"
    C->>S: "POST /v1/flows (source_env, target_env, kind, services, methods, identities, ttl_seconds)"
    S->>S: "ValidateFlowCreation (class pair rules, scope required, TTL)"
    S-->>C: "202 flow PENDING_APPROVAL"
    C->>S: "POST /v1/flows/{id}:approve"
    alt "perimeter_soak_seconds above zero"
        S->>CP: "StageDryRunFlowControls"
        S-->>C: "flow DRY_RUN_SOAK until soak_until"
        R->>S: "PromoteSoakedFlows"
        S->>CP: "CheckDryRunViolations"
        alt "violation found"
            S->>CP: "RevokeFlowControls"
            S-->>R: "flow REVOKED, outbox dry_run_violation_revoked"
        else "clean"
            S->>CP: "ApplyFlowControls"
            S-->>R: "flow ACTIVE, outbox flow.promoted"
        end
    else "soak disabled"
        S->>CP: "ApplyFlowControls"
        S-->>C: "flow ACTIVE"
    end
    R->>S: "DetectExpiringFlows then ExpireElapsedFlows (revoke controls, EXPIRED)"
```

---

## 14. State Machines (edges as enforced by `machines`)

### 14.1 Environment (and preview, which reuses these states)

```mermaid
stateDiagram-v2
    [*] --> REQUESTED
    REQUESTED --> PENDING_APPROVAL
    REQUESTED --> ADOPTING
    REQUESTED --> PROVISIONING
    PENDING_APPROVAL --> ADOPTING
    PENDING_APPROVAL --> PROVISIONING
    PENDING_APPROVAL --> RETIRED
    ADOPTING --> ADOPTION_BLOCKED
    ADOPTING --> PROVISIONING
    ADOPTING --> FAILED_NEEDS_HUMAN
    ADOPTION_BLOCKED --> ADOPTING : "re-audit"
    ADOPTION_BLOCKED --> RETIRING
    PROVISIONING --> READY
    PROVISIONING --> FAILED_NEEDS_HUMAN
    FAILED_NEEDS_HUMAN --> PROVISIONING : "allowed, no route performs it"
    FAILED_NEEDS_HUMAN --> TEARING_DOWN
    FAILED_NEEDS_HUMAN --> RETIRING
    READY --> TEARING_DOWN : "preview teardown"
    READY --> RETIRING : "retire"
    READY --> RETIRED
    TEARING_DOWN --> RETIRED
    RETIRING --> RETIRED
    RETIRED --> [*]
```

### 14.2 Flow

```mermaid
stateDiagram-v2
    [*] --> PENDING_APPROVAL
    PENDING_APPROVAL --> DRY_RUN_SOAK : "approve with soak"
    PENDING_APPROVAL --> ACTIVE : "approve without soak"
    PENDING_APPROVAL --> REVOKED
    DRY_RUN_SOAK --> ACTIVE : "soak elapsed and clean"
    DRY_RUN_SOAK --> REVOKED : "violation"
    ACTIVE --> EXPIRING_WARNED : "within flow_warn_seconds of expiry"
    ACTIVE --> EXPIRED
    ACTIVE --> REVOKED
    EXPIRING_WARNED --> EXPIRED
    EXPIRING_WARNED --> REVOKED
    EXPIRED --> [*]
    REVOKED --> [*]
```

### 14.3 Promotion

```mermaid
stateDiagram-v2
    [*] --> PENDING_APPROVAL : "digest-only, gates passed"
    PENDING_APPROVAL --> APPROVED : "approve (plan_hash matches)"
    PENDING_APPROVAL --> REJECTED
    APPROVED --> ROLLING_OUT : "checked, never persisted"
    APPROVED --> COMPLETED : "rollout ok"
    APPROVED --> REJECTED : "rollout failed (rolled back)"
    ROLLING_OUT --> COMPLETED
    ROLLING_OUT --> REJECTED
    COMPLETED --> [*]
    REJECTED --> [*]
```

### 14.4 Project onboarding and access grant

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> PROVISIONING
    PENDING --> FAILED
    PROVISIONING --> ACTIVE
    PROVISIONING --> FAILED
    FAILED --> PROVISIONING : "retry"
    ACTIVE --> [*]
```

```mermaid
stateDiagram-v2
    [*] --> PENDING_APPROVAL : "requires_approval true"
    [*] --> ACTIVE : "PAM grant requested directly"
    PENDING_APPROVAL --> ACTIVE : "approve by a different person"
    ACTIVE --> EXPIRED : "Planned, no sweeper found in code"
    ACTIVE --> REVOKED : "Planned, no route found in code"
```

---

## 15. Provisioning Workflows (`workflows`)

```mermaid
flowchart TD
    subgraph CREATE["Create mode"]
        C1["validate registry and quota"] --> C2["ledger intent (idempotent)"] --> C3["generate tf json"] --> C4["plan and policy checks"] --> C5["apply approved plan"] --> C6["posture verification"]
    end
    subgraph ADOPT["Adopt mode"]
        A1["validate registry and quota"] --> A2["quarantine deny and dry-run perimeter"] --> A3["audit existing IAM and resources"] --> A4["tf json with import blocks"] --> A5["plan and policy checks (no delete)"] --> A6["apply approved plan"] --> A7["posture verification"]
    end
    subgraph RETIRE["Retire (ordered)"]
        R1["dns"] --> R2["drain traffic"] --> R3["delete workloads"] --> R4["retention decision"] --> R5["revoke identities"] --> R6["project shutdown (30 day window)"] --> R7["record project id retired forever"]
    end
    subgraph PREVIEW["Preview teardown"]
        P1["fence TEARING_DOWN"] --> P2["dns first"] --> P3["ingress and IAP"] --> P4["Argo CD app and namespace"] --> P5["cloud resources"] --> P6["identity bindings"] --> P7["release quota, RETIRED"]
    end
```

---

## 16. Tenant Isolation: Where Checks Exist and Where They Do Not

> Describes the request path and live policies as last checked. A repository-level scope change was in progress (see ADR-012 in `adr.md`); it is not wired into the request path yet.

```mermaid
flowchart TD
    REQ["Request with verified credential (tenant T)"] --> RB["RBAC (infrastructure read or write)"]
    RB --> KIND{"Route carries a tenant?"}
    KIND -->|"yes: environments create and list, plan, previews create, projects"| VPM["VerifyPrincipalMatch: body or query tenant must equal T"]
    KIND -->|"no: id-only routes (env_uid, preview, flow, promotion, access)"| NOCHK["Known gap: no tenant comparison, lookup by id with the pool"]
    VPM --> EMPTY{"tenant value empty?"}
    EMPTY -->|"list environments: yes"| ALL["Known gap: SQL ($1 = '' OR tenant_ref = $1) returns all tenants"]
    EMPTY -->|"no"| TX["withTenantTx: set_config(app.current_tenant)"]
    TX --> RLS{"RLS policy"}
    RLS -->|"strict equality: environments, previews, tenant_projects, transitions"| OK["row visible only for T"]
    RLS -->|"or GUC empty (closed by 20261209140000)"| BYP["Resolved: strict app.current_tenant_id + FORCE RLS"]
    RLS -->|"reads app.current_tenant_id: cidr_allocations"| MIS["Resolved by 20261209140000 (single GUC)"]
    NOCHK --> RLS
```

---

## 17. Outbox and Event Flow

> **Updated (`2026-12-30`):** Outbox relaying moved out of `PreviewReaperLifecycle` into `messaging.NewOutboxRelay` with `adapters.OutboxSink` (`environment-management.module.go:383`, `environment-management.postgres.registry.adapter.go:1168`). `relayLifecycles` returns `nil` when both `Broker` and `Alerts` are nil, and `OutboxSink.Publish` returns `errNoOutboxDestination` instead of marking rows published without a destination.

```mermaid
flowchart LR
    OPS["service operations (provisioned, retired, flow promoted, revoked, expired, promotion approved, rollout, preview reaped, plan blocked, drift detected)"] --> OBX[("environment_management.outbox, published_at NULL")]
    RELAY["messaging.NewOutboxRelay"] --> SINK["adapters.OutboxSink"]
    OBX --> RELAY
    SINK -->|"Broker != nil"| BRK["messaging.Broker.Publish"]
    SINK -->|"Alerts != nil"| PUB["ControlPlane.PublishAlertEvent"]
    SINK -->|"both nil"| ERR["relayLifecycles returns nil / errNoOutboxDestination"]
```

---

## 18. Config-Resolution Flow

```mermaid
flowchart TD
    CM["ConfigMap internal-developer-platform-config: default.yaml key (environment_management block, route templates)"] --> LOAD["config.Load"]
    DF["config/default.yaml (local and tests)"] --> LOAD
    ENVV["environment variables (DATABASE_URL, tokens, secrets)"] --> LOAD
    LOAD --> EC["EnvironmentManagementConfig"]
    EC --> MODE{"control_plane_fail_mode"}
    MODE -->|"fail_boot"| BOOT{"required URLs present?"}
    BOOT -->|"no"| REFUSE["module construction fails"]
    BOOT -->|"yes"| LIVE["live adapters"]
    MODE -->|"fail_503"| LIVE503["adapters built, calls answer 503 when a base URL is unset"]
    EC --> RT["route templates: routePath(key, default constant)"]
    EC --> RP["reaper: reaper_interval_seconds, drift_interval_seconds (required to start)"]
    EC --> LIM["limits: tenant_default_quota, jit_max_seconds, promo_soak_seconds, perimeter_soak_seconds, flow_warn_seconds"]
    EC -.->|"Known gap: read into config, no consumer"| UNUSED["env_ready_static_seconds, env_ready_preview_seconds, adopt_sla_seconds, env_stuck_seconds"]
```

---

## 19. Reaper Tick Order

> **Updated (`2026-12-30`):** Outbox relay is no longer step G of `PreviewReaperLifecycle.executeReaperSteps` (`environment-management.reaper.lifecycle.go:115-122`); it runs in `messaging.NewOutboxRelay` (`environment-management.module.go:383`).

```mermaid
flowchart LR
    T["tick"] --> A["reap expired previews"] --> B["reap orphan preview namespaces"] --> C["detect expiring flows"] --> D["expire elapsed flows"] --> E["promote soaked flows"] --> F["scan drift if due"]
```

Each step runs even if an earlier one failed; the first error is returned for logging.

---

## 20. Data Model (schema `environment_management`, 17 tables + `platform.idempotency_record`)

> **Updated (`2026-12-30`):** Three tables were added after `2026-12-09` (not shown in the ER diagram below): `edge_settings` (`20261214180000_create_environment_edge_settings.up.sql`, tenant-isolated via `idp_shared.apply_tenant_isolation`), `app_env_states` and `app_env_variables` (`20261222163000_create_app_env_vars_and_config.up.sql`, `FORCE ROW LEVEL SECURITY`, `ON DELETE RESTRICT` FK, `NOT is_secret OR plain_value IS NULL` check). Migration `20261209140000` also closed the empty-string RLS bypass and aligned all policies on `app.current_tenant_id`. `platform.idempotency_record` (`20261205150000`) lives in the `platform` schema.

```mermaid
erDiagram
    env_classes ||--o{ env_types : "class_ref FK"
    env_classes ||--o{ environments : "class_ref FK"
    env_types ||--o{ environments : "type_ref FK"
    environments ||--o{ cidr_allocations : "env_uid FK"
    environments ||--o{ ephemeral_previews : "env_uid FK"
    environments ||--o{ cross_env_flows : "source_env and target_env FK"
    environments ||--o{ promotions : "source_env and target_env FK"
    environments ||--o{ access_requests : "env_uid FK"
    tenant_projects ||--o{ project_onboarding_transitions : "project_record_id FK (RESTRICT)"
    env_classes {
        varchar id PK
        varchar name
        varchar folder_id
        jsonb allowed_regions
        varchar perimeter_id
        jsonb approver_roles
        bigint ttl_max_seconds
        integer max_quota_per_tenant
        varchar tf_state_bucket
        jsonb tf_state_kms_key_by_region
        jsonb freeze_windows
        integer version
    }
    env_types {
        varchar id PK
        varchar name
        varchar class_ref FK
        jsonb promotion_from
        jsonb gates
        jsonb required_apis
        boolean allow_emergency
        integer version
    }
    environments {
        varchar env_uid PK
        varchar tenant_ref "RLS strict"
        varchar app_ref
        varchar type_ref FK
        varchar class_ref FK
        varchar mode
        jsonb regions
        jsonb project_ids
        jsonb subnet_cidrs
        jsonb kms_keys
        varchar state
        timestamptz reap_at
        jsonb audit_findings
        varchar posture_status
        varchar retention_decision
        varchar billing_account
        integer version
    }
    cidr_allocations {
        varchar id PK
        varchar tenant_id "policy reads app.current_tenant_id"
        varchar env_class_id
        varchar region
        varchar env_uid FK
        varchar cidr "unique per class and region"
    }
    ephemeral_previews {
        varchar id PK
        varchar tenant_ref "RLS strict"
        varchar app_ref
        varchar pr_ref
        varchar env_uid FK
        bigint ttl_seconds
        timestamptz reap_at
        varchar state
        varchar namespace
        varchar dns_record
    }
    cross_env_flows {
        varchar id PK
        varchar tenant_ref "RLS or empty"
        varchar source_env FK
        varchar target_env FK
        varchar kind
        jsonb services
        jsonb methods
        jsonb identities
        varchar state
        timestamptz soak_until
        timestamptz expires_at
    }
    promotions {
        varchar id PK
        varchar tenant_ref "RLS or empty"
        varchar source_env FK
        varchar target_env FK
        varchar digest
        varchar plan_hash
        varchar requester
        varchar approver
        varchar state
        boolean emergency
    }
    access_requests {
        varchar id PK
        varchar tenant_ref "RLS or empty"
        varchar env_uid FK
        varchar requester
        varchar role
        bigint duration_seconds
        varchar state
        timestamptz expires_at
    }
    operation_ledger {
        varchar id PK
        varchar env_uid
        varchar tenant_ref "RLS or empty"
        varchar idempotency_key
        varchar operation_type
        varchar step
        varchar status
        varchar plan_hash
    }
    outbox {
        varchar id PK
        varchar tenant_ref "RLS or empty"
        varchar aggregate_type
        varchar aggregate_id
        varchar event_type
        text payload
        timestamptz published_at
    }
    tenant_projects {
        varchar id PK
        varchar tenant_id "RLS strict"
        varchar gcp_project_id
        varchar status
        bigint version
    }
    project_onboarding_transitions {
        varchar id PK
        varchar tenant_id "RLS strict"
        varchar project_record_id FK
        varchar from_status
        varchar to_status
    }
    retired_project_ids {
        varchar project_id PK
        timestamptz retired_at
    }
    processed_events {
        varchar event_id PK
        timestamptz processed_at
    }
```

`operation_ledger` has no foreign key to `environments` in the live schema. "RLS strict" means the policy is `tenant = current_setting('app.current_tenant', true)`; "RLS or empty" means the policy also passes when that setting is the empty string (known gap `FC-EM-17`).
