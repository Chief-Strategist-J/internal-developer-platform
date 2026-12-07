---
name: gortex-infrastructure-adapters-27-dirs
description: "Work in the infrastructure/adapters +27 dirs area — 581 symbols across 42 files (69% cohesion)"
---

# infrastructure/adapters +27 dirs

581 symbols | 42 files | 69% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridges_test.go`
- `src/app/bridges/cost__catalog.bridge.go`
- `src/app/bridges/workload__policy.bridge.go`
- `src/app/bridges/workload__rbac.bridge.go`
- `src/features/cost-allocation/index.go`
- `src/features/cost-allocation/tests/cost-allocation_service_test.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/tests/port_conformance_test.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/role-based-access-control/index.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go`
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
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/cloud_resource_test.go`
- `src/infra/clients/cluster/cluster_client.go`
- `src/infra/clients/cluster/cluster_test.go`
- `src/infra/clients/cluster/types.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/infra/clients/resilience/types.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Background, Redirect, NewServer |
| `src/app/bridges/bridges_test.go` | ccPort, ccNil, err, TestGitopsRBACBridge_EvaluatesTaskLease, err, ... |
| `src/app/bridges/cost__catalog.bridge.go` | hopTimeout, spec, closure@54, ctx, catalog, ... |
| `src/app/bridges/workload__policy.bridge.go` | NewWorkloadPolicyBridge, disabled, SetDisabled, policy |
| `src/app/bridges/workload__rbac.bridge.go` | rbac, disabled, WorkloadRBACBridge, SetDisabled, NewWorkloadRBACBridge, ... |
| `src/features/cost-allocation/index.go` | CatalogServiceLabel, Name, Owner, ID, CatalogLabelBridge, ... |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | err, t, err, err, replay, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | NewPrometheusAnalysisAdapter, burst, executor, err, timeout, ... |
| `src/features/deployment-strategies/tests/port_conformance_test.go` | closure@259, TestPrometheusAdapter_FailureInjectionAndHardInvariants, resCfg, ctx, closure@286, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | body, ctx, projectID, BatchEnableAPIs, SetDisabled, ... |
| `src/features/environment-management/tests/environment_management_test.go` | closure@111, err, t, gcpSrv, err, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go` | record, Update, ctx, closure@127 |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_performance_test.go` | b, ctx, BenchmarkExecuteReconciliationPlan, manifests, i |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | now, err, err, TestGitOpsReconciliationAdversarialStaleCASConflict, rec, ... |
| `src/features/image-security/tests/image_security_full_test.go` | redirectSrv, err, okAdapter, adapter, ver, ... |
| `src/features/role-based-access-control/index.go` | RBACBridgeProvider |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | res, usage, srv, closure@108, res, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | NewSelfServiceProvisioningHandler, svc |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | Name, IdempotencyMode, ExpiresAt, BudgetUnits, PublicID, ... |
| `src/features/self-service-provisioning/internal/domain/machines/self-service-provisioning.machine.go` | ProvisioningState, from, to, ValidateTransition |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | syncStatus, availableReplicas, EvaluateObservedReady, isDataBearing, healthStatus, ... |
| `src/features/self-service-provisioning/internal/domain/workflows/self-service-provisioning.saga.workflow.go` | BuildProvisioningSagaSteps |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | client, CloudResourceClientAdapter, NewCloudResourceClientAdapter, client |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | NewGKEClusterClientAdapter, client |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.approval.adapter.go` | RecordApproval, mu, ctx, approvalID, MemoryProvisioningApprovalAdapter, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.ledger.adapter.go` | RecordIntent, closure@34, intent, spec, NewMemoryProvisioningLedgerAdapter, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.approval.adapter.go` | NewPostgresProvisioningApprovalAdapter, db, db, PostgresProvisioningApprovalAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | NewPostgresProvisioningGovernanceAdapter, db |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | NewPostgresProvisioningLedgerAdapter, db |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | CloudResourceProvisionerPort, ProvisioningLedgerPort, ProvisioningApprovalPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | port, port, port, WithApprovalPin, approvalID, ... |
| `src/features/self-service-provisioning/self-service-provisioning.module.go` | buildProvisioningLifecycles, svc, BuildModule, deps, redisClient, ... |
| `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go` | err, resCfg, spec, validCtx, err, ... |
| `src/infra/clients/argocd/argocd_test.go` | expiredCtx, resCfg, server, err, resp, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | NewCloudResourceClient, resConfig |
| `src/infra/clients/cloudresource/cloud_resource_test.go` | client, spec, err, defaultMetadata, client, ... |
| `src/infra/clients/cluster/cluster_client.go` | NewGKEClusterClient, resConfig |
| `src/infra/clients/cluster/cluster_test.go` | err, t, client, err, client, ... |
| `src/infra/clients/cluster/types.go` | State, EvaluationMode, SecureBoot, IntegrityMonitoring, KeyName, ... |
| `src/infra/clients/resilience/resilience_test.go` | t, closure@166, closure@135, cfg, TestResilienceExecutorIntegration, ... |
| `src/infra/clients/resilience/types.go` | DefaultResilienceConfig |
| `src/shared/errors/application.error.go` | IsConflictError, err, appErr |

## Entry Points

- `src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go::TestSelfService_INV09_INV10_EC09_ApprovalAndPlanPinning`

## Connected Communities

- **infrastructure/adapters +44 dirs** (24 cross-edges)
- **infra/middleware +41 dirs** (22 cross-edges)
- **infra/observability +19 dirs** (14 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (12 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (12 cross-edges)
- **infrastructure/adapters +37 dirs** (10 cross-edges)
- **infrastructure/adapters +28 dirs · make** (9 cross-edges)
- **internal/contracts +44 dirs** (8 cross-edges)
- **clients/gateway +16 dirs** (8 cross-edges)
- **infrastructure/adapters +19 dirs** (7 cross-edges)
- **internal/contracts +14 dirs** (6 cross-edges)
- **infrastructure/adapters +13 dirs** (6 cross-edges)
- **infra/observability +12 dirs** (5 cross-edges)
- **clients/resilience +2 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +5 dirs · TestLivePostgresGitOpsReconcili…** (4 cross-edges)
- **features/cost-allocation · compliantInput** (4 cross-edges)
- **clients/cloudresource +14 dirs** (4 cross-edges)
- **role-based-access-control/tests +10 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (3 cross-edges)
- **cost-allocation/internal · Allocation** (3 cross-edges)
- **infrastructure/adapters +21 dirs** (3 cross-edges)
- **infrastructure/adapters +28 dirs · int** (3 cross-edges)
- **infrastructure/adapters · doGCPTypedJSON** (2 cross-edges)
- **infrastructure/adapters +6 dirs** (2 cross-edges)
- **app/bridges +19 dirs** (2 cross-edges)
- **internal/service +8 dirs** (2 cross-edges)
- **app/bridges +2 dirs** (2 cross-edges)
- **features/role-based-access-control · bfsHierarchyPermissions** (1 cross-edges)
- **features/role-based-access-control · attachSidecarPDP** (1 cross-edges)
- **infrastructure/adapters · CreateProject** (1 cross-edges)
- **cmd/idp +16 dirs** (1 cross-edges)
- **features/gitops-reconciliation +2 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning +2 dirs** (1 cross-edges)
- **role-based-access-control/internal · EvaluateSidecar** (1 cross-edges)
- **app/bridges +6 dirs · RecordIntegrationCall** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-565")
explore(operation:"context", task:"understand infrastructure/adapters +27 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/self-service-provisioning/tests/self_service_provisioning_api_test.go::TestSelfService_INV09_INV10_EC09_ApprovalAndPlanPinning"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
