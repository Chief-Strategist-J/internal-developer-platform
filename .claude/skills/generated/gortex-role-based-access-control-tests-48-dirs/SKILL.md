---
name: gortex-role-based-access-control-tests-48-dirs
description: "Work in the role-based-access-control/tests +48 dirs area — 933 symbols across 79 files (64% cohesion)"
---

# role-based-access-control/tests +48 dirs

933 symbols | 79 files | 64% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/google/uuid`
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/index.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go`
- `src/features/platform-regime/tests/platform_regime_test.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go`
- `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/policy-as-code/tests/policy_service_workflow_test.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/types.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/gitops_test.go`
- `src/infra/clients/resilience/bulkhead.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | SliceStable, sort, panic, len, New, ... |
| `external-call::dep:github.com/google/uuid` | github.com/google/uuid |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | violationCodes, evaluation, seenInvariants, names, names, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | CostCenter, ProjectID, ProjectOwner, TenantID |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | mapInputToContext, index, net, project, shares, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | gapDays, EvaluateExportGaps |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | allocation, violation, codes, codes, mapAllocationToSummary |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | NewFakeOrchestratorAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | NewCloudProviderDRAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | NewMemoryDRStoreAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | db, NewPostgresDRRepositoryAdapter |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | NewMemoryControlPlaneAdapter, NewMemoryProjectProvisionerAdapter |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | out, ListOutbox, NewMemoryRegistryAdapter |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | ClassifiedDriftItem, Namespace, Classification, FieldPath, IsRuntimeIgnored, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | currentBatch, batches, Name, Resources, Annotations, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | Name, steps, Error, span, closure@48, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | ctx, RefreshAppsForRepo, repoURL, closure@151, GetDetailedDrift, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | NewMemoryOutboxAdapter |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go` | err, svc, outbox, remaining, res, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | manifests, BenchmarkSortBySyncWave, b, i |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | batches, t, TestSyncWaveGroupingRule, manifests |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | manifests, t, sorted, TestSortBySyncWave |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | out, userGroups, out, r, g, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | Keys, ctx, set, jwksURL, jwkSet, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/image-security/internal/contracts/image-security.types.go` | VulnerabilitySeverity |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | list, pkgName, digest, pi, fixedVer, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | NewMemoryRepositoryAdapter, NewMemoryImageScannerAdapter |
| `src/features/kubernetes-workload-provisioning/index.go` | Rule, Message, Namespace, HasEncryptedSecrets, RegimeViolation, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | urlPath, id, parts, extractWorkloadID, trimmed |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | deprecatedAPIs, violations, ValidateKubernetesAPIVersions, res, migration, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | end, end, i, limit, ListTimelineEvents, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | correlationID, err, resolveCorrelationID |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | validatePlatformRegime, err, res, deriveCorrelationID, cmd, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | mapped, res, err, req, v, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | secProjectKey, TestValidateKMSKeyCustody, ok, t, violations, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | expected, t, expectedSteps, steps, TestExecuteDecommissionDAG_ExecutesAllSteps, ... |
| `src/features/platform-regime/tests/platform_regime_test.go` | violations, t, cmd, TestValidateWorkloadAgainstRegime, ok, ... |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | parts, urlPath, extractPolicySubID, policyID, urlPath, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | PolicyLifecycleState |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | Enforcement, PolicyID, policy, DetectionPair, Exceptions, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | verdict, Timestamp, activeExceptions, EvaluatedRuleCount, Enforcement, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | fsm, NewMemoryPolicyRepositoryAdapter |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | ctx, ReconcileExpiredExceptions, CreatePolicy, p, exc, ... |
| `src/features/policy-as-code/tests/policy_service_workflow_test.go` | evalInput, t, err, verdictAfterException, err, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | subjectID, r, r, parts, trimmed, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go` | RoleName, UserBindingRecord, TenantID, SubjectID, CreatedAt |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | UnusedPermissionFinding, HitCount, TotalRoles, Permission, Resource, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | seeds, perms, set, queue, flattened, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | events, mu, MemoryRBACAuditOutboxAdapter, ListEvents, copied, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` | issuer, NewJWTTokenVerifierAdapter, secretKey, issuer, issuer, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | mu, closure@150, BindUserRole, NewMemoryUserBindingAdapter, NewMemoryAccessGrantAdapter, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | subjectID, GetUserRoles, ctx, LoadRolePermissions, closure@289, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | client, masterName, sentinelAddrs, client, timeout, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | RBACAuditOutboxPort, TokenVerifierPort |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | roles, sub, r, subjectToAuthzContext, roles, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | err, subjectID, roleDefs, closure@719, merged, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | pruned, roles, t, report, now, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | err, subject, cleanup, expectedTraceID, traceparent, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go` | svc, grantRepo, err, err, err, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go` | BenchmarkRBAC_AuthenticateAndAuthorize, err, req, svc, svc, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | svc, ctx, verifier, t, err, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go` | auditOutbox, err, err, err, roles, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | TenantID, SweeperReport, State, UntrackedIntents, DuplicateTargets, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | closure@117, ctx, NewMemoryProvisioningGovernanceAdapter, RunSweeper |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | tenantID, limit, ctx, ListIntents, closure@59 |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | expiresAt, record, NewMemoryProvisioningReservationAdapter, memoryReservationEntry |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | ctx, RunSweeper |
| `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go` | NewMemoryServiceCatalogAdapter |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | activeMap, stringsTrimSuffix, activeWorkloadIDs, ctx, report, ... |
| `src/infra/clients/cloudresource/types.go` | ActiveCount, OrphanedCount, LedgerReconciliationReport, TotalManaged, OrphanedResourceIDs |
| `src/infra/clients/gateway/route_generator.go` | BackendRefs, rules, ruleDTO, r, rule, ... |
| `src/infra/clients/gateway/types.go` | HTTPRouteRule, BackendRefs, Matches |
| `src/infra/clients/gitops/gitops_test.go` | TestGitManifestCommitterSuccess, ctx, committer, err, t, ... |
| `src/infra/clients/resilience/bulkhead.go` | InFlight |
| `src/infra/middleware/idempotency.middleware.go` | client, NewIdempotencyMiddlewareWithRedis |
| `src/infra/observability/instrument/instrument_test.go` | hasStack, TestNewErrorAndFromExternal_RecordsStackAtOrigin, spans, wg, closure@58, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Action, Resource |

## Connected Communities

- **domain/rules +26 dirs** (49 cross-edges)
- **app/bridges +42 dirs** (31 cross-edges)
- **infrastructure/adapters +16 dirs** (26 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (24 cross-edges)
- **clients/certificates +40 dirs** (23 cross-edges)
- **infrastructure/adapters +41 dirs** (21 cross-edges)
- **infrastructure/adapters +25 dirs** (19 cross-edges)
- **infrastructure/adapters +9 dirs** (15 cross-edges)
- **clients/cloudresource +24 dirs** (14 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (9 cross-edges)
- **cmd/idp +6 dirs** (8 cross-edges)
- **app/bridges +30 dirs** (7 cross-edges)
- **. +12 dirs** (6 cross-edges)
- **internal/contracts +9 dirs** (6 cross-edges)
- **clients/gateway +13 dirs** (5 cross-edges)
- **infrastructure/adapters +15 dirs** (4 cross-edges)
- **infrastructure/adapters +24 dirs** (4 cross-edges)
- **internal/infrastructure · withFeatureTx** (3 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (3 cross-edges)
- **role-based-access-control/internal · AccessGrantRecord** (3 cross-edges)
- **clients/argocd +1 dirs** (2 cross-edges)
- **app/bridges +15 dirs · BuildModule** (2 cross-edges)
- **clients/resilience +12 dirs** (2 cross-edges)
- **cost-allocation/internal · BillingLine** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **rest/v1 +7 dirs** (1 cross-edges)
- **. +2 dirs · set** (1 cross-edges)
- **clients/gateway · HTTPRouteBackendRef** (1 cross-edges)
- **clients/rollouts +7 dirs** (1 cross-edges)
- **features/policy-as-code · TestMemoryRepository_Violations…** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **features/gitops-reconciliation · BuildModule** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_ValidateExcepti…** (1 cross-edges)
- **features/policy-as-code · TestPolicyViolationPersistenceA…** (1 cross-edges)
- **environment-management/tests +10 dirs** (1 cross-edges)
- **features · mapToViolation** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-395")
explore(operation:"context", task:"understand role-based-access-control/tests +48 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
