---
name: gortex-infrastructure-adapters-39-dirs
description: "Work in the infrastructure/adapters +39 dirs area — 772 symbols across 64 files (68% cohesion)"
---

# infrastructure/adapters +39 dirs

772 symbols | 64 files | 68% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cmd/idp/tunnel_adapter.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go`
- `src/features/autoscaling/internal/service/autoscaling.service.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go`
- `src/features/cost-allocation/internal/service/cost-allocation.service.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.analysis.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.orchestrator.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.repository.port.go`
- `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.traffic.port.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go`
- `src/features/service-templates/internal/domain/rules/parameter-validation.rules.go`
- `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/infra/clients/gateway/route_generator.go`
- `src/infra/clients/gateway/types.go`
- `src/infra/clients/gitops/committer.go`
- `src/infra/clients/kms/envelope_engine.go`
- `src/infra/clients/kms/envelope_test.go`
- `src/infra/clients/kms/kms_port.go`
- `src/infra/clients/kms/mock_kms.go`
- `src/infra/middleware/idempotency.middleware.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | New, zip, copy, sha256, Strings, ... |
| `src/cmd/idp/tunnel_adapter.go` | queueSize, logWriter, queueSize, newTunnelTelemetryPipeline |
| `src/features/automated-rollback/internal/contracts/automated-rollback.schema.go` | dup, seen, raw, err, out, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go` | SettingKeys, keys, s, keys |
| `src/features/autoscaling/internal/service/autoscaling.service.go` | names, violation, mapEvaluationToSummary, violationCodes, name, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | NamespaceRequests, TenantID, TenantID, CostCenter, CostCenter, ... |
| `src/features/cost-allocation/internal/domain/rules/cost-allocation.allocation.rules.go` | input, project, context, mapInputToContext, request, ... |
| `src/features/cost-allocation/internal/service/cost-allocation.service.go` | codes, mapAllocationToSummary, violation, codes, allocation |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | input |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | StartRolloutInput, WorkloadID, TenantID, MigrationMetadata, TargetImage, ... |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | orchestrator, NewCanaryRolloutWorkflow, analysis, traffic |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fail_closed.adapter.go` | reason, FailClosedDeliveryAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | samples, vals, metricQuery, mu, FakeAnalysisAdapter, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | NewFakeDRGuardAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | NewFakeOrchestratorAdapter |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | meshHealthy, GetTrafficWeight, healthy, forceErr, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | exec, NewMemoryRepositoryAdapter, key, tenantID, key, ... |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.analysis.port.go` | AnalysisPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.orchestrator.port.go` | OrchestratorPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.repository.port.go` | RepositoryPort |
| `src/features/deployment-strategies/internal/infrastructure/ports/deployment-strategies.traffic.port.go` | TrafficPort |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | execution, active, input, ctx, orchestrator, ... |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | exec, analysis, err, drGuard, drGuard, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | NewCloudProviderDRAdapter |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | ListPlans, tenantID, p, result, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.postgres.repository.adapter.go` | db, NewPostgresDRRepositoryAdapter |
| `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go` | k, encodeBundleZip, name, files, err, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | buildGoogleResources, res, GoogleSharedVPC, apis, envType, ... |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | c, out, ListEnvClasses, out, tenantID, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | NewMemoryOutboxAdapter |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | mappings, ComputeDesiredRoles, out, r, groupSet, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | NewMemoryRepositoryAdapter |
| `src/features/image-security/internal/infrastructure/adapters/image-security.scanner.adapter.go` | NewMemoryRepositoryAdapter, NewMemoryImageScannerAdapter |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | s, NewKubernetesWorkloadHandler |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | store, k8sClient, setupTestHandler, svc |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | author, author, email, committer, email, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | endpoint, NewKubernetesClientAdapter |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.kms.adapter.go` | engine, KMSEncryptionAdapter, engine, NewKMSEncryptionAdapter |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | timeline, NewMemoryWorkloadRepositoryAdapter, mu, byKey, List, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go` | K8sClientPort, GitOpsDeliveryPort, KmsEncryptionPort, WorkloadStorePort |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | ctx, identityGuard, kmsPort, verifyAsyncJobDrift, policyGuard, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | wireServiceGuards, deps, svc |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go` | asyncCtx, TestWorkloadProvisioning_AsyncJobDriftEnforcedViaConsumerPort, res, k8sClient, cmd, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | t, store, err, svc, store, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | NewMemoryPolicyRepositoryAdapter |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | copied, ListEvents |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | NewMemoryRevocationAdapter |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ActiveOperation, ServiceKey, TenantID, SweeperReport, State, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | NewMemoryProvisioningGovernanceAdapter, ctx, closure@117, RunSweeper |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | NewMemoryProvisioningReservationAdapter, expiresAt, record, memoryReservationEntry |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | tenantID, RunSweeper, ctx, closure@153, ctx, ... |
| `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.repository.adapter.go` | store, MemoryServiceCatalogAdapter, NewMemoryServiceCatalogAdapter, mu |
| `src/features/service-templates/internal/domain/rules/parameter-validation.rules.go` | answers, a, indexAnswers, out |
| `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go` | ComputeParametersDigest, a, closure@28, answers, sum, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go` | a, k, k, k, k, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | newMemRepo |
| `src/infra/clients/gateway/route_generator.go` | m, rules, r, Matches, rule, ... |
| `src/infra/clients/gateway/types.go` | BackendRefs, Matches, HTTPRouteRule |
| `src/infra/clients/gitops/committer.go` | signingSecret, file, files, NewGitManifestCommitter, signingSecret, ... |
| `src/infra/clients/kms/envelope_engine.go` | dek, generateRandomBytes, plaintext, encryptedDEK, kmsClient, ... |
| `src/infra/clients/kms/envelope_test.go` | tamperedEnv, env, err, err, engine, ... |
| `src/infra/clients/kms/kms_port.go` | KMSClientPort |
| `src/infra/clients/kms/mock_kms.go` | mu, NewMockKMSClient, MockKMSClient, keys, ctx, ... |
| `src/infra/middleware/idempotency.middleware.go` | err, bodyBytes, err, r, computeRequestFingerprint, ... |

## Connected Communities

- **gitops-reconciliation/tests +44 dirs** (33 cross-edges)
- **environment-management/tests +28 dirs** (24 cross-edges)
- **automated-rollback/tests +38 dirs** (24 cross-edges)
- **infrastructure/adapters +59 dirs** (16 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (9 cross-edges)
- **infrastructure/adapters +23 dirs** (8 cross-edges)
- **features/deployment-strategies · abortRollout** (7 cross-edges)
- **internal/contracts +15 dirs** (6 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (6 cross-edges)
- **infrastructure/adapters +9 dirs** (4 cross-edges)
- **infra/observability +27 dirs** (4 cross-edges)
- **infrastructure/adapters +68 dirs** (4 cross-edges)
- **infrastructure/adapters +41 dirs** (4 cross-edges)
- **. +7 dirs** (4 cross-edges)
- **infrastructure/adapters +26 dirs** (3 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (3 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (3 cross-edges)
- **app/bridges +46 dirs** (2 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (2 cross-edges)
- **infrastructure/adapters +6 dirs** (2 cross-edges)
- **kubernetes-workload-provisioning/internal · WorkloadProvisionRecord** (2 cross-edges)
- **deployment-strategies/internal · GetExecution** (1 cross-edges)
- **features/policy-as-code · TransitionPolicyLifecycle** (1 cross-edges)
- **clients/gateway · HTTPRouteBackendRef** (1 cross-edges)
- **infra/middleware +32 dirs** (1 cross-edges)
- **deployment-strategies/internal · CanaryPolicyConfig** (1 cross-edges)
- **kubernetes-workload-provisioning/internal · runProvisionGuards** (1 cross-edges)
- **internal/contracts · normalizeSignalIdentifiers** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-317")
explore(operation:"context", task:"understand infrastructure/adapters +39 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
