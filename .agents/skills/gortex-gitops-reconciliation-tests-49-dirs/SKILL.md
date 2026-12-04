---
name: gortex-gitops-reconciliation-tests-49-dirs
description: "Work in the gitops-reconciliation/tests +49 dirs area — 787 symbols across 75 files (62% cohesion)"
---

# gitops-reconciliation/tests +49 dirs

787 symbols | 75 files | 62% cohesion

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
- `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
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
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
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
| `` | New, sort, len, panic, Trim, ... |
| `external-call::dep:github.com/google/uuid` | github.com/google/uuid |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | seenInvariants, names, evaluation, violationCodes, violationCodes, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | CostCenter, ProjectOwner, ProjectID, TenantID |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | name, lines, line, index, shares, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.rules.go` | EvaluateExportGaps, gapDays |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | allocation, mapAllocationToSummary, violation, codes, codes |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | NewFakeOrchestratorAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | NewCloudProviderDRAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | NewMemoryDRStoreAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | NewPostgresDRRepositoryAdapter, db |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | NewMemoryProjectProvisionerAdapter, NewMemoryControlPlaneAdapter |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | ListOutbox, out, NewMemoryRegistryAdapter |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | Classification, ResourceName, IsRuntimeIgnored, DesiredValue, FieldPath, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | Resources, idx, currentBatch, batches, manifests, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | Passed, closure@48, closure@58, PlanWaveBatches, steps, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | GetDetailedDrift, ctx, RefreshAppsForRepo, ctx, appName, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | NewMemoryOutboxAdapter |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go` | relayed, outbox, relayedCount, closure@60, cmd, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | i, manifests, BenchmarkSortBySyncWave, b |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | t, TestSyncWaveGroupingRule, batches, manifests |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | t, manifests, sorted, TestSortBySyncWave |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | userGroups, ComputeDesiredRoles, g, groupSet, m, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | HTTPIdentityClientsAdapter, err, gitHostBaseURL, directoryBaseURL, k, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/identity-integration/internal/infrastructure/ports/identity-integration.ports.go` | DirectoryClientPort, JWKSClientPort, OIDCProviderPort, GCPWIFClientPort, GitHostResolverPort |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | wif, dir, cfg, repo, NewIdentityService, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | VulnerabilitySeverity |
| `src/features/image-security/internal/infrastructure/adapters/image-security.gcp.scanner.adapter.go` | digest, pkgName, pi, occ, vulns, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | NewMemoryRepositoryAdapter, NewMemoryImageScannerAdapter |
| `src/features/kubernetes-workload-provisioning/index.go` | RegimeViolation, TenantID, HasEncryptedSecrets, Namespace, Rule, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | id, parts, urlPath, extractWorkloadID, trimmed |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | migration, depAPI, resLower, res, violations, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | workloadID, i, matched, tenantID, end, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | err, correlationID, resolveCorrelationID |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | cmd, err, res, correlationID, err, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | req, res, ctx, err, mapped, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | violationsDep, validResources, violations, ok, okDep, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_workflow_test.go` | i, steps, t, err, expectedSteps, ... |
| `src/features/platform-regime/tests/platform_regime_test.go` | regime, ok, cmd, t, violations, ... |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.rest.handler.go` | trimmed, policyID, expectedSub, extractPolicyID, parts, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | ApproverID, UpdatedAt, DeletedAt, Status, WorkloadID, ... |
| `src/features/policy-as-code/internal/domain/workflows/audit-scan.workflow.go` | ExecuteAuditScan, PolicyID, DetectionPair, TotalPoliciesEvaluated, Policies, ... |
| `src/features/policy-as-code/internal/domain/workflows/policy-evaluation.workflow.go` | Policies, input, Allowed, AdmissionEvaluationInput, Enforcement, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | fsm, NewMemoryPolicyRepositoryAdapter |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | ReconcileExpiredExceptions, ExecuteAuditScan, namespace, closure@146, ctx, ... |
| `src/features/policy-as-code/tests/policy_service_workflow_test.go` | ctx, repo, pol, err, repo, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | extractGrantIDFromRequest, parts, trimmed, r, trimmed, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | UnusedPermissionFinding, HitCount, TotalRoles, LeastPrivilegeReport, Reason, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | root, findings, shouldPrune, kept, roleDefs, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | copied, ListEvents |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | NewMemoryRevocationAdapter |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | ctx, ctx, GetUserRoles, closure@289, tenantID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | client, timeout, NewRedisSentinelRevocationAdapter, client, sentinelAddrs, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | p, roles, r, sub, subjectToAuthzContext, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | perms, f, staleWindow, edges, merged, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | report, TestAnalyzeLeastPrivilegeAndPrune, pruned, usage, t, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go` | err, svc, activeAfterRevoke, err, req, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | ev, EnqueueAuditEvent, ctx |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | SweeperReport, DuplicateTargets, UntrackedIntents |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | closure@117, ctx, RunSweeper, NewMemoryProvisioningGovernanceAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | ctx, limit, closure@59, tenantID, ListIntents |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | expiresAt, record, NewMemoryProvisioningReservationAdapter, memoryReservationEntry |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | ctx, RunSweeper |
| `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go` | NewMemoryServiceCatalogAdapter |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | activeWorkloadIDs, suffix, stringsTrimSuffix, ReconcileLedger, id, ... |
| `src/infra/clients/cloudresource/types.go` | OrphanedResourceIDs, LedgerReconciliationReport, TotalManaged, OrphanedCount, ActiveCount |
| `src/infra/clients/gateway/route_generator.go` | r, ruleDTO, out, out, Matches, ... |
| `src/infra/clients/gateway/types.go` | HTTPRouteRule, BackendRefs, Matches |
| `src/infra/clients/gitops/gitops_test.go` | t, TestGitManifestCommitterSuccess, res, ctx, files, ... |
| `src/infra/clients/resilience/bulkhead.go` | InFlight |
| `src/infra/middleware/idempotency.middleware.go` | client, NewIdempotencyMiddlewareWithRedis |
| `src/infra/observability/instrument/instrument_test.go` | sr, err, t, sr, TestLaunch_CarriesContextAndRecoversPanic, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Action, Resource |

## Connected Communities

- **domain/rules +26 dirs** (46 cross-edges)
- **app/bridges +42 dirs** (24 cross-edges)
- **clients/certificates +40 dirs** (21 cross-edges)
- **infrastructure/adapters +16 dirs** (21 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (20 cross-edges)
- **clients/cloudresource +25 dirs** (14 cross-edges)
- **infrastructure/adapters +7 dirs · RunTraced** (11 cross-edges)
- **infrastructure/adapters +22 dirs** (11 cross-edges)
- **infrastructure/adapters +42 dirs** (10 cross-edges)
- **cmd/idp +6 dirs** (8 cross-edges)
- **. +12 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (6 cross-edges)
- **clients/gateway +13 dirs** (5 cross-edges)
- **app/bridges +29 dirs** (5 cross-edges)
- **internal/contracts +9 dirs** (4 cross-edges)
- **infrastructure/adapters +15 dirs** (4 cross-edges)
- **internal/service · ListActiveGrants** (3 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (3 cross-edges)
- **internal/infrastructure · withFeatureTx** (3 cross-edges)
- **infrastructure/adapters +23 dirs** (3 cross-edges)
- **clients/resilience +13 dirs** (2 cross-edges)
- **clients/argocd +1 dirs** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **features/role-based-access-control · TestRBACPermitCacheAndAuditOutb…** (2 cross-edges)
- **cost-allocation/internal · BillingLine** (2 cross-edges)
- **clients/rollouts +7 dirs** (1 cross-edges)
- **environment-management/tests +12 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **features/gitops-reconciliation · BuildModule** (1 cross-edges)
- **features/policy-as-code · TestPolicyRules_ValidateExcepti…** (1 cross-edges)
- **features · mapToViolation** (1 cross-edges)
- **features/policy-as-code · TestMemoryRepository_Violations…** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **features/policy-as-code · TestPolicyViolationPersistenceA…** (1 cross-edges)
- **rest/v1 +7 dirs** (1 cross-edges)
- **clients/gateway · HTTPRouteBackendRef** (1 cross-edges)
- **role-based-access-control/internal · AccessGrantRecord** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-389")
explore(operation:"context", task:"understand gitops-reconciliation/tests +49 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
