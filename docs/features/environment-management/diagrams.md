# Environment Management: Architectural & Runtime Diagrams

> [!NOTE]
> **Status: Archival / Earlier Design Set (`2026-12-07`, Sections 1–11).** Retained for historical context across PRs `#128`–`#145`. For the **code-verified diagram set** (Sections 12–20), see [diagrams-code-verified.md](./diagrams-code-verified.md). Known drift in this file: Section 6 uses `tenant_id` instead of `tenant_ref` on several tables and omits `edge_settings`, `app_env_states`, and `app_env_variables`; Section 1 omits direct `READY -> RETIRED` and `FAILED_NEEDS_HUMAN -> TEARING_DOWN` edges.

---

## 1. Environment & Ephemeral Preview Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> REQUESTED: "Request Received"
    REQUESTED --> PENDING_APPROVAL: "Policy Gate Requires Review"
    REQUESTED --> ADOPTING: "Mode = adopt"
    REQUESTED --> PROVISIONING: "Mode = create"
    PENDING_APPROVAL --> ADOPTING: "Approved (adopt)"
    PENDING_APPROVAL --> PROVISIONING: "Approved (create)"
    PENDING_APPROVAL --> RETIRED: "Rejected / Cancelled"

    ADOPTING --> ADOPTION_BLOCKED: "Audit Findings or Existing GCS .tfstate (Q-16)"
    ADOPTING --> PROVISIONING: "Audit Clean (Zero Findings)"
    ADOPTING --> FAILED_NEEDS_HUMAN: "Cloud / Plan Error"
    ADOPTION_BLOCKED --> ADOPTING: "POST /v1/environments/{env_uid}:re-audit"
    ADOPTION_BLOCKED --> RETIRING: "Abandoned"

    PROVISIONING --> READY: "HCL-JSON PR + tfplan Hash + KMS/GKE + VerifyPosture Pass"
    PROVISIONING --> FAILED_NEEDS_HUMAN: "PlanHash Mismatch / Delete in Adopt Plan / Posture Fail"
    FAILED_NEEDS_HUMAN --> PROVISIONING: "Operator Retry"
    FAILED_NEEDS_HUMAN --> RETIRING: "Retire After Triage"

    READY --> TEARING_DOWN: "Preview Expired or Deleted"
    READY --> RETIRING: "POST :retire (Retention Verified)"
    TEARING_DOWN --> RETIRED: "DNS -> IAP -> ArgoCD -> K8s Cleaned"
    RETIRING --> RETIRED: "30d Shutdown Window Complete"
```

---

## 2. Cross-Environment Flow State Machine (`EM-13`, `EC-E12`)

```mermaid
stateDiagram-v2
    [*] --> PENDING_APPROVAL: "POST /v1/flows"
    PENDING_APPROVAL --> DRY_RUN_SOAK: "ApproveFlow (perimeter_soak_seconds > 0)"
    PENDING_APPROVAL --> ACTIVE: "ApproveFlow (perimeter_soak_seconds == 0)"
    PENDING_APPROVAL --> REVOKED: "Rejected"

    DRY_RUN_SOAK --> ACTIVE: "Soak Elapsed & CheckDryRunViolations == false"
    DRY_RUN_SOAK --> REVOKED: "Cloud Logging Violation Detected -> Auto-Revoke"

    ACTIVE --> EXPIRING_WARNED: "Remaining TTL <= flow_warn_seconds"
    ACTIVE --> REVOKED: "POST /v1/flows/{id}:revoke"
    ACTIVE --> EXPIRED: "TTL Elapsed (Reaper Tick)"
    EXPIRING_WARNED --> REVOKED: "Manual Revoke"
    EXPIRING_WARNED --> EXPIRED: "TTL Elapsed"
```

---

## 3. WIF → STS → Function-Scoped SA Impersonation & API Bootstrap Flow

```mermaid
sequenceDiagram
    autonumber
    actor Operator as "Platform Admin (Terminal)"
    participant CLI as "idp install --bootstrap-gcp"
    participant Service as "EnvironmentRegistryService"
    participant Bootstrap as "Bootstrap HTTP Adapter"
    participant Meta as "GCE Metadata / OIDC"
    participant STS as "Google STS (/v1/token)"
    participant IAMCreds as "IAM Credentials API"
    participant GCP as "IAM v1 / CRM v3 APIs"

    Operator->>CLI: "idp install --bootstrap-gcp --gcp-topology=dual|nine_role"
    CLI->>Operator: "Confirm planned SAs, Folder IAM roles, TokenCreator [y/N]"
    Operator-->>CLI: "y (Approved)"
    CLI->>Bootstrap: "POST /v1/environments/bootstrap:gcp (ADC OAuth Token)"
    Bootstrap->>GCP: "POST/GET /v1/projects/{proj}/serviceAccounts (409 -> Idempotent GET)"
    Bootstrap->>GCP: "POST /v3/{folder}:getIamPolicy -> Merge Roles -> :setIamPolicy (ETag Retry 3x)"
    Bootstrap->>GCP: "Grant roles/iam.serviceAccountTokenCreator for runtime_sa"
    GCP-->>CLI: "ServiceAccountsMap (YAML config for service_accounts)"

    rect rgb(230, 240, 250)
        Note over Service,IAMCreds: "Runtime Least-Privilege Per-Operation Exchange"
        Service->>Meta: "GET /computeMetadata/v1/instance/service-accounts/default/token"
        Meta-->>Service: "Workload OIDC JWT"
        Service->>STS: "POST /v1/token (STS Token Exchange)"
        STS-->>Service: "Federated Access Token"
        Service->>IAMCreds: "POST /v1/projects/-/serviceAccounts/{role_sa}:generateAccessToken"
        IAMCreds-->>Service: "Short-Lived Scoped Token (<= token_lifetime_seconds)"
    end
```

---

## 4. Provisioning, Atomic IPAM CIDRs, Native HCL-JSON PR, & Saved `tfplan.binary` Pipeline

```mermaid
sequenceDiagram
    autonumber
    participant API as "REST Handler (/v1/environments)"
    participant Svc as "EnvironmentRegistryService"
    participant PG as "PostgreSQL (RLS + Ledger + IPAM)"
    participant KMS as "KMS v1 & GKE v1 Adapters"
    participant Git as "GitHub App / GitLab Adapter"
    participant CB as "Cloud Build (Terraform 1.8)"

    API->>Svc: "CreateOrAdoptEnvironment(req)"
    Svc->>PG: "AllocateRegionCIDR (INSERT INTO cidr_allocations ON CONFLICT Retry /22)"
    Svc->>PG: "SaveEnvironment & SaveOperation (status=PROVISIONING)"
    Svc->>KMS: "EnsureRegionalKMSAndCluster (KeyRing -> CryptoKey -> Private GKE + WIF)"
    KMS-->>Svc: "Regional KMS Key Paths"
    Svc->>Svc: "RenderTerraformMainHCL (terraform.backend.gcs + kms_encryption_key + All Required APIs + IAM Member)"
    Svc->>Git: "CommitTerraformAndOpenPR (RS256 App JWT -> Cached 1h Installation Token)"
    Git-->>Svc: "PR HTML URL"
    Svc->>CB: "ExecuteTerraformPlanStep (-out=tfplan.binary, -json on adopt)"
    alt "Adopt mode plan contains delete or delete+create"
        CB-->>Svc: "ValidateAdoptPlanJSON Error -> Mark FAILED_NEEDS_HUMAN (EC-E25)"
    else "Clean plan"
        CB-->>Svc: "SHA-256 plan_hash"
        Svc->>PG: "Persist operation_ledger.plan_hash"
        Svc->>CB: "ExecuteStepWithPlan (terraform apply -input=false tfplan.binary + _SAVED_PLAN_HASH check)"
        Svc->>Svc: "VerifyPosture (OrgPolicy + ACM + Deny + SharedVPC + Sinks)"
        Svc->>PG: "Transition READY + Append Outbox Event"
    end
```

---

## 5. Edge-First Ephemeral Preview Teardown Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Reaper as "PreviewReaperLifecycle / Delete Handler"
    participant Svc as "EnvironmentRegistryService"
    participant DNS as "Cloud DNS v1 Adapter"
    participant IAP as "IAP v1 Policy Adapter"
    participant CB as "Cloud Build Steps"
    participant Argo as "ArgoCDClient"
    participant K8s as "KubernetesClient"

    Reaper->>Svc: "DeletePreview(id) / CleanupOrphanPreviewEdge(id)"
    Svc->>DNS: "DELETE /dns/v1/projects/{p}/managedZones/{z}/rrsets/{record}./A"
    DNS-->>Svc: "200/404 DNS Record Removed"
    Svc->>IAP: "POST :getIamPolicy -> Strip preview:{id} -> POST :setIamPolicy"
    IAP-->>Svc: "200 IAP Binding Revoked"
    Svc->>CB: "Execute Workflow Steps (tearing_down -> preview_cloud)"
    Reaper->>Argo: "TriggerSync(prune=true)"
    Reaper->>K8s: "Delete Namespace (preview-{pr_ref})"
    Svc->>Svc: "Transition Environment & Preview -> RETIRED"
```

---

## 6. Relational Data Model & RLS Boundaries

```mermaid
erDiagram
    env_classes ||--o{ env_types : "class_ref"
    env_classes ||--o{ cidr_allocations : "env_class_id"
    env_classes {
        varchar id PK
        varchar name
        varchar folder_id
        jsonb allowed_regions
        varchar perimeter_id
        varchar tf_state_bucket
        jsonb tf_state_kms_key_by_region
    }
    environments ||--o{ cidr_allocations : "env_uid (ON DELETE RESTRICT)"
    environments ||--o{ operation_ledger : "env_uid"
    environments ||--o{ ephemeral_previews : "env_uid"
    environments ||--o{ cross_env_flows : "source_env / target_env"
    environments ||--o{ promotions : "target_env"
    environments {
        varchar env_uid PK
        varchar tenant_id
        varchar mode
        jsonb project_ids
        jsonb subnet_cidrs
        jsonb kms_keys
        varchar state
    }
    cidr_allocations {
        varchar tenant_id PK
        varchar id PK
        varchar env_class_id
        varchar region
        varchar cidr "UNIQUE (env_class_id, region, cidr)"
    }
    operation_ledger {
        varchar tenant_id PK
        varchar id PK
        varchar env_uid
        varchar idempotency_key
        varchar step
        varchar plan_hash "SHA-256 saved tfplan.binary hash"
        varchar status
    }
    cross_env_flows {
        varchar tenant_id PK
        varchar id PK
        varchar state
        timestamptz dry_run_started_at
        timestamptz soak_until
        timestamptz expires_at
    }
```

---

## 7. Full Cross-Layer Runtime Call Stack Topology

```mermaid
flowchart TD
    HTTP["HTTP Request (/v1/environments)"] --> CC["ContractChain (recover -> cors -> rejectChainViolations -> MaxBytesReader)"]
    CC --> RBAC["RBACMiddleware.RequirePermission (authz.Authorizer -> Redis/Postgres)"]
    RBAC --> IDEM["IdempotencyMiddleware.Wrap (PostgresIdempotencyStore / Redis Lock)"]
    IDEM --> RTR["EnvironmentManagementRouter (methodSplit / guard)"]
    RTR --> HDL["EnvironmentRegistryHandler (decodeStrictJSON / verifyPrincipalMatch)"]
    HDL --> SVC["EnvironmentRegistryService"]

    SVC --> DOM["Domain Rules & State Machines (RenderTerraformMainHCL / ValidateDataClassesForRegions / ValidateAdoptPlanJSON)"]
    SVC --> BRG["EnvCostBridge (src/app/bridges/env__cost.bridge.go -> 2s Hop + OTel)"]
    SVC --> PG["PostgresEnvironmentRegistryAdapter (RLS + cidr_allocations + operation_ledger + outbox)"]
    SVC --> CP["ControlPlaneHTTPAdapter & GCPBootstrapHTTPAdapter (WIF -> STS -> SA Impersonation / Cloud Build / KMS / GKE / GitHub App)"]
    SVC --> EDGE["DNS / IAP / ArgoCD / Kubernetes Clients (Edge-First Preview Teardown)"]
```

---

## 8. Adoption Quarantine & Self-Service `:re-audit` Decision Flow

```mermaid
flowchart TD
    START["POST /v1/environments (mode=adopt)"] --> BILL["EnvCostBridge.ResolveTenantBillingAccount (cost_allocation.tenant_billing_accounts)"]
    BILL --> AUDIT["AuditProject (IAM Bindings + SA Keys + External IP + Folder/Billing + GCS envs/project_id/*.tfstate)"]
    AUDIT --> CHK{"Any Audit Finding?"}
    CHK -->|"Yes (iam:*, billing:*, terraform:existing_state_conflict)"| QUAR["Persist ADOPTION_BLOCKED Quarantine"]
    QUAR --> REM["Operator Remediates GCP Project / Billing / State"]
    REM --> REAUD["POST /v1/environments/{env_uid}:re-audit (HandleEnvByUID -> ReAuditEnvironment)"]
    REAUD --> AUDIT
    CHK -->|"No (Zero Findings)"| INFRA["EnsureRegionalKMSAndCluster + RenderTerraformMainHCL (main.tf.json)"]
    INFRA --> PR["CommitTerraformAndOpenPR (RS256 GitHub App JWT / GitLab PAT)"]
    PR --> PLAN["Cloud Build ExecuteTerraformPlanStep (-out=tfplan.binary -json)"]
    PLAN --> DELCHK{"ValidateAdoptPlanJSON: Any delete or delete+create?"}
    DELCHK -->|"Yes"| ABORT["Abort Plan -> FAILED_NEEDS_HUMAN (EC-E25)"]
    DELCHK -->|"No"| APPLY["Persist operation_ledger.plan_hash -> ExecuteStepWithPlan -> VerifyPosture -> READY"]
```

---

## 9. Native Terraform HCL-JSON Resource & Backend Assembly Topology

```mermaid
flowchart LR
    CFG["EnvironmentClass + EnvironmentType + settings"] --> RES_BK{"class.TFStateBucket or settings.TFStateBucket set?"}
    RES_BK -->|"Empty"| FAIL_BK["422 ErrTerraformStateBucketMissing (Fail-Closed)"]
    RES_BK -->|"Set"| KMS_RES["Resolve kms_encryption_key (class.TFStateKMSKeyByRegion -> settings -> env.KMSKeys)"]
    KMS_RES --> TF_BLK["terraform.backend.gcs (bucket, prefix=envs/env_uid, kms_encryption_key)"]

    RES["Additive Resource Blocks (EM-19)"] --> R1["google_project (folder_id, billing_account)"]
    RES --> R2["google_project_service (DefaultRequiredGCPAPIs + envType.RequiredAPIs)"]
    RES --> R3["google_compute_shared_vpc_service_project (host_project when SharedVPCHosts set)"]
    RES --> R4["google_project_iam_member (Strictly Additive, Never _policy or _binding)"]
    IMP["Optional import Block (When mode=adopt)"] --> OUT["main.tf.json (Zero Non-Standard Top-Level Keys)"]
    TF_BLK --> OUT
    R1 --> OUT
    R2 --> OUT
    R3 --> OUT
    R4 --> OUT
```

---

## 10. Cross-Feature Module & Bridge Dependency Graph

```mermaid
flowchart LR
    MAIN["src/main.go (Composition Root)"] --> MOD_ENV["environment-management.module.go"]
    MAIN --> MOD_COST["cost-allocation.module.go"]
    MAIN --> MOD_RBAC["role-based-access-control.module.go"]
    MAIN --> MOD_CAT["service-catalog.module.go"]

    MOD_ENV -->|"ports.TenantBillingPort"| BR_EC["EnvCostBridge (env__cost.bridge.go)"]
    BR_EC -->|"CostBridgeProvider (2s Hop)"| MOD_COST

    MOD_COST -->|"CatalogLabelBridge"| BR_CC["CostCatalogBridge (cost__catalog.bridge.go)"]
    BR_CC -->|"CatalogBridgeProvider (2s Hop)"| MOD_CAT

    MOD_ENV -.->|"Router middleware.RBACMiddleware"| MOD_RBAC
    MOD_COST -.->|"Router middleware.RBACMiddleware"| MOD_RBAC
```

---

## 11. Promotion Image Attestation Bridge, Freeze Calendar, & Dual-Control PAM Flow (`#150`)

```mermaid
flowchart TD
    PROMO["POST /v1/environments/{target}/promotions"] --> FRZ{"IsFreezeWindowActive(tgtClass.FreezeWindows)?"}
    FRZ -->|"Active and Not Emergency"| DENY403["403 FORBIDDEN (ErrPromotionFreeze)"]
    FRZ -->|"Open or Emergency 2-Person"| IMG["EnvImageSecurityBridge.VerifyArtifactForPromotion (3s Hop + Kill Switch)"]
    IMG -->|"Unattested / Blocked"| DENY422["422 ErrPromotionAttestFail (Fail-Closed)"]
    IMG -->|"Admitted"| SAVE["Persist Promotion (PENDING_APPROVAL -> :approve)"]

    ACC["POST /v1/environments/{env_uid}/access-requests (requires_approval=true)"] --> PEND["AccessRequest (PENDING_APPROVAL)"]
    PEND --> APP["POST /v1/environments/{env_uid}/access/{id}:approve"]
    APP -->|"Approver == Requester"| ERR422["422 ErrAccessSelfApproval"]
    APP -->|"Distinct Approver"| PAM["RequestPAMGrant -> AccessRequest ACTIVE"]
```

---


## Additional Diagrams

- [Code-Verified Diagrams (Sections 12–20)](./diagrams-code-verified.md)
