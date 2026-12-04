---
name: gortex-infrastructure-adapters-25-dirs
description: "Work in the infrastructure/adapters +25 dirs area — 602 symbols across 45 files (70% cohesion)"
---

# infrastructure/adapters +25 dirs

602 symbols | 45 files | 70% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/deployment__dr.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/app/bridges/workload__rbac.bridge.go`
- `src/features/cost-allocation/index.go`
- `src/features/cost-allocation/tests/cost-allocation_service_test.go`
- `src/features/deployment-strategies/index.go`
- `src/features/disaster-recovery/disaster-recovery.module.go`
- `src/features/disaster-recovery/index.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.approval.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/self-service-provisioning/self-service-provisioning.module.go`
- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go`
- `src/infra/clients/argocd/argocd_test.go`
- `src/infra/clients/argocd/client.go`
- `src/infra/clients/argocd/types.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/cloud_resource_test.go`
- `src/infra/clients/cluster/cluster_client.go`
- `src/infra/clients/cluster/cluster_test.go`
- `src/infra/clients/cluster/types.go`
- `src/infra/clients/resilience/types.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Background |
| `src/app/bridges/bridges_test.go` | err, label, fencedWorkloads, guard, TestCostCatalogBridge_AndHardenedBridgesFailClosed, ... |
| `src/app/bridges/cost__catalog.bridge.go` | disabled, NewCostCatalogBridge, catalog, catalog, hopTimeout, ... |
| `src/app/bridges/deployment__dr.bridge.go` | dr, disabled, NewDeploymentDRBridge, DeploymentDRBridge, hopTimeout, ... |
| `src/app/bridges/workload__policy.bridge.go` | policy, NewWorkloadPolicyBridge |
| `src/app/bridges/workload__rbac.bridge.go` | rbacProvider, NewWorkloadRBACBridge |
| `src/features/cost-allocation/index.go` | CatalogLabelBridge |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | err, svc, err, err, TestService_PublishOnlyReconciledAndThenTerminal, ... |
| `src/features/deployment-strategies/index.go` | DRGuardBridge |
| `src/features/disaster-recovery/disaster-recovery.module.go` | drBridgeProviderImpl, svc |
| `src/features/disaster-recovery/index.go` | DRBridgeProvider |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | VerifyExistingProject, projectID, err, serviceUsageBaseURL, permResp, ... |
| `src/features/environment-management/tests/environment_management_test.go` | TestEnvironmentManagementGCPHTTP_FailureInjectionAndKillSwitch, err, badAdapter, adapter, t, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go` | closure@127, Update, ctx, record |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | i, ctx, BenchmarkExecuteReconciliationPlan, b, manifests |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | err, err, stale, store, now, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | err, res, report, srv, err, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | NewSelfServiceProvisioningHandler, svc |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go` | NewSelfServiceProvisioningRouter, rbacMiddle, handler, SelfServiceProvisioningRouter, rbacM, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ErrorMessage, PinnedPlan, ExpiresAt, TemplateSHA, Sizing, ... |
| `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go` | from, ValidateTransition, to, ProvisioningState |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | hasRetentionDecision, ValidateDataSafeCompensation, isEphemeral, isDataBearing, syncStatus, ... |
| `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go` | BuildProvisioningSagaSteps |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | NewCloudResourceClientAdapter, client |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | client, NewGKEClusterClientAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.approval.adapter.go` | mu, maxPeriodBudget, VerifyAndConsumeApproval, MemoryProvisioningApprovalAdapter, closure@37, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | closure@88, ctx, AcquireSagaLock, serviceKey, tenantID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | intent, RecordOutcome, intentID, ctx, NewMemoryProvisioningLedgerAdapter, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | NewPostgresProvisioningApprovalAdapter, PostgresProvisioningApprovalAdapter, db, db |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | NewPostgresProvisioningGovernanceAdapter, db |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | db, NewPostgresProvisioningLedgerAdapter, PostgresProvisioningLedgerAdapter, db |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ProvisioningApprovalPort, ProvisioningLedgerPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | SetLedgerPort, port, SetApprovalPort, plan, SetGovernancePort, ... |
| `src/features/self-service-provisioning/self-service-provisioning.module.go` | cloudResourceClient, RedisAddr, cloudResourceAdapter, svc, lcs, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | bodyB, ok, t, clAdapter, recB, ... |
| `src/infra/clients/argocd/argocd_test.go` | err, TestArgoCDClientTriggerSyncSuccess, closure@70, resCfg, server, ... |
| `src/infra/clients/argocd/client.go` | timeout, NewArgoCDClient, resConfig, config, timeout, ... |
| `src/infra/clients/argocd/types.go` | Timeout, AuthToken, ConnectTimeout, ArgoCDClientConfig, InsecureSkipVerify, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | resConfig, NewCloudResourceClient |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | spec, spec, TestWorkloadIdentityOverbroadRoleRejection, err, err, ... |
| `src/infra/clients/cluster/cluster_client.go` | NewGKEClusterClient, resConfig |
| `src/infra/clients/cluster/cluster_test.go` | t, client, report, ctx, id, ... |
| `src/infra/clients/cluster/types.go` | SecureBoot, MasterIPv4CIDRBlock, IntegrityMonitoring, ShieldedNodesConfig, BinaryAuthorizationConfig, ... |
| `src/infra/clients/resilience/types.go` | DefaultResilienceConfig |
| `src/shared/errors/application.error.go` | appErr, IsConflictError, err |

## Connected Communities

- **app/bridges +42 dirs** (30 cross-edges)
- **app/bridges +30 dirs** (23 cross-edges)
- **role-based-access-control/tests +48 dirs** (22 cross-edges)
- **infrastructure/adapters +16 dirs** (16 cross-edges)
- **clients/gateway +13 dirs** (10 cross-edges)
- **clients/kms +16 dirs** (9 cross-edges)
- **rest/v1 +18 dirs** (7 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (6 cross-edges)
- **clients/certificates +40 dirs** (6 cross-edges)
- **. +2 dirs · TestPrometheusAdapter_FailureIn…** (6 cross-edges)
- **clients/cloudresource +24 dirs** (4 cross-edges)
- **features/cost-allocation · compliantInput** (4 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (4 cross-edges)
- **app/bridges +18 dirs** (3 cross-edges)
- **infrastructure/adapters +15 dirs** (3 cross-edges)
- **infrastructure/adapters +41 dirs** (3 cross-edges)
- **cost-allocation/internal · Allocation** (3 cross-edges)
- **clients/resilience +2 dirs** (3 cross-edges)
- **infrastructure/adapters +7 dirs** (2 cross-edges)
- **app/bridges +15 dirs · BuildModule** (2 cross-edges)
- **infrastructure/adapters +24 dirs** (2 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **internal/service · EvaluateWithSidecarPDP** (1 cross-edges)
- **environment-management/tests +10 dirs** (1 cross-edges)
- **. +2 dirs · WithAsyncJobAuthContext** (1 cross-edges)
- **app/bridges · TestWorkloadRegimeBridge_Evalua…** (1 cross-edges)
- **infrastructure/lifecycle · SelfServiceSweeperLifecycle** (1 cross-edges)
- **internal/contracts +9 dirs** (1 cross-edges)
- **role-based-access-control/internal · SidecarPDPConfig** (1 cross-edges)
- **. +2 dirs · EvaluateSidecar** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-492")
explore(operation:"context", task:"understand infrastructure/adapters +25 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
