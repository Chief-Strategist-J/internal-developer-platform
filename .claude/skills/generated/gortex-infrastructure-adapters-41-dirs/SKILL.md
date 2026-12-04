---
name: gortex-infrastructure-adapters-41-dirs
description: "Work in the infrastructure/adapters +41 dirs area — 943 symbols across 63 files (50% cohesion)"
---

# infrastructure/adapters +41 dirs

943 symbols | 63 files | 50% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/workload__imagesecurity.bridge.go`
- `src/cmd/idp/main.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/disaster-recovery.module.go`
- `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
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
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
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
| `` | Sum256, sha256, string |
| `src/app/bridges/bridges_test.go` | tenantID, tenantID, subjectID, workloadName, namespace, ... |
| `src/app/bridges/workload__imagesecurity.bridge.go` | err, digest, tenantID, ctx, namespace, ... |
| `src/cmd/idp/main.go` | token, TTLSeconds, err, tenantID, SubjectID, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | value, mapToLineKey, line, wanted, containsValue, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | QueryMetricSamples, metricQuery, ok, tenantID, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | tenantID, ctx, err, IsWorkloadFenced, key, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | mu, rep, GetCanaryHealth, ctx, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | CheckMeshHealth, ctx, err |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | planID, ctx, tenantID, GetPlan |
| `src/features/disaster-recovery/disaster-recovery.module.go` | tenantID, ctx, err, datasetID, GetFencingEpoch, ... |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | NewDisasterRecoveryCLIHandlerWithConfig, tenantID, NewDisasterRecoveryCLIHandler, token, baseURL |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | storeType, FailbackTrafficToPrimary, drRegion, ctx, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | ctx, topology, LockRoutingPolicy, SyncSecretsToDR, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | tenantID, GetPlanByIdempotencyKey, p, ctx, key, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | err, plan, ctx, SavePlan |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | lit, allowed, literals, matchesProtectedLiteral, val |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | billingAccountID, ctx, projectID, LinkBillingAccount, body |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | subjectToken, expectedBilling, ok, Disabled, AuditOverride, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | closure@142, SaveEnvironment, ctx, env |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.repository.adapter.go` | SaveProject, rec, reason, tx, upsertProjectAndTransition, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | DetailedDriftReport, SyncPhase, TotalDriftCount, TargetRevision, HasDrift, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | currentSHA, ShouldRetryFailedSHA, lastFailedSHA |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go` | filter, closure@88, key, tenantID, db, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/ports/gitops-reconciliation.repository.port.go` | ArgoCDClientPort |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_policy_test.go` | TestShouldRetryFailedSHA, t |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | RefreshAppsForRepo, repoURL, MockFlakyArgoClient, branch, TriggerSync, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_webhook_drift_test.go` | GetDetailedDrift, MockFullArgoClient, appName, ctx, prune, ... |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | verifier, sum, amr, m, method, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | ctx, clientID, code, pkceVerifier, issuerURL, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | mp, ok, GetGroupMapping, s, tenantID, ... |
| `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go` | IdentityRepositoryPort |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | CompleteOIDCCallback, ctx, issuerURL, GetUserByID, now, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | UpsertRuntimeInventory, out, tenantID, FindWorkloadsByDigest, GetLatestScanByDigest, ... |
| `src/features/image-security/internal/infrastructure/ports/image-security.repository.port.go` | DigestQuarantineRepositoryPort, DigestVEXRepositoryPort, ImageScanRepositoryPort, RuntimeInventoryRepositoryPort, SecurityWaiverRepositoryPort |
| `src/features/kubernetes-workload-provisioning/index.go` | ApproverID, PublicID, ActivePolicyException |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | namespace, subjectName, GenerateJITRoleBindingYAML, fallback, appConfig, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | SetNamespaceQuota, namespace, quota |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go` | keyURI, ctx, plaintext, additionalData, err, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | source, resolvePublicID, publicID, strategy, resolveImagePullPolicy, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | err, GetActiveExceptionForWorkload, namespace, ctx, exc, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | desired, tenantID, ObserveWorkloadReadiness, ctx, name, ... |
| `src/features/policy-as-code/index.go` | ApproverID, ActiveWorkloadException, PublicID |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | ctx, policy, span, err, ctx, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | exceptions, err, namespace, workloadName, ctx, ... |
| `src/features/policy-as-code/policy-as-code.module.go` | ctx, workloadName, GetActiveExceptionForWorkload, tenantID, err, ... |
| `src/features/role-based-access-control/internal/domain/machines/role-based-access-control.machine.go` | TransitionGrantStatus, GrantTransitionEvent, current, event |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | ctx, endpoint, clientSecret, HTTPOIDCIntrospectorAdapter, NewHTTPOIDCIntrospectorAdapter, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | id, MemoryAccessGrantAdapter, RevokeGrant, ListActiveGrants, subjectID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | role, tenantID, subjectID, ctx, tenantID, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | OIDCIntrospectorPort, AccessGrantRepositoryPort |
| `src/features/role-based-access-control/internal/infrastructure/queries/role-based-access-control.queries.go` | key, BuildExistsCommand, key, ttl, BuildSetexCommand, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | targetTenantID, tokenTenantID, isTenantDelegation, VerifyDelegationScope, ctx |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | decision, introspectFn, BindUserRole, subjectID, closure@418, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | reason, subjectID, ctx, ForceRevokeIdentitySession, tenantID, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | requestID, costCenter, owner, allowedZones, userID, ... |
| `src/features/service-catalog/index.go` | Name, Owner, Status, ID, CatalogServiceSummary |
| `src/features/service-catalog/internal/service/service-catalog.service.go` | id, tenantID, ctx, closure@60, GetService |
| `src/features/service-catalog/service-catalog.module.go` | tenantID, GetServiceOwner, serviceID, ctx, err, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | s, replacement, res, stringsReplaceAll, i, ... |
| `src/infra/middleware/idempotency.middleware.go` | buildIdempotencyKey, principal, r, tenant, key |
| `src/infra/observability/logger.go` | key, val, Any |
| `src/shared/errors/application.error.go` | message, NewDeadlineExceededError |

## Connected Communities

- **app/bridges +42 dirs** (37 cross-edges)
- **clients/certificates +40 dirs** (25 cross-edges)
- **role-based-access-control/tests +48 dirs** (24 cross-edges)
- **clients/cloudresource +24 dirs** (17 cross-edges)
- **domain/rules +26 dirs** (14 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (13 cross-edges)
- **internal/contracts +9 dirs** (13 cross-edges)
- **infrastructure/adapters +15 dirs** (10 cross-edges)
- **clients/kms +16 dirs** (8 cross-edges)
- **. +12 dirs** (7 cross-edges)
- **infrastructure/adapters +9 dirs** (7 cross-edges)
- **app/bridges +30 dirs** (5 cross-edges)
- **infrastructure/adapters +7 dirs** (5 cross-edges)
- **. +5 dirs · Read** (4 cross-edges)
- **clients/gateway +13 dirs** (4 cross-edges)
- **infrastructure/adapters · withTenantTx** (4 cross-edges)
- **internal/infrastructure · withFeatureTx** (3 cross-edges)
- **cmd/idp +6 dirs** (3 cross-edges)
- **. +4 dirs** (2 cross-edges)
- **identity-integration/internal · IdentityService** (2 cross-edges)
- **features/gitops-reconciliation · DiffManifests** (2 cross-edges)
- **infrastructure/adapters +16 dirs** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (2 cross-edges)
- **. +2 dirs · set** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **infrastructure/adapters +24 dirs** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)
- **rest/v1 +4 dirs · HandleLiveness** (1 cross-edges)
- **clients/argocd +1 dirs** (1 cross-edges)
- **identity-integration/internal · CompleteOIDCCallbackWithToken** (1 cross-edges)
- **infra/db** (1 cross-edges)
- **features/deployment-strategies +17 dirs** (1 cross-edges)
- **. +5 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **infrastructure/adapters +25 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-316")
explore(operation:"context", task:"understand infrastructure/adapters +41 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
