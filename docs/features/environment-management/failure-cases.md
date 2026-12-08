# Environment Management: Failure Modes, Edge Cases, & Recovery Catalog

> Comprehensive catalog of production failure points, fail-closed invariants, error codes, detection hooks, and operator recovery steps across Issues `#128`–`#145` (`2026-12-07`).

---

## 1. Failure Mode Matrix

| Code / ID | Failure Scenario | Detection Trigger | System Behavior & HTTP / Status Effect | Automated Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **P0 / BOOT-FAIL** | Missing PostgreSQL `*sql.DB` or missing GCP/Git/CloudBuild URLs under `control_plane_fail_mode: fail_boot` | `BuildModuleWithError` / `validateControlPlaneBootConfig` | Server startup aborted with internal error (never falls back to `NewMemory*`). | Configure `DATABASE_URL` + required base URLs (`config/default.yaml` / env vars) and restart process. | P0 |
| **I-15 / FAIL-503** | Downstream adapter base URL unset under `fail_503` or kill switch enabled (`SetDisabled(true)`) | `ControlPlaneHTTPAdapter` / `GCPHTTPProvisionerAdapter` / `GitHostAdapter` pre-flight | Fails closed with HTTP `503 Service Unavailable`; transitions provisioning env to `FAILED_NEEDS_HUMAN`. | Restore downstream endpoint or toggle kill switch off; retry provisioning/verify posture. | P1 |
| **I-146 / I-147** | Cross-host HTTP 3xx redirect or oversized downstream payload (`> 4 MiB`) | `resilience.NewHTTPClient` (`BlockRedirects: true`) / `io.LimitReader` | Transport immediately aborts response, preventing SSRF redirect leaks and OOM. | Audit upstream endpoint URL in `config/default.yaml` to ensure direct TLS API host. | P1 |
| **EM-06 / WIF-ERR** | Workload OIDC metadata unreachable, STS exchange rejected, or SA lacks `roles/iam.serviceAccountTokenCreator` | `TokenForSARole` / `ExchangeSTSToken` / `ImpersonateServiceAccount` | Downstream GCP API call fails closed (`503` / `403`); falls back to `BearerToken` only if `service_accounts[role]` is intentionally empty. | Run `idp install --bootstrap-gcp` or `POST /v1/environments/bootstrap:gcp` to bind `serviceAccountTokenCreator` and missing folder roles. | P1 |
| **GIT-APP-AUTH** | Headless GitHub App private PEM malformed, clock skew `> 60s`, or `/app/installations/{id}/access_tokens` returns 401/404 | `mintGitHubAppJWT` / `exchangeInstallationToken` | Fails PR creation (`FAILED_NEEDS_HUMAN`), never leaks GCP STS/Bearer tokens to GitHub/GitLab. | Verify App ID, Installation ID, PEM newline escaping (`\n`), repo permissions (`Contents: R/W`, `Pull requests: R/W`), or fail over to PAT / GitLab (`git_provider: gitlab`). | P1 |
| **EC-E12 / SOAK-VIOL** | VPC-SC dry-run flow logs show perimeter violation during soak window | `PreviewReaperLifecycle` → `PromoteSoakedFlows` → `CheckDryRunViolations` | Automatically revokes flow (`DRY_RUN_SOAK` → `REVOKED`), strips IAM/mesh controls, emits `flow.dry_run_violation_revoked.v1`. | Inspect violation logs (`resource.labels.perimeter_name`), narrow `services`/`methods`/`identities`, and submit a new flow request. | P1 |
| **EC-E09 / IPAM-EXHAUST** | Concurrent region provisioning collides or exhausts `/22` CIDR blocks in class/region | Postgres unique constraint `(env_class_id, region, cidr)` retry or exhaustion | Retries allocation atomically inside tenant RLS transaction; fails cleanly on conflict persistence. | Expand CIDR pool or add new `EnvironmentClass` region quota before retrying `UpdateEnvironment`. | P2 |
| **EM-23 / SOVEREIGN-DENY** | Restricted data classification (`eu-pii`, `gdpr`, `sovereign-eu`, `fedramp`, `itar`, `us-sovereign`) targets unapproved region | `ValidateDataClassesForRegions` on `PlanEnvironment` & `UpdateEnvironment` | Rejects request synchronously with **HTTP `422 RULE_VIOLATED`** (`ErrDataClassRegionDeny`). | Change `regions`/`add_regions` to matching `europe-*` or `us-*` sovereign locations. | P1 |
| **Q-16 / ADOPT-BLOCK** | Adopted project has direct `user:` bindings, owner/editor roles, user-managed SA keys, external IPs, billing mismatch (`EnvCostBridge`), or existing GCS `.tfstate` | `AuditProject` (`checkExistingGCSState`) + `EvaluateAdoptionAudit` | Environment quarantined in `ADOPTION_BLOCKED` with exact tagged findings (`terraform:existing_state_conflict`, etc.). | Remediate GCP IAM/state/billing issues, then invoke `POST /v1/environments/{env_uid}:re-audit` to resume provisioning. | P1 |
| **EM-20 / BUCKET-MISSING** | Both `EnvironmentClass.TFStateBucket` and `settings.TFStateBucket` are empty | `buildTerraformBlock` (`RenderTerraformConfigWithSettings`) | Fails closed with **HTTP `422 RULE_VIOLATED`** (`ErrTerraformStateBucketMissing`) — never invents synthetic bucket names. | Set `tf_state_bucket` on the `EnvironmentClass` or `environment_management.tf_state_bucket` in `config/default.yaml`. | P1 |
| **EM-18 / EC-E19** | Saved `tfplan.binary` missing during `terraform_apply` or Cloud Build `planHash` mismatches `OperationLedgerEntry.PlanHash` / `Promotion.PlanHash` | `executeProvisionStepsWithPlan` / `ExecuteStepWithPlan` | Aborts apply (`409 Conflict`), halts rollout/provisioning (`FAILED_NEEDS_HUMAN`) so drifted plan cannot execute. | Re-run Terraform plan generation (`terraform_plan`) to capture fresh `plan_hash` and re-approve promotion/plan. | P0 |
| **EC-E25 / ADOPT-DEL** | Adoption `terraform plan -json` output contains `"delete"` or `["delete","create"]` resource replacement | `ExecuteTerraformPlanStep` → `ValidateAdoptPlanJSON` | Immediately aborts adoption before apply with `409 Conflict` (`ErrTerraformDataDestroy`); marks `FAILED_NEEDS_HUMAN`. | Align imported `main.tf.json` attributes or import blocks to eliminate destructive diff, then re-run `:re-audit`. | P0 |
| **EM-19 / AUTH-IAM** | Terraform plan attempts authoritative `google_project_iam_policy` or `google_project_iam_binding` or primitive role `roles/owner`/`editor` | `ValidateTerraformPlanPolicy` (`POST :plan-check`) & additive resource generator | Rejects plan (`422 RULE_VIOLATED`, `ErrTerraformAuthoritative` / `ErrTerraformPrimitiveRole`), emits `terraform.plan_blocked.v1`. | Replace resource with additive `google_project_iam_member` using custom least-privilege role. | P1 |
| **EDGE-TEARDOWN-FAIL** | Cloud DNS RRSet deletion or IAP `setIamPolicy` fails during preview expiration or `DELETE /v1/previews/{id}` | `DeletePreview` / `PreviewReaperLifecycle` → `CleanupPreviewEdgeResources` | Aborts teardown *before* deleting ArgoCD app or K8s Namespace so routes cannot become orphaned/hijacked. | Fix `cloud_dns_project_id`/`cloud_dns_zone`/`iap_backend_service` or IAM permission and let reaper/API retry cleanup. | P1 |
| **DC-18 / FK-RESTRICT** | Parent environment or project deletion attempted while child `cidr_allocations` or `project_onboarding_transitions` exist | PostgreSQL `ON DELETE RESTRICT` constraint | Blocks silent cascade wipe with DB integrity error mapped to structured conflict error. | Execute ordered retirement (`POST :retire`) or explicit child archival rather than destructive row deletion. | P2 |
| **EC-E14 / RET-REQ** | Operator calls `POST /v1/environments/{env_uid}:retire` on static class without `retention_decision` | `ValidateRetireRequest` (`ErrRetentionRequired`) | Rejects retirement with **HTTP `422 RULE_VIOLATED`** before tearing down projects. | Supply `"retention_decision": "retain_30d" | "archive" | "destroy"` in `:retire` body. | P1 |
| **EC-E01 / CREATE-BILL** | `mode=create` environment provisioning lacks active tenant billing record in `cost_allocation.tenant_billing_accounts` | `applyCreateBillingAccount` → `EnvCostBridge` | Fails closed with **HTTP `422 RULE_VIOLATED`** (`ErrBillingAccountRequired`), preventing unbilled project creation. | Upsert `ACTIVE` row for `tenant_id` in `cost_allocation.tenant_billing_accounts` before retrying. | P1 |
| **EM-14 / PROMO-ATTEST** | Promotion digest fails `EnvImageSecurityBridge` verification or targets an active `FreezeWindow` | `evaluatePromotionAndSave` → `IsFreezeWindowActive` / `VerifyArtifactForPromotion` | Blocks promotion creation with `403` (freeze) or `422` (`ErrPromotionAttestFail`). | Ensure signed attestation / clean CVE scan in `image-security` or supply valid emergency break-glass link + 2 approvers. | P1 |
| **EM-05 / PAM-SELF** | Requester attempts self-approval on `POST /v1/environments/{env_uid}/access/{id}:approve` | `ApproveAccessRequest` (`ErrAccessSelfApproval`) | Rejects approval with **HTTP `422 RULE_VIOLATED`** prior to calling GCP PAM API. | Have a distinct authorized peer approve the access request. | P1 |

---

## 2. Step-by-Step Recovery Runbooks for Key Failures

### R-01: Quarantined Adopted Project (`ADOPTION_BLOCKED`)
1. Inspect `audit_findings` returned by `GET /v1/environments/{env_uid}`.
2. Resolve each finding in GCP:
   - `terraform:existing_state_conflict`: Export/migrate or remove stale `.tfstate` objects under `gs://<tf_state_bucket>/envs/<project_id>/`.
   - `billing:account_mismatch`: Update `cost_allocation.tenant_billing_accounts` or relink the project billing account.
   - `iam:*` / `resource:*`: Remove primitive roles (`roles/owner`, `roles/editor`), direct `user:` bindings, user-managed SA keys, and public external IPs.
3. Trigger resume without recreating the environment record:
   ```bash
   curl -X POST http://127.0.0.1:8080/v1/environments/<env_uid>:re-audit \
     -H "Authorization: Bearer <PLATFORM_ADMIN_JWT>" \
     -H "Idempotency-Key: reaudit-$(uuidgen)"
   ```

### R-02: Plan Hash Mismatch During Promotion (`EM-18` / `EC-E19`)
1. Confirm `operation_ledger.plan_hash` vs `promotions.plan_hash` (`GET /v1/promotions/{id}`).
2. Regenerate clean plan via Cloud Build (`terraform plan -out=tfplan.binary`), obtain updated SHA-256 `plan_hash`, and issue a fresh dual-control approval matching the new `plan_hash` (`Requester != Approver`).
