---
name: gortex-infrastructure-adapters-42-dirs
description: "Work in the infrastructure/adapters +42 dirs area — 949 symbols across 63 files (50% cohesion)"
---

# infrastructure/adapters +42 dirs

949 symbols | 63 files | 50% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/cmd/idp/main.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/deployment-strategies/deployment-strategies.module.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/disaster-recovery.module.go`
- `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/ports/image-security.repository.port.go`
- `src/features/kubernetes-workload-provisioning/index.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/index.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/policy-as-code/policy-as-code.module.go`
- `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/service-catalog/index.go`
- `src/features/service-catalog/internal/service/service-catalog.service.go`
- `src/features/service-catalog/service-catalog.module.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/observability/logger.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | string, Sum256, sha256 |
| `src/app/bridges/bridges_test.go` | namespace, subjectID, workloadName, reason, tenantID, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | tenantID, CheckImageAdmission, namespace, ctx, repo, ... |
| `src/cmd/idp/main.go` | parsed, token, closure@550, err, TTLSeconds, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | line, values, containsValue, mapToLineKey, value, ... |
| `src/features/deployment-strategies/deployment-strategies.module.go` | ctx, CheckRolloutPlanExists, tenantID, err, plan, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | vals, copied, ctx, ok, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | IsWorkloadFenced, key, workloadID, ctx, err, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | workloadID, key, key, mu, stableImages, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | err, ctx, CheckMeshHealth |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | planID, GetPlan, ctx, tenantID |
| `src/features/disaster-recovery/disaster-recovery.module.go` | epoch, err, tenantID, workloadID, GetFencingEpoch, ... |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | tenantID, token, NewDisasterRecoveryCLIHandlerWithConfig, NewDisasterRecoveryCLIHandler, baseURL |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | GetReplicationLag, ctx, ctx, ctx, clusterID, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | ctx, ctx, ctx, drRegion, source, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | plan, ctx, SavePlan, err |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | val, lit, matchesProtectedLiteral, literals, allowed |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | projectID, LinkBillingAccount, ctx, billingAccountID, body |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | branchName, ExchangeSTSToken, LinkedBilling, AuditOverride, billingAccountID, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | SaveEnvironment, closure@142, ctx, env |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | generatePublicID, prefix, upsertProjectAndTransition, fromStatus, rec, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | AppName, DetailedDriftReport, HasDrift, HealthStatus, Items, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | ShouldRetryFailedSHA, lastFailedSHA, currentSHA |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go` | tenantID, key, serviceID, GetLatestSyncedRecord, id, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go` | ArgoCDClientPort |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go` | t, TestShouldRetryFailedSHA |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | branch, ctx, appName, RefreshAppsForRepo, failRevision, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | revision, repoURL, ctx, prune, MockFullArgoClient, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | method, IsPhishingResistantMFA, sum, m, ComputePKCES256Challenge, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | ctx, clientID, ExchangeCode, code, err, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | copyT, out, ok, ok, out, ... |
| `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go` | IdentityRepositoryPort |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | userID, ctx, isActiveDelegatingSubject, tenantID, claims, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | SecretType, RuleID, Description, EmbeddedSecretFinding, FilePath |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | ctx, GetActiveWaiver, reason, SetImageCVEs, digest, ... |
| `src/features/image-security/internal/infrastructure/ports/image-security.repository.port.go` | DigestQuarantineRepositoryPort, DigestVEXRepositoryPort, RuntimeInventoryRepositoryPort, SecurityWaiverRepositoryPort, ImageScanRepositoryPort |
| `src/features/kubernetes-workload-provisioning/index.go` | ActivePolicyException, PublicID, ApproverID |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | revision, GenerateArgoCDApplicationYAML, subjectID, fallback, reason, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | quota, SetNamespaceQuota, namespace |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go` | err, EncryptSecret, plaintext, additionalData, keyURI, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | resolveRecordFields, source, resolvePublicID, resolveExternalID, record, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | namespace, GetActiveExceptionForWorkload, tenantID, exc, err, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | name, ctx, ctx, GetActiveExceptionForWorkload, tenantID, ... |
| `src/features/policy-as-code/index.go` | PublicID, ApproverID, ActiveWorkloadException |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | err, span, ctx, err, SavePolicy, ... |
| `src/features/policy-as-code/policy-as-code.module.go` | exc, ctx, namespace, tenantID, workloadName, ... |
| `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go` | event, GrantTransitionEvent, TransitionGrantStatus, current |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | ctx, HTTPOIDCIntrospectorAdapter, pdEndpoint, NewHTTPBreakGlassTicketAdapter, pdToken, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | GetGrant, closure@90, tenantID, tenantID, closure@103, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | UnbindUserRole, ClaimExclusiveRoleBinding, closure@317, role, ctx, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | OIDCIntrospectorPort, AccessGrantRepositoryPort |
| `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go` | ttl, BuildExistsCommand, key, key, BuildSetexCommand, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | VerifyDelegationScope, tokenTenantID, isTenantDelegation, targetTenantID, ctx |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | EvaluateAsyncJobDriftWithOIDC, targetTenant, UnbindUserRole, jti, grantID, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | reason, tenantID, subjectID, sessionID, ForceRevokeIdentitySession, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | z, requestID, owner, ValidateTraceabilityLabels, SelectAlternateZoneOrFamily, ... |
| `src/features/service-catalog/index.go` | Status, ID, CatalogServiceSummary, Name, Owner |
| `src/features/service-catalog/internal/service/service-catalog.service.go` | id, tenantID, GetService, ctx, closure@60 |
| `src/features/service-catalog/service-catalog.module.go` | serviceID, ctx, desc, tenantID, err, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | s, res, i, old, res, ... |
| `src/infra/middleware/idempotency.middleware.go` | r, buildIdempotencyKey, key, principal, tenant |
| `src/infra/observability/logger.go` | key, val, Any |
| `src/shared/errors/application.error.go` | NewDeadlineExceededError, message |

## Connected Communities

- **app/bridges +42 dirs** (35 cross-edges)
- **clients/certificates +40 dirs** (24 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (21 cross-edges)
- **clients/cloudresource +25 dirs** (17 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (14 cross-edges)
- **domain/rules +26 dirs** (14 cross-edges)
- **internal/contracts +9 dirs** (12 cross-edges)
- **infrastructure/adapters +15 dirs** (10 cross-edges)
- **clients/kms +16 dirs** (8 cross-edges)
- **. +12 dirs** (7 cross-edges)
- **infrastructure/adapters +7 dirs · RunTraced** (7 cross-edges)
- **app/bridges +29 dirs** (5 cross-edges)
- **infrastructure/adapters · withTenantTx** (4 cross-edges)
- **. +5 dirs · Read** (4 cross-edges)
- **clients/gateway +13 dirs** (4 cross-edges)
- **infrastructure/adapters +7 dirs · NewNotFoundError** (4 cross-edges)
- **internal/infrastructure · withFeatureTx** (3 cross-edges)
- **cmd/idp +6 dirs** (3 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **app/bridges +24 dirs** (2 cross-edges)
- **identity-integration/internal · IdentityService** (2 cross-edges)
- **infrastructure/adapters +16 dirs** (2 cross-edges)
- **features/gitops-reconciliation · DiffManifests** (2 cross-edges)
- **. +4 dirs** (2 cross-edges)
- **features/deployment-strategies +26 dirs** (1 cross-edges)
- **features/role-based-access-control · TestRBACPermitCacheAndAuditOutb…** (1 cross-edges)
- **identity-integration/internal · CompleteOIDCCallbackWithToken** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **clients/argocd +1 dirs** (1 cross-edges)
- **rest/v1 +4 dirs · HandleLiveness** (1 cross-edges)
- **. +5 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)
- **internal/service · ListActiveGrants** (1 cross-edges)
- **infrastructure/adapters +22 dirs** (1 cross-edges)
- **infrastructure/adapters +23 dirs** (1 cross-edges)
- **infra/db** (1 cross-edges)
- **. +2 dirs · set** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-311")
explore(operation:"context", task:"understand infrastructure/adapters +42 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
