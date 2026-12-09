# Architecture Decision Records (ADRs) — `environment-management`

> **Revision Scope (`2026-12-07`):** Consolidated architectural ledger covering all production hardening, security, persistence, Cloud Control Plane, GitOps, and Terraform decisions shipped across Issues `#128`–`#145`.

| ADR | Title | Issues / Commits | Status | Reversibility |
|---|---|---|---|---|
| **ADR-001** | Fail-Closed PostgreSQL Persistence, Restrictive FKs, & Zero Production Memory Fallbacks | `#134`, `#136`, `#138` (`da816c0`, `2c431c7`, `20df3cb`) | Accepted | Costly |
| **ADR-002** | Config-Driven Endpoint Templates, Shared Constants, & Static AST Gates | `#128`, `#132`, `#138`, `#140`, `#142` (`42d7832`, `5be28aa`, `73926fd`, `80dcc18`) | Accepted | Reversible |
| **ADR-003** | Swappable GitHost Adapters — Headless GitHub App (JWT) with PAT & Self-Hosted GitLab Backup | `#138`, `#142` (`20df3cb`, `80dcc18`) | Accepted | Reversible |
| **ADR-004** | WIF → STS → Function-Scoped SA Impersonation & Go-Native GCP SA/IAM API Bootstrapper | `#140`, `#142` (`73926fd`, `80dcc18`) | Accepted | Costly |
| **ADR-005** | VPC-SC Dry-Run Soak Workflow, Atomic Postgres IPAM CIDRs, Sovereignty, & Regional KMS/GKE | `#140` (`73926fd`) | Accepted | Costly |
| **ADR-006** | Adoption Quarantine Resume (`POST :re-audit`), GCS `.tfstate` Inspection, & Ordered DNS/IAP Teardown | `#140` (`73926fd`) | Accepted | Reversible |
| **ADR-007** | Native Terraform HCL-JSON PR Generation, CMEK `backend "gcs"`, Saved `tfplan.binary` Hash Ledger, & Adopt Plan Guard | `#144` (`dccb618`) | Accepted | Costly |
| **ADR-008** | Cloud Build Artifact Continuity, Create-Mode Dynamic Billing, Mandatory Retention, & Promotion/PAM Guards | `#150` | Accepted | Costly |
| **ADR-009** | Versioned environment registry: classes, types, environments, `If-Match` on `PATCH` | `EM-01`..`EM-04` | Accepted (known gap: no DB-level version check) | Reversible |
| **ADR-010** | Preview TTL clamp, extension limit, reaper loop and edge-first teardown | `P3-1`..`P3-4`, `EC-E11` | Accepted | Reversible |
| **ADR-011** | Promotions: digest-only, plan-hash dual control, freeze and attestation gates, rollout outcome | `EM-14`, `EC-E19` | Accepted (known gaps: approver from body, rollout outcome from caller) | Costly |
| **ADR-012** | Tenant isolation model: `app.current_tenant` GUC, FORCE RLS, tenant checks at the API | `DC-71`, `DC-72` | Accepted for the model; implementation has **known gaps**; fixes **Proposed** | Costly |
| **ADR-013** | Transactional outbox and reaper-driven relay | `DM-14` | Accepted for the write side; relay behaviour has a **known gap** | Reversible |
| **ADR-014** | Centralised configuration: `environment_management:` block and route templates in the ConfigMap | `ADR-002` | Accepted (known gap: ConfigMap and default file differ) | Reversible |

---

## ADR-001: Fail-Closed PostgreSQL Persistence, Restrictive FKs, & Zero Production Memory Fallbacks

- **Status:** Accepted (`2026-12-07`, Issues `#134`, `#136`, `#138`)
- **Context:**
  Previously, `environment-management.module.go` could silently construct in-memory provisioners and control-plane adapters when GCP/Git/CI URLs or `*sql.DB` were omitted—meaning a misconfigured staging or production server could appear healthy, mark environments `READY` in RAM, and lose state on restart. Separately, Data Contract v2.0 (`DC-18`, `DC-72`, `DC-118`) forbids `ON DELETE CASCADE` on relational foreign keys and mandates `FORCE ROW LEVEL SECURITY` on all tenant-scoped tables.
- **Alternatives Considered:**
  1. Keep automatic in-memory fallback outside local tests with a warning log — **Rejected:** dangerously masks broken production deploys (`P0`).
  2. Enforce Postgres-only repositories (`PostgresRegistryAdapter`, `PostgresRepository`) + HTTP `503` / boot failure (`ControlPlaneFailMode`: `fail_boot` or `fail_503`) + explicit test doubles confined strictly to `_test.go` — **Selected.**
- **Decision:**
  1. Remove `NewMemory*` constructors from all production files under `src/features/environment-management/`; `BuildModuleWithError` fails closed when `*sql.DB` (and injected test repos) is absent, and `validateControlPlaneBootConfig` blocks server boot when `control_plane_fail_mode: "fail_boot"` finds missing GCP/Git/CloudBuild coordinates.
  2. Fail closed with HTTP `503 Service Unavailable` at adapter call sites whenever downstream base URLs or kill switches block execution (`I-15`, `fail_503`).
  3. Replace `ON DELETE CASCADE` on `environment_management.project_onboarding_transitions` with `ON DELETE RESTRICT NOT VALID` → `VALIDATE CONSTRAINT` and enable `FORCE ROW LEVEL SECURITY` on `tenant_projects`, `project_onboarding_transitions`, and `cidr_allocations` (`20261207132000`, `20261207132050`, `20261207164500`).
  4. Resolve expected tenant GCP billing accounts across a decoupled hexagonal bridge (`EnvCostBridge` → `cost_allocation.tenant_billing_accounts`, failing closed when unconfigured/unavailable).
- **Consequences:** Misconfigured clusters cannot fake provisioning; test doubles live strictly inside `tests/environment_management_test_doubles_test.go`, guarded continuously by CI AST gate `TestEnvironmentManagementArchitecture_NoProdMemoryAndNoHardcodedEndpoints` (`P0`).

---

## ADR-002: Config-Driven Endpoint Templates, Shared Constants, & Static AST Contract Gates

- **Status:** Accepted (`2026-12-07`, Issues `#128`, `#132`, `#138`, `#140`, `#142`)
- **Context:**
  Hardcoded external GCP/GitHub/GitLab API URL paths, base URLs, SA email mappings, and IAM role lists in adapter Go files prevented air-gapped/sandbox overrides, duplicated constants, and violated `3.shared.code.writing.rule.md` and `G-09`/`S-03`. Unbounded `http.Client{}` allocations and raw `go func()` calls also risked FD exhaustion and dropped telemetry spans.
- **Decision:**
  1. Externalize every external URL template (`gcp_*_path`, `github_*_path`, `gitlab_*_path`, `gcp_oauth_scope`) into `config/endpoints.yaml` under `external.environment_management`, and resolve them exclusively via `resolveConfiguredEndpoint(endpoints, constants.ExtEndpointKey*, ...)`.
  2. Externalize role-to-SA mappings (`service_accounts`), bootstrap IAM topologies (`bootstrap_profiles.dual`, `bootstrap_profiles.nine_role`), state bucket/KMS keys, DNS/IAP targets, WIF audience, and Cloud Build project IDs into `config/default.yaml` + `config/env.schema` + `src/infra/config/config.go` (`EnvironmentManagementConfig`), keeping zero hardcoded URLs, SA IDs, or role arrays inside `internal/`.
  3. Mandate `resilience.NewHTTPClient` (blocking cross-host redirects `I-146`, 4 MiB body cap `I-147`), `instrument.Launch` (context/trace propagation `OB-50`), `<= 30`-line functions (`LEN-30`), `<= 5` parameters (`PARAM-5`), zero mid-function comments (`CMT-0`), and typed structs (zero `any`/`interface{}`).
- **Verification:** Enforced on every commit by `scripts/check/check-all-contracts.sh` and `environment_management_architecture_test.go`.

---

## ADR-003: Swappable GitHost Adapters — Headless GitHub App with Fine-Grained PAT & Self-Hosted GitLab Backup

- **Status:** Accepted (`2026-12-07`, Issues `#138`, `#142`)
- **Context:**
  `environment-management` opens GitOps pull/merge requests containing rendered Terraform stacks (`main.tf.json`). Relying solely on a single GitHub vendor mechanism creates lock-in if GitHub pricing/licensing changes, while traditional GitHub Apps often stall because operators assume an inbound public webhook server is mandatory.
- **Decision:**
  Implement a strategy factory `NewGitHostAdapter` (`environment-management.githost.http.adapter.go`) selectable via `config.git_provider` (`"github"` | `"gitlab"`) with credential resolution prioritized as follows:
  1. **Headless GitHub App (Primary for GitHub, No Webhook URL):** When `github_app_id`, `github_app_installation_id`, and `github_app_private_key_pem` are set, `mintGitHubAppJWT` signs an RS256 JWT (`iss = app_id`, `iat = now - 60s`, `exp = now + 9m`) using `github.com/golang-jwt/jwt/v5`, exchanges it at `POST /app/installations/{installation_id}/access_tokens` (`github_app_installation_token_path`), and caches the **1-hour** installation token under a `sync.Mutex` (`ControlPlaneHTTPAdapter`) until 60s before expiry. Inbound webhooks remain **disabled** because PR automation is strictly outbound.
  2. **Fallback A — Repo-Scoped Fine-Grained GitHub PAT (`git_host_token: "github_pat_..."`):** Automatically used when GitHub App fields are empty.
  3. **Fallback B — Self-Hosted / Open-Source GitLab CE/EE (`git_provider: "gitlab"`):** `GitLabGitHostAdapter` commits and opens MRs via GitLab REST v4 (`/api/v4/projects/%s/repository/commits`, `/merge_requests`) using a Project Access Token (`glpat-*`) over the dedicated `git_host_token` credential (isolated from GCP STS tokens).

```mermaid
sequenceDiagram
    participant Svc as EnvironmentRegistryService
    participant GH as GitHubGitHostAdapter
    participant Cache as Token Cache (sync.Mutex)
    participant API as GitHub REST API v3

    Svc->>GH: CommitTerraformAndOpenPR(stack, branch, main.tf.json)
    GH->>Cache: Check cachedGitToken (expires > now + 60s?)
    alt Cache Miss or Near Expiry
        GH->>GH: mintGitHubAppJWT (RS256, 9m TTL via golang-jwt/jwt/v5)
        GH->>API: POST /app/installations/{id}/access_tokens (Bearer JWT)
        API-->>GH: 201 {token: ghs_..., expires_at: +1h}
        GH->>Cache: Store token + expires_at
    end
    GH->>API: GET /repos/{owner}/{repo}/git/ref/heads/{base}
    GH->>API: POST /repos/{owner}/{repo}/git/refs
    GH->>API: PUT /repos/{owner}/{repo}/contents/environments/{stack}/main.tf.json
    GH->>API: POST /repos/{owner}/{repo}/pulls
    API-->>Svc: Pull Request HTML URL
```

### Headless GitHub App Setup & Fallback Runbook
1. **GitHub UI:** *Settings → Developer settings → GitHub Apps → New GitHub App* → set **Homepage URL** (`https://github.com/<owner>/<gitops-repo>`), **uncheck `Webhook -> Active`** (leave Webhook URL blank), grant repository permissions **Contents: Read & write**, **Pull requests: Read & write**, **Metadata: Read-only** → select **Only on this account** → create App → generate private key (`.pem`) → install onto the single GitOps repo → capture `<installation_id>` from URL `/settings/installations/<installation_id>`.
2. **Runtime Config:** Set `git_provider: "github"`, `git_host_base_url: "https://api.github.com"`, `github_owner`, `github_repo`, and export `ENV_MGMT_GITHUB_APP_ID`, `ENV_MGMT_GITHUB_APP_INSTALLATION_ID`, `ENV_MGMT_GITHUB_APP_PRIVATE_KEY_PEM`.
3. **Fallback Setup:** Omit `ENV_MGMT_GITHUB_APP_*` and export `ENV_MGMT_GIT_HOST_TOKEN="github_pat_..."` (repo-scoped Fine-Grained PAT), or switch to GitLab via `ENV_MGMT_GIT_PROVIDER="gitlab"`, `ENV_MGMT_GIT_BASE_URL`, `ENV_MGMT_GITLAB_PROJECT_ID`, `ENV_MGMT_GIT_HOST_TOKEN="glpat-..."`.

---

## ADR-004: WIF → STS → Function-Scoped SA Impersonation & Go-Native GCP API Bootstrapper

- **Status:** Accepted (`2026-12-07`, Issues `#140`, `#142`)
- **Context:**
  Single static `BearerToken` credentials violate least-privilege boundaries (`EM-06`) and leak across Git hosts, while manual `gcloud` bash scripts omit critical write roles (Cloud KMS, GKE, Shared VPC, Service Usage, Billing, Access Context Manager, Cloud DNS, IAP, PAM) and mismatch the 9 `RoleSA*` keys (`system.constants.go`).
- **Decision:**
  1. **Dynamic Per-Call WIF Exchange (`TokenForSARole`):** When `service_accounts[role]` is populated, `ControlPlaneHTTPAdapter` and `GCPHTTPProvisionerAdapter` (wired via `wireTokenProvider` in `environment-management.module.go`) fetch the workload OIDC JWT from GCE metadata (`runtime_oidc_token` or `gcp_metadata_token_path`), exchange it at Google STS (`gcp_sts_token_path`), and mint a short-lived (`<= token_lifetime_seconds`) impersonated token via `gcp_sa_impersonate_path` for the exact operation role (`verifier`, `project_factory`, `iam_binder`, `api_enabler`, `network_attacher`, `logging`, `billing_linker`, `perimeter_manager`, `pam_manager`). Git calls never receive GCP STS tokens (`git_host_token` / App token only).
  2. **Go-Native API Bootstrapper (`POST /v1/environments/bootstrap:gcp` & `idp install --bootstrap-gcp`):** Instead of imperative `gcloud` shell scripts, [`environment-management.bootstrap.http.adapter.go`](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters/environment-management.bootstrap.http.adapter.go) reads topologies strictly from `config/default.yaml` (`bootstrap_profiles`), acquires terminal ADC credentials (`google.DefaultTokenSource`), idempotently creates SAs (`409` → `GET`), applies folder/organization IAM policies via 3x ETag read-modify-write, and binds `roles/iam.serviceAccountTokenCreator` for `runtime_sa`.
  3. **Topologies & Roles (`dual` vs `nine_role`):**

| Topology | Created Service Accounts | Granted Roles | Mapped `service_accounts` Keys |
|---|---|---|---|
| **`dual`** | `sa-env-reader`, `sa-env-provisioner` | Reader: `roles/viewer`, `roles/iam.securityReviewer`, `roles/cloudasset.viewer`, `roles/logging.viewer`, `roles/storage.objectViewer`<br>Provisioner: `resourcemanager.projectCreator`, `serviceusage.serviceUsageAdmin`, `billing.user`, `resourcemanager.projectIamAdmin`, `compute.xpnAdmin`, `accesscontextmanager.policyAdmin`, `cloudkms.admin`, `container.admin`, `dns.admin`, `iap.admin`, `logging.configWriter`, `privilegedaccessmanager.admin`, `storage.admin` | All 9 `RoleSA*` keys mapped cleanly across the 2 SAs |
| **`nine_role`** | 9 dedicated SAs (`sa-project-factory`, `sa-iam-binder`, `sa-api-enabler`, `sa-network-attacher`, `sa-logging`, `sa-verifier`, `sa-billing-linker`, `sa-perimeter-manager`, `sa-pam-manager`) | Each SA strictly restricted to its single-domain role set | 1:1 mapping per `RoleSA*` key |

  4. **Terminal Permission Gate:** `idp install --bootstrap-gcp` prompts `[y/N]` interactively in the user's terminal before issuing any IAM mutation unless `--dry-run` or `--yes` is explicitly passed.

---

## ADR-005: Perimeter Dry-Run Soak, Atomic Postgres IPAM CIDRs, Sovereignty, & Regional KMS/GKE

- **Status:** Accepted (`2026-12-07`, Issue `#140`, `EM-13`, `EC-E05`, `EC-E09`, `EC-E12`)
- **Context:**
  Direct perimeter activation risks breaking live production traffic, concurrent `add-region` calls can allocate overlapping Shared VPC CIDRs, non-sovereign regions violate `eu-pii`/`fedramp` compliance, and newly provisioned environments lacked regional KMS CMEK rings/keys and private GKE clusters.
- **Decision:**
  1. **Perimeter Dry-Run Soak (`EM-13`, `EC-E12`):** When `perimeter_soak_seconds > 0`, `ApproveFlow` calls `StageDryRunFlowControls` (`useExplicitDryRunSpec: true`), transitions the flow to `DRY_RUN_SOAK` (cross-env literal references remain blocked in `RenderEnvironmentConfig`), and sets `soak_until`. On ticker sweeps, `PreviewReaperLifecycle` invokes `PromoteSoakedFlows` → `CheckDryRunViolations` (`gcp_logging_entries_list_path`): any logged perimeter violation auto-revokes the flow (`REVOKED`); clean soak logs promote it to `ACTIVE`, enforce live perimeter rules + time-bounded conditional IAM (`roles/viewer`) + K8s `NetworkPolicy` + ArgoCD sync.
  2. **Atomic IPAM CIDRs (`EC-E09`) & Data Sovereignty:** `20261207164500` adds `cidr_allocations` (`UNIQUE (env_class_id, region, cidr)`, `FORCE ROW LEVEL SECURITY`) with `AllocateRegionCIDR` + `NextFreeRegionCIDR` (`/22` blocks). `ValidateDataClassesForRegions` rejects `eu-pii`/`gdpr`/`sovereign-eu` outside `europe-*` and `fedramp`/`itar`/`us-sovereign` outside `us-*` (`422 RULE_VIOLATED`).
  3. **Regional KMS CMEK & Private GKE (`EC-E05`):** `EnsureRegionalKMSAndCluster` provisions per-region Cloud KMS KeyRing + CMEK CryptoKey and private GKE cluster (`enablePrivateNodes`, `enablePrivateEndpoint`, Workload Identity pool `<project>.svc.id.goog`) backed by the allocated subnet CIDR.

---

## ADR-006: Adoption Quarantine Resume (`POST :re-audit`), GCS `.tfstate` Inspection, & Ordered Preview Teardown

- **Status:** Accepted (`2026-12-07`, Issue `#140`, `Q-16`, `EC-E25`)
- **Context:**
  Adopted projects containing pre-existing Terraform state in GCS create split-brain state risks, quarantined `ADOPTION_BLOCKED` environments had no self-service resume endpoint once remediated, and deleting an ephemeral preview's K8s Namespace/Argo app before removing Cloud DNS and IAP bindings risked dangling ingress routes.
- **Decision:**
  1. **GCS `.tfstate` Inspection & `:re-audit`:** `AuditProject` queries `gcp_gcs_objects_list_path` under prefix `envs/<project_id>` to surface `HasExistingTFState` (`terraform:existing_state_conflict`). Once operators remediate findings, `POST /v1/environments/{env_uid}:re-audit` transitions `ADOPTION_BLOCKED` → `ADOPTING` → re-audits → on zero findings promotes through `PROVISIONING` → `VerifyPosture` → `READY`.
  2. **Strict Edge-First Preview Teardown:** Both `DeletePreview` and orphan cleanup (`CleanupOrphanPreviewEdge`) execute `CleanupPreviewEdgeResources` (**Cloud DNS RRSet `DELETE`** → **IAP policy binding strip**) strictly *before* preview workflow steps and ArgoCD/K8s Namespace deletion.

---

## ADR-007: Native Terraform HCL-JSON PR Generation, Locked CMEK `backend "gcs"`, Saved `tfplan.binary` Hash Ledger, & Adopt Plan Guard

- **Status:** Accepted (`2026-12-07`, Issue `#144`, `EM-18`, `EM-19`, `EM-20`, `EM-21`, `EM-25`, `EC-E19`, `EC-E25`)
- **Context:**
  While `:download-config` previously generated structured JSON, three production gaps remained on `main`: (1) `provisionWithControlPlane` and `syncUpdatedEnvironmentInfra` still committed raw `TerraformRenderedConfig` summary structs (`stack_name`, `env_uid`, `active_flow_count`) into PRs, which native `terraform init/plan` rejects without a wrapper module; (2) `TerraformBackendGCS` serialized `"encryption_key"` instead of Terraform's actual GCS backend field `"kms_encryption_key"`, fell back silently to a synthetic `"idp-tfstate-<tenant>"` bucket, omitted `EnvironmentClass` per-region KMS keys, and emitted only `compute.googleapis.com` for `google_project_service`; (3) `OperationLedgerEntry` had no `plan_hash` column, and `ExecuteStep` neither saved/hashed `tfplan.binary` nor checked adoption `terraform plan -json` output for destructive changes.
- **Decision:**
  1. **Strict HCL-JSON Root Schema (`RenderTerraformMainHCL`):** Both PR commits and `:download-config`'s `main.tf.json` now emit strictly native Terraform top-level keys (`"terraform"`, `"resource"`, and optional `"import"` in adoption mode — zero custom summary fields). `provisionRegionalInfra` now runs **prior** to rendering PR HCL-JSON so regional CMEK KMS keys populate `backend "gcs"` on the initial commit.
  2. **Locked CMEK GCS Backend (`EM-20`, `EM-21`):** `TerraformBackendGCS` uses HashiCorp's exact attribute `"kms_encryption_key"` (resolved in priority `EnvironmentClass.TFStateKMSKeyByRegion[region]` → `settings.TFStateKMSKey` → `env.KMSKeys[region]`) with stack prefix `"envs/" + env.EnvUID`. Synthetic Go bucket fallbacks are eliminated: when both `class.TFStateBucket` and `settings.TFStateBucket` are empty, rendering fails closed with `ErrTerraformStateBucketMissing` (`422`).
  3. **Complete Additive Resources (`EM-19`):** Emits `google_project`, `google_project_service` across all `contracts.DefaultRequiredGCPAPIs` + per-type `RequiredAPIs`, `google_compute_shared_vpc_service_project`, and strictly additive `google_project_iam_member` (never authoritative `google_project_iam_policy` or `_binding`).
  4. **Saved `tfplan.binary` Hash & Adoption Guard (`EM-18`, `EC-E19`, `EC-E25`):** Migration `20261207184500` adds `plan_hash` to `operation_ledger` (`tf_state_bucket` and `tf_state_kms_key_by_region` to `env_classes`). During provisioning, `terraform_plan` runs `ExecuteTerraformPlanStep` (`terraform plan -chdir=environments/<id> -out=tfplan.binary`, appending `-json` on `adopt`), validates parsed `resource_changes[].change.actions` via `ValidateAdoptPlanJSON` to abort on any `"delete"` or `["delete","create"]` replace action, persists `op.PlanHash`, and enforces `terraform_apply` exclusively through `ExecuteStepWithPlan` (`terraform apply -input=false tfplan.binary`) with `planHash` verification.

```mermaid
flowchart LR
    A["1. Allocate IPAM CIDRs & Provision KMS/GKE"] --> B["2. RenderTerraformMainHCL (backend.gcs + kms_encryption_key + All Required APIs + Additive IAM)"]
    B --> C["3. Commit main.tf.json & Open PR (Headless GitHub App / GitLab)"]
    C --> D["4. Cloud Build: terraform_plan (-out=tfplan.binary, -json on adopt)"]
    D -->|"Adopt delete/replace?"| E["Abort -> FAILED_NEEDS_HUMAN (EC-E25)"]
    D -->|"Clean plan_hash"| F["5. Persist SHA-256 plan_hash in operation_ledger"]
    F --> G["6. Cloud Build: terraform_apply (-input=false tfplan.binary + _SAVED_PLAN_HASH check)"]
    G --> H["7. VerifyPosture -> READY"]
```

- **Consequences:** Native Terraform CLI and Cloud Build can initialize, plan, verify, and apply generated stacks directly without custom wrapper modules; unconfigured state buckets fail fast; adoption plans cannot silently destroy or recreate pre-existing cloud resources.

---

## Appendix A: Migration Ledger Shipped on `2026-12-07`

| Migration Version | Target Tables & Changes | Safety / Data Contract Invariants |
|---|---|---|
| `20261207132000` | `project_onboarding_transitions` FK `em_trans_project_fk` switched from `ON DELETE CASCADE` to `ON DELETE RESTRICT` | `DC-18` (no cascading audit loss), `DC-118` (`NOT VALID` → `VALIDATE CONSTRAINT`, `lock_timeout = 3s`) |
| `20261207132050` | `tenant_projects` RLS hardening (`FORCE ROW LEVEL SECURITY`) | `DC-72` (tenant boundary enforced even for table owners) |
| `20261207164500` | `cidr_allocations` table + `environments.subnet_cidrs`, `environments.kms_keys`, `cross_env_flows.dry_run_started_at`, `cross_env_flows.soak_until` | Composite `PRIMARY KEY (tenant_id, id)`, `UNIQUE (env_class_id, region, cidr)`, `ON DELETE RESTRICT`, `FORCE ROW LEVEL SECURITY` |
| `20261207184500` | `env_classes.tf_state_bucket`, `env_classes.tf_state_kms_key_by_region`, `operation_ledger.plan_hash` | Backward-compatible `ADD COLUMN IF NOT EXISTS` metadata-only DDL (`lock_timeout = 3s`) |

## Appendix B: New & Hardened Endpoints, Configuration, & Cross-References

- **API Endpoints Added / Hardened Today:**
  - `POST /v1/environments/bootstrap:gcp` — Config-driven Go GCP SA/IAM API bootstrapper (`dual` / `nine_role`, `dry_run`, ETag retry).
  - `POST /v1/environments/{env_uid}:re-audit` — Re-runs `AuditProject` (including GCS `.tfstate` scan) on quarantined `ADOPTION_BLOCKED` environments and resumes provisioning.
  - `GET /v1/environments/{env_uid}:download-config` (`?format=json|zip`) — Serves verified pure HCL-JSON `main.tf.json`, `terraform.auto.tfvars.json`, `k8s-namespace.yaml`, and `import.tf.json` with `X-Config-Digest-SHA256`.

---

## Appendix C: End-to-End Runtime Call Stacks

Every path below reflects the exact runtime composition in `src/main.go`, `src/infra/middleware/`, `src/app/bridges/`, `src/cmd/idp/`, and `src/features/environment-management/`.

### C.1 HTTP Environment Create / Adopt Runtime Call Stack (`POST /v1/environments`)

```text
main() [src/main.go]
 └─► chassis.Run(describeService(), os.Args[1:], os.Environ()) [src/app/bootstrap]
      ├─► buildAppServices -> buildCoreDomainModules -> buildEnvironmentRegistry(...)
      │    └─► env__cost.bridge.go: NewEnvCostBridge(CostAllocationModule.BridgeProvider())
      └─► registerAppAPIRoutes -> EnvironmentManagementRouter.RegisterRoutes(mux)
           │
           ▼ [Incoming HTTP POST /v1/environments]
ContractChain(cfg.API, mux) [src/infra/middleware/http_chain.middleware.go]
 ├─► recoverMiddleware -> corsMiddleware
 ├─► rejectChainViolations (context.DeadlineExceeded / MaxHeaderBytes / preAuthLimiter / Accept: application/json / Content-Type: application/json 415)
 └─► http.MaxBytesReader
      │
      ▼ [Matched Route: EndpointEnvironments]
EnvironmentManagementRouter.methodSplit -> HandleEnvironments [environment-management.router.go]
 ├─► RBACMiddleware.RequirePermission(authz.ResourceEnvironments, authz.ActionWrite, ...) [rbac.middleware.go]
 │    └─► RBACAuthzProvider.AuthenticateAndAuthorizeHTTP -> RedisRevocationAdapter -> PostgresRBACAdapter
 └─► IdempotencyMiddleware.Wrap -> PostgresIdempotencyStore / Redis [idempotency.middleware.go]
      └─► EnvironmentRegistryHandler.HandleEnvironments -> handleCreateEnv [environment-management.registry.handler.go]
           └─► decodeStrictJSON[CreateEnvironmentRequest] -> verifyPrincipalMatch(r, req.TenantID)
                └─► EnvironmentRegistryService.CreateOrAdoptEnvironment(ctx, req) [environment-management.registry.service.go]
                     ├─► PlanEnvironment -> ValidateDataClassesForRegions -> AllocateRegionCIDR (PG cidr_allocations)
                     ├─► resolveExpectedBilling -> EnvCostBridge.ResolveTenantBillingAccount [2s hop timeout + OTel span]
                     ├─► resolveAdoptionAudit -> ControlPlaneHTTPAdapter.AuditProject (GCS .tfstate scan + IAM + billing check)
                     │    └─► [If findings > 0] SaveEnvironment(state = ADOPTION_BLOCKED) + outbox event
                     └─► [If clean] provisionWithControlPlane(ctx, &env, &op)
                          ├─► provisionRegionalInfra -> ControlPlaneHTTPAdapter.EnsureRegionalKMSAndCluster (KMS KeyRing/Key + Private GKE)
                          ├─► renderPRMainHCL -> RenderEnvironmentTerraform -> rules.RenderTerraformMainHCL (HCL-JSON + backend.gcs + kms_encryption_key)
                          ├─► ControlPlaneHTTPAdapter.CommitTerraformAndOpenPR (GitHub App RS256 JWT / GitLab PAT)
                          └─► executeProvisionStepsWithPlan
                               ├─► [step == terraform_plan] ControlPlaneHTTPAdapter.ExecuteTerraformPlanStep (-out=tfplan.binary, -json adopt check via ValidateAdoptPlanJSON) -> op.PlanHash
                               └─► [step == terraform_apply] verify op.PlanHash != "" -> ExecuteStepWithPlan(ctx, envUID, "terraform_apply", op.PlanHash)
```

### C.2 Adoption Remediation & Resume Stack (`POST /v1/environments/{env_uid}:re-audit`)

```text
ContractChain -> RBACMiddleware(ActionWrite) -> IdempotencyMiddleware
 └─► EnvironmentRegistryHandler.HandleEnvByUID -> handleReAuditEnv
      └─► EnvironmentRegistryService.ReAuditEnvironment(ctx, envUID, in)
           └─► executeReAudit(ctx, env, in)
                ├─► Verify env.State == ADOPTION_BLOCKED (else 409 CONFLICT)
                ├─► resolveExpectedBilling -> EnvCostBridge.ResolveTenantBillingAccount
                ├─► ControlPlaneHTTPAdapter.AuditProject (TokenForSARole("verifier") -> WIF -> STS -> SA impersonation)
                │    └─► checkExistingGCSState (gcp_gcs_objects_list_path envs/<project_id>)
                ├─► [Findings still > 0] SaveEnvironment(ADOPTION_BLOCKED, findings)
                └─► [Zero findings] Transition ADOPTION_BLOCKED -> PROVISIONING -> provisionWithControlPlane -> VerifyPosture -> READY
```

### C.3 Terminal GCP Control-Plane Bootstrapper Stack (`idp install --bootstrap-gcp`)

```text
main() [src/cmd/idp/main.go]
 └─► runInstallWithArgs(args) [src/cmd/idp/gcp_bootstrap.go]
      └─► runGCPBootstrapCLI(args)
           ├─► parseGCPBootstrapFlags -> confirmTerminalPrompt("[y/N]", unless --dry-run / --yes)
           ├─► resolveCLIAdminToken -> config.LoadConfig -> google.DefaultTokenSource(scope)
           └─► invokeBootstrapEndpoint -> POST /v1/environments/bootstrap:gcp (resilience.NewHTTPClient, Idempotency-Key)
                │
                ▼ [API Server]
           ContractChain -> RBACMiddleware(ActionWrite) -> IdempotencyMiddleware
            └─► EnvironmentRegistryHandler.HandleBootstrapGCP
                 └─► EnvironmentRegistryService.BootstrapGCPControlPlane
                      └─► GCPBootstrapHTTPAdapter.BootstrapControlPlane [environment-management.bootstrap.http.adapter.go]
                           ├─► Read config/default.yaml bootstrap_profiles (dual | nine_role)
                           ├─► POST /v1/projects/{proj}/serviceAccounts (409 Conflict -> GET)
                           ├─► POST /v3/{folder}:getIamPolicy -> Merge bindings -> :setIamPolicy (3x ETag retry)
                           └─► Bind roles/iam.serviceAccountTokenCreator for runtime_sa -> return ServiceAccountsMap
```

### C.4 Preview Reaper, Soak Promotion, & Ordered Teardown Stack

```text
startAppWorkers [src/main.go] -> PreviewReaperLifecycle.Start(ctx) [environment-management.reaper.lifecycle.go]
 └─► instrument.Launch(runCtx, l.runLoop) -> ticker.C -> l.runOnce(loopCtx)
      ├─► EnvironmentRegistryService.ReapExpiredPreviews -> DeletePreview(ctx, id)
      │    ├─► CleanupPreviewEdgeResources (Cloud DNS RRSet DELETE -> IAP getIamPolicy/strip/setIamPolicy)
      │    ├─► ControlPlaneHTTPAdapter.ExecuteStep (tearing_down / preview_cloud)
      │    ├─► ArgoCDClient.TriggerSync(prune=true) -> KubernetesClient.DeleteNamespace("preview-" + prRef)
      │    └─► Transition Preview & Environment -> RETIRED + AppendOutbox
      ├─► PreviewReaperLifecycle.reapOrphanPreviewNamespaces (K8s scan -> CleanupOrphanPreviewEdge -> teardown)
      └─► EnvironmentRegistryService.PromoteSoakedFlows -> CheckDryRunViolations -> ACTIVE or auto-REVOKED
```

- **Related Documentation:**
  - Sequence, State Machine, Teardown, Cross-Feature & Call-Stack Diagrams → [`diagrams.md`](./diagrams.md)
  - Production Failure Modes & Recovery Playbooks → [`failure-cases.md`](./failure-cases.md)

---

## ADR-008: Cloud Build Artifact Continuity, Create-Mode Dynamic Billing, Mandatory Retention, & Promotion/PAM Guards

- **Status:** Accepted (`2026-12-08`, Issue `#150`)
- **Context:** Auditing [business-logic.md](./business-logic.md) against runtime adapters revealed five remaining production gaps: (1) `ExecuteTerraformPlanStep` and `ExecuteStepWithPlan` invoked separate Cloud Build runs without GCS `tfplan.binary` transport and synthesized string plan hashes when Cloud Build omitted `planHash`/`planJson`, while `ExecuteStep` passed non-Terraform lifecycle steps (`dns`, `workloads`, `project_shutdown`) straight to `hashicorp/terraform:1.8`; (2) `CreateOrAdoptEnvironment` omitted `EnvCostBridge` billing resolution in `mode=create` (`EC-E01`); (3) `RetireEnvironment` treated `retention_decision` as optional instead of enforcing `ErrRetentionRequired` (`EC-E14`) and did not invoke CRM v3 project deletion; (4) `AuditProject` missed `storage.googleapis.com/Bucket` exposure and conflicting perimeter assets (`EC-E04`); and (5) `CreatePromotion` relied on caller-supplied booleans rather than `EnvImageSecurityBridge` (`EM-14`) or persisted `FreezeWindows`, while `CreateAccessRequest` lacked dual-control peer approval (`EM-05`).
- **Decision:**
  1. **Multi-Step Cloud Build & GCS `tfplan.binary` Continuity:** `ExecuteTerraformPlanStep` submits `init -input=false` -> `plan -out=tfplan.binary` -> (`show -json` on adopt) -> `gsutil cp` to `gs://<tf_state_bucket>/plans/<id>/tfplan.binary` and refuses missing `planHash`/`planJson` (`resolvePlanHashFromBuild`). `ExecuteStepWithPlan` restores `tfplan.binary` from GCS and runs `init` + `apply -input=false tfplan.binary`, while `ExecuteStep` translates workflow steps cleanly (`resolveCloudBuildStepForID` / ArgoCD sync).
  2. **Dynamic Billing on `mode=create` & Mandatory Retention Retirement:** `applyCreateBillingAccount` queries `EnvCostBridge.ResolveTenantBillingAccount` for `mode=create` (`ErrBillingAccountRequired` fail-closed), persists `environments.billing_account` (`20261208100000`), and populates `google_project.billing_account`. `RetireEnvironment` enforces `ValidateRetireRequest` (`ErrRetentionRequired` on static classes) and calls `RetireEnvironmentResources` (`DELETE /v3/projects/{project_id}`).
  3. **Freeze Windows, `EnvImageSecurityBridge`, & Dual-Control PAM Approval:** `CreatePromotion` evaluates `EnvironmentClass.FreezeWindows` (`IsFreezeWindowActive`) and invokes `EnvImageSecurityBridge.VerifyArtifactForPromotion` (`src/app/bridges/env__imagesecurity.bridge.go`, 3s hop, fail-closed). `POST /v1/environments/{env_uid}/access/{id}:approve` enforces `ApproveAccessRequest` (`approver != requester`) prior to `RequestPAMGrant`.
- **Consequences:** Static retirement, Cloud Build `tfplan` portability, create-mode billing assignment, promotion image attestation, and dual-control PAM approvals are enforced end-to-end across REST, Postgres, Cloud Build, and cross-feature bridges.



---

## Code-Verified Addendum (`2026-12-09`)

ADR-009 to ADR-014 record decisions that exist in `src/features/environment-management` on `2026-12-09`, read from the code (service, rules, machine, lifecycle, router, migrations) and checked against the live `idp_db` schema `environment_management`. The table above now also lists ADR-008, which existed below but was missing from the index. Statements about behaviour the code does not have are marked **Planned** or **Known gap**.

---

## ADR-009: Versioned Environment Registry

- **Status:** Accepted (`2026-12-09`)
- **Context:** Environments must be created from governed templates (class and type), not from free-form input, and must be adoptable from existing projects.
- **Decision:**
  1. `env_classes` (folder, allowed regions, perimeter, approver roles, TTL max, freeze windows, tenant quota, state bucket, KMS keys per region) and `env_types` (class reference, `promotion_from`, gates, required APIs, `allow_emergency`) are upserted through `GET/POST/PATCH /v1/env-classes` and `/v1/env-types`. Both carry a `version` column.
  2. `POST /v1/environments:plan` validates the request, the region subset of the class, data-class and region sovereignty, and allocates opaque project ids. `POST /v1/environments` runs the same plan, then checks tenant quota, requester role, retired project ids, adoption audit (adopt mode) or billing (create mode), persists the environment, allocates one CIDR per region and drives provisioning through the control-plane port.
  3. Environment states: `REQUESTED`, `PENDING_APPROVAL`, `ADOPTING`, `ADOPTION_BLOCKED`, `PROVISIONING`, `READY`, `FAILED_NEEDS_HUMAN`, `TEARING_DOWN`, `RETIRING`, `RETIRED`, with edges enforced by `machines.TransitionEnvironmentState`.
  4. `PATCH /v1/environments/{env_uid}` requires `If-Match: "<version>"`; a missing header returns `428`, a stale one `412`.
- **Consequences:**
  - Provisioning runs inside the `POST` request. A control-plane failure moves the environment to `FAILED_NEEDS_HUMAN` and the call still returns `202` with that state (no error status).
  - With no control-plane adapter configured the environment stays `PROVISIONING` and is not advanced.
  - **Known gap:** the `If-Match` comparison is done in the handler after a read; the save is an upsert (`version = EXCLUDED.version`) without a `WHERE version = ?` check, so two concurrent `PATCH` calls with the same `If-Match` can both succeed.
  - **Known gap:** the settings `env_ready_static_seconds`, `env_ready_preview_seconds`, `adopt_sla_seconds` and `env_stuck_seconds` are loaded into configuration but no code reads them, so readiness and stuck-state SLAs are not enforced. No worker resumes an environment left in `PROVISIONING`.

---

## ADR-010: Preview TTL Clamp, Extension Limit, Reaper Loop, Edge-First Teardown

- **Status:** Accepted (`2026-12-09`)
- **Decision:**
  1. `CreatePreview` clamps the requested TTL to the class `ttl_max_seconds` (a value of zero or less is rejected) and creates a one-region environment through the normal create path, then stores a preview with `reap_at`, namespace `preview-<pr_ref>` and DNS record `<pr_ref>.<app_ref>.preview.internal`.
  2. `:extend` is allowed only while the new `reap_at` stays within `created_at + ttl_max`.
  3. A preview in `TEARING_DOWN` blocks re-creation for the same `(tenant, app, pr)` until it is `RETIRED` (`409`).
  4. `DeletePreview` (API or reaper) moves the preview to `TEARING_DOWN`, removes DNS/IAP edge resources first, then the Argo CD application and namespace workflow, then retires the environment with `retention_decision = ephemeral_destroy`. A failure aborts before the later steps unless the preview was already `FAILED_NEEDS_HUMAN`.
  5. `PreviewReaperLifecycle` ticks every `reaper_interval_seconds` and runs, in order: reap expired previews, reap orphan `managed-by=idp-preview` namespaces, warn on expiring flows, expire elapsed flows, promote soaked flows, scan drift when `drift_interval_seconds` has passed, relay the outbox (50 per tick). One failing step does not stop the others; the first error is returned for logging.
- **Consequences:** The reaper does not start (the lifecycle returns an error) when `drift_interval_seconds` is unset. Preview states reuse the environment state names; there is no separate preview state type.

---

## ADR-011: Promotions Are Digest-Only, Plan-Hash Dual Control, Gated

- **Status:** Accepted (`2026-12-09`); approver identity is a known gap.
- **Decision:**
  1. `ValidatePromotionCreation` requires source and target to share tenant and app, a digest starting with `sha256:` (immutable digest only, no tags), and the source environment type to be in the target type's `promotion_from`.
  2. Gates: an active freeze window (from the class `freeze_windows`) blocks unless `emergency` with an incident link and two distinct break-glass approvers; blocking vulnerabilities block non-emergency promotions; soak and attestation are checked against `promo_soak_seconds` (`ValidatePromotionSoakAndAttestation`), and `EnvImageSecurityBridge` verifies the digest for the target class unless emergency.
  3. `:approve` requires `approver != requester`, `plan_hash` equal to the promotion's plan hash, and (when roles are configured) an allowed approver role. Approval opens a Terraform PR through the control plane before the state becomes `APPROVED`.
  4. `:rollout` applies the saved plan through `ExecuteStepWithPlan` (hash-checked) or, on failure, an automated rollback step; the state ends `COMPLETED` (`HEALTHY`) or `REJECTED` (`ROLLED_BACK`).
  5. Promotion states: `PENDING_APPROVAL`, `APPROVED`, `ROLLING_OUT`, `COMPLETED`, `REJECTED`.
- **Consequences / Known gaps:**
  - `approver`, `approver_role` and `requester` are fields of the request body, not the authenticated principal, so "approver differs from requester" compares two claimed strings.
  - The rollout outcome (`failed`) is a boolean in the request body; the service does not observe Argo CD health itself. `ROLLING_OUT` is checked but never persisted (the state jumps to `COMPLETED` or `REJECTED` inside one call).
  - If persisting the promotion fails after the PR was opened, the PR is orphaned (no compensation).
  - `soak_seconds`, `attestation_valid` and `vuln_blocking_count` are caller-supplied unless the image-security bridge is wired; the bridge is wired in `src/main.go`.

---

## ADR-012: Tenant Isolation Model and Its Gaps

- **Status:** Model Accepted; fixes **Proposed**
- **Decision (in code):**
  1. Tenant-scoped repository calls (`ListEnvironments`, quota counts, preview-by-key, CIDR allocation, project onboarding) run in a transaction that executes `set_config('app.current_tenant', <tenant>, true)`. RLS is enabled and forced on the tenant tables.
  2. REST handlers that carry a tenant in the body or query (`environments` create, list, `plan`, `previews` create, `projects:initialize`) call `VerifyPrincipalMatch`, which rejects a body tenant different from the verified credential.
- **In-progress change observed while writing (uncommitted):** `PostgresRegistryAdapter.scoped` now requires a tenant or platform scope from the request context (`db.ScopeFromContext`), returns not found when a tenant-scoped caller names another tenant's entity, opens the transaction through `db.BeginFeatureTx` (which sets `app.current_tenant_id`, not `app.current_tenant`), and id lookups gain an `AND ($2 = '' OR tenant_ref = $2)` filter; the list query is split into a tenant query and a list-all query. At the time of the last check no non-test code called `db.WithTenantScope` or `db.WithPlatformScope`, no migration changed the live policies, and the live policies still read `app.current_tenant` and still carry the empty-string bypass. Treat the gaps below as open until the scope is wired in the request path and a migration aligns the policies; update this section when that lands.
- **Verified gaps (code and live database):**
  1. **Id-only handlers have no tenant check.** `GET/PATCH /v1/environments/{env_uid}`, `:retire`, `:re-audit`, `:terraform`, `:verify`, `:render-config`, `:drift`, `:plan-check`, `/audit`, `/promotions`, `/access-requests`, `/access`, `GET/DELETE /v1/previews/{id}`, `:extend`, `GET /v1/flows/{id}`, `:approve`, `:revoke`, `GET /v1/promotions/{id}`, `:approve`, `:rollout` look up by id with `p.db` directly (no tenant transaction) and never compare the record's tenant with the caller. Only `:download-config` checks the bundle's tenant. The `env_uid` is an opaque id, which limits guessing but is not an authorisation check.
  2. **Empty tenant lists everything.** `GET /v1/environments` passes `tenant` from the query string; `VerifyPrincipalMatch` accepts an empty value, and the SQL is `WHERE ($1 = '' OR tenant_ref = $1)`, so omitting `?tenant=` returns every tenant's environments. `GET /v1/flows?env=` has no tenant argument.
  3. **RLS empty-string bypass on five tables.** The live policies on `access_requests`, `cross_env_flows`, `operation_ledger`, `outbox` and `promotions` are `tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = ''`. An unset or empty GUC therefore matches every row. (`environments`, `ephemeral_previews`, `tenant_projects` and `project_onboarding_transitions` use strict equality.)
  4. **`cidr_allocations` GUC mismatch.** Its policy reads `app.current_tenant_id` while the repository sets `app.current_tenant`, so the policy never sees the tenant the code set; the table only works because the connection role bypasses RLS or because the GUC is unset (verify per environment).
  5. The development database role `postgres` is a superuser with `BYPASSRLS`, so RLS is not exercised in local runs; the service role used in production must not carry that attribute (not verified here).
- **Proposed fix:** make every id-only service method load the record, compare `tenant_ref` with the verified principal tenant and return not found on mismatch; reject an empty tenant on list; replace `OR ... = ''` with strict equality (platform scope via an explicit `app.statement_scope = 'platform'` as the rollback feature does); unify the GUC name to `app.current_tenant_id` or change the policy to `app.current_tenant`; run id lookups inside the tenant transaction.
- **Consequences:** Until fixed, a caller with `infrastructure` read or write permission and a valid `env_uid`, flow id, promotion id or preview id from another tenant can read or change it, subject only to RBAC.

---

## ADR-013: Transactional Outbox and Reaper-Driven Relay

- **Status:** Write side Accepted; relay **Known gap**
- **Decision:** Registry events (`environment.provisioned`, `environment.retired`, `flow.promoted`, `flow.revoked`, `flow.expired`, `flow.dry_run_violation_revoked`, `preview.reaped`, `promotion.approved`, `promotion.rollout`, `terraform.plan_blocked`, `terraform.drift_detected`, all prefixed `environment-management.` and suffixed `.v1`) are appended to `environment_management.outbox` with `tenant_ref`, aggregate type/id/version, schema version, headers and payload. `RelayOutboxEvents(limit 50)` runs on every reaper tick: for each pending row it calls `ControlPlanePort.PublishAlertEvent`, then `MarkOutboxPublished`.
- **Known gaps:**
  1. When no control-plane adapter is configured (`controlPlane == nil`) the relay skips the publisher and still marks the row `published_at`, so events are recorded as delivered without being sent.
  2. A publish error returns immediately; the failing row is retried first on the next tick and blocks every later row (head-of-line blocking). There is no attempt counter or dead-letter state.
  3. Flow events are written with an empty tenant (`emitTypedRegistryEvent(ctx, s, "", ...)`); the outbox RLS policy accepts an empty tenant, but tenant-based routing of those events is not possible.
  4. Of these event types `context.yml` declares only part (for example `drift.detected` is declared there but the code emits `terraform.drift_detected`); the AsyncAPI document and `problem-types.yaml` carry no `environment-management` entries.

---

## ADR-014: Centralised Configuration and Route Templates

- **Status:** Accepted (`2026-12-09`)
- **Decision:** All timings, base URLs, git provider choice and failure mode live under `environment_management:` (`config/default.yaml`, `EnvironmentManagementConfig`). The ConfigMap `internal-developer-platform-config` embeds a `default.yaml` with the same block and the `endpoints.external.environment_management` route templates (paths and suffixes such as `:retire`, `:re-audit`, `:download-config`) and `external.environment_management` GCP and Git path templates. `control_plane_fail_mode` is `fail_503` (adapters answer `503` when a base URL is unset) or `fail_boot` (module construction fails when required URLs are missing).
- **Consequences:**
  - **Known gap:** the ConfigMap block is a subset of `config/default.yaml` (no `env_ready_*`, `adopt_sla_seconds`, `env_stuck_seconds`, the per-API `*_base_url` keys) (about 40 keys, including the per-API `*_base_url` entries and `github_owner`, `github_repo`, `gitlab_project_id`, `wif_audience`); the values it does carry match the default file (an earlier `promo_soak_seconds: 0` was corrected to `300` while this ADR was written). A deployment using only the ConfigMap therefore has unset URLs where local tests have defaults.
  - Several routes are not in the OpenAPI document: `POST /v1/environments/bootstrap:gcp`, `POST /v1/environments/{env_uid}:re-audit`, `GET /v1/environments/{env_uid}:download-config`, `GET /v1/flows/{id}`.
