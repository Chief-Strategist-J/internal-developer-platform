---
name: gortex-infrastructure-adapters-22-dirs
description: "Work in the infrastructure/adapters +22 dirs area — 551 symbols across 41 files (70% cohesion)"
---

# infrastructure/adapters +22 dirs

551 symbols | 41 files | 70% cohesion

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
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.approval.adapter.go`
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
| `src/app/bridges/bridges_test.go` | notFenced, fenced, grNil, nilBridge, errBridge, ... |
| `src/app/bridges/cost__catalog.bridge.go` | catalog, catalog, CostCatalogBridge, NewCostCatalogBridge, hopTimeout, ... |
| `src/app/bridges/deployment__dr.bridge.go` | NewDeploymentDRBridgeWithTimeout, disabled, NewDeploymentDRBridge, SetDisabled, hopTimeout, ... |
| `src/app/bridges/workload__policy.bridge.go` | NewWorkloadPolicyBridge, policy |
| `src/app/bridges/workload__rbac.bridge.go` | NewWorkloadRBACBridge, rbacProvider |
| `src/features/cost-allocation/index.go` | CatalogLabelBridge |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | t, TestService_PublishOnlyReconciledAndThenTerminal, err, err, published, ... |
| `src/features/deployment-strategies/index.go` | DRGuardBridge |
| `src/features/disaster-recovery/disaster-recovery.module.go` | drBridgeProviderImpl, svc |
| `src/features/disaster-recovery/index.go` | DRBridgeProvider |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | permReq, GCPHTTPProvisionerAdapter, serviceUsageBaseURL, err, err, ... |
| `src/features/environment-management/tests/environment_management_test.go` | err, err, badAdapter, TestEnvironmentManagementGCPHTTP_FailureInjectionAndKillSwitch, err, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go` | closure@127, Update, record, ctx |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | ctx, b, manifests, i, BenchmarkExecuteReconciliationPlan |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | err, err, err, rec, t, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | t, srv, err, report, err, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | svc, NewSelfServiceProvisioningHandler |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go` | handler, rbacMiddle, SelfServiceProvisioningRouter, NewSelfServiceProvisioningRouter, handler, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ProvisioningIntent, ErrorMessage, RequesterID, Sizing, PolicySHA, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | client, NewCloudResourceClientAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | client, NewGKEClusterClientAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.approval.adapter.go` | approvals, VerifyAndConsumeApproval, MemoryProvisioningApprovalAdapter, ctx, approval, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | mu, ctx, RecordIntent, errMsg, intent, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | PostgresProvisioningApprovalAdapter, db, NewPostgresProvisioningApprovalAdapter, db |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | db, NewPostgresProvisioningGovernanceAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | PostgresProvisioningLedgerAdapter, NewPostgresProvisioningLedgerAdapter, db, db |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ProvisioningLedgerPort, ProvisioningApprovalPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | NewSelfServiceProvisioningService, clusterPort, plan, SetLedgerPort, WithApprovalPin, ... |
| `src/features/self-service-provisioning/self-service-provisioning.module.go` | BuildModule, lcs, ModuleDeps, handler, cloudResourceClient, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | svc, exporter, name, resCfg, postureReq, ... |
| `src/infra/clients/argocd/argocd_test.go` | client, closure@14, err, cfg, resp, ... |
| `src/infra/clients/argocd/client.go` | timeout, NewArgoCDClient, timeout, resConfig, config, ... |
| `src/infra/clients/argocd/types.go` | InsecureSkipVerify, ArgoCDClientConfig, ConnectTimeout, BaseURL, Timeout, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | NewCloudResourceClient, resConfig |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | spec2, TestTeardownDeletionProtection, client, spec1, result, ... |
| `src/infra/clients/cluster/cluster_client.go` | NewGKEClusterClient, resConfig |
| `src/infra/clients/cluster/cluster_test.go` | ctx, client, TestHardenedClusterProvisionSuccess, client, t, ... |
| `src/infra/clients/cluster/types.go` | Enabled, MasterIPv4CIDRBlock, EnablePrivateEndpoint, DatabaseEncryptionConfig, EvaluationMode, ... |
| `src/infra/clients/resilience/types.go` | DefaultResilienceConfig |
| `src/shared/errors/application.error.go` | err, IsConflictError, appErr |

## Connected Communities

- **app/bridges +42 dirs** (27 cross-edges)
- **app/bridges +29 dirs** (23 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (18 cross-edges)
- **infrastructure/adapters +16 dirs** (15 cross-edges)
- **clients/gateway +13 dirs** (10 cross-edges)
- **rest/v1 +18 dirs** (7 cross-edges)
- **. +2 dirs · TestPrometheusAdapter_FailureIn…** (6 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (6 cross-edges)
- **clients/certificates +40 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (6 cross-edges)
- **clients/kms +16 dirs** (5 cross-edges)
- **app/bridges +24 dirs** (4 cross-edges)
- **features/cost-allocation · compliantInput** (4 cross-edges)
- **infrastructure/adapters +15 dirs** (3 cross-edges)
- **clients/resilience +2 dirs** (3 cross-edges)
- **cost-allocation/internal · Allocation** (3 cross-edges)
- **app/bridges +15 dirs · BuildModule** (2 cross-edges)
- **infrastructure/adapters +7 dirs · NewNotFoundError** (2 cross-edges)
- **. +2 dirs · EvaluateSidecar** (1 cross-edges)
- **internal/contracts +9 dirs** (1 cross-edges)
- **. +2 dirs · WithAsyncJobAuthContext** (1 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)
- **environment-management/tests +12 dirs** (1 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **infrastructure/lifecycle · SelfServiceSweeperLifecycle** (1 cross-edges)
- **infrastructure/adapters +42 dirs** (1 cross-edges)
- **role-based-access-control/internal · SidecarPDPConfig** (1 cross-edges)
- **internal/service · EvaluateWithSidecarPDP** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **app/bridges · TestWorkloadRegimeBridge_Evalua…** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-485")
explore(operation:"context", task:"understand infrastructure/adapters +22 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
