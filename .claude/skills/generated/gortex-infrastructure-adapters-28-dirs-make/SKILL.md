---
name: gortex-infrastructure-adapters-28-dirs-make
description: "Work in the infrastructure/adapters +28 dirs · make area — 649 symbols across 46 files (71% cohesion)"
---

# infrastructure/adapters +28 dirs · make

649 symbols | 46 files | 71% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.analysis.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.orchestrator.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.repository.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.traffic.port.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go`
- `src/infra/clients/gitops/committer.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | make, Strings |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | violationCodes, name, seenInvariants, mapEvaluationToSummary, names, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | TenantID, CostCenter, ProjectID, ProjectOwner |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | context, input, project, rule, request, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | codes, codes, mapAllocationToSummary, allocation, violation |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | plan, input |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | Version, AbortRolloutInput, CreatedAt, UpdatedAt, AbortDrain, ... |
| `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go` | from, FromState, to, allowed, to, ... |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | verifySamplesAndRecord, evalErr, ctx, analysis, err, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go` | FailClosedDeliveryAdapter, reason |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | workloadID, metricQuery, copied, NewFakeAnalysisAdapter, vals, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | NewFakeDRGuardAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | NewFakeOrchestratorAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | SetMeshHealthy, w, FakeTrafficAdapter, GetTrafficWeight, NewFakeTrafficAdapter, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | executions, key, UpdateExecutionStatus, executionID, key, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | strategyTypeStr, stepsJSON, unmarshalErr, finalizePlanScan, plan, ... |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.analysis.port.go` | AnalysisPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.orchestrator.port.go` | OrchestratorPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.repository.port.go` | RepositoryPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.traffic.port.go` | TrafficPort |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | ctx, traffic, input, plan, analysis, ... |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | closure@53, traffic, tenantID, err, exec, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | NewCloudProviderDRAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | ListPlans, ctx, NewMemoryDRStoreAdapter, tenantID, p, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | db, NewPostgresDRRepositoryAdapter |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | tenantID, rec, NewMemoryProjectProvisionerAdapter, out, NewMemoryControlPlaneAdapter, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | a, out, NewMemoryRegistryAdapter, ListAccessRequestsByEnv, envUID, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | NewMemoryOutboxAdapter |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | m, out, mappings, groupSet, out, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | NewMemoryRepositoryAdapter, NewMemoryImageScannerAdapter |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | store, setupTestHandler, k8sClient, svc |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | author, email, branch, author, branch, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | NewKubernetesClientAdapter, endpoint |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | timeline, records, filter, byKey, results, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go` | WorkloadStorePort, K8sClientPort, GitOpsDeliveryPort |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | store, pg, policyGuard, pg, NewService, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go` | err, TestWorkloadProvisioning_AsyncJobDriftEnforcedViaConsumerPort, cmd, ctx, t, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | ctx, k8sClient, svc, TestWorkloadProvisioning_RejectsPermissiveMtlsInProduction, err, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | NewMemoryPolicyRepositoryAdapter |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ServiceKey, TenantID, SagaLockRecord, State, ActiveOperation |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | NewMemoryProvisioningGovernanceAdapter |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | NewMemoryProvisioningReservationAdapter, memoryReservationEntry, record, expiresAt |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | closure@153, ListClusters, tenantID, ctx |
| `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go` | store, MemoryServiceCatalogAdapter, mu, NewMemoryServiceCatalogAdapter |
| `src/infra/clients/gitops/committer.go` | signingSecret, GitManifestCommitter, signingSecret, signingSecret, NewGitManifestCommitter |

## Connected Communities

- **clients/cloudresource +14 dirs** (19 cross-edges)
- **infrastructure/adapters +27 dirs** (19 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (15 cross-edges)
- **domain/rules +24 dirs** (9 cross-edges)
- **internal/contracts +44 dirs** (8 cross-edges)
- **clients/gateway +16 dirs** (7 cross-edges)
- **infrastructure/adapters +44 dirs** (6 cross-edges)
- **internal/contracts +14 dirs** (4 cross-edges)
- **infrastructure/adapters +19 dirs** (4 cross-edges)
- **infrastructure/adapters +6 dirs** (3 cross-edges)
- **kubernetes-workload-provisioning/internal · WorkloadProvisionRecord** (3 cross-edges)
- **infrastructure/adapters +37 dirs** (3 cross-edges)
- **infra/observability +19 dirs** (3 cross-edges)
- **infrastructure/adapters +10 dirs** (3 cross-edges)
- **features/kubernetes-workload-provisioning · WorkloadProvisioningService** (2 cross-edges)
- **infrastructure/adapters +3 dirs** (2 cross-edges)
- **features/kubernetes-workload-provisioning · ModuleDeps** (1 cross-edges)
- **features/deployment-strategies · TestMetricAnalysis_Evaluation** (1 cross-edges)
- **features/policy-as-code · TransitionPolicyLifecycle** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **features/deployment-strategies · TestInvariantP03_PrePodTrafficS…** (1 cross-edges)
- **infrastructure/adapters +28 dirs · int** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TransitionWorkloadState** (1 cross-edges)
- **infrastructure/adapters +21 dirs** (1 cross-edges)
- **infra/middleware +41 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **internal/service · AsyncJobAuthContext** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-231")
explore(operation:"context", task:"understand infrastructure/adapters +28 dirs · make", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
