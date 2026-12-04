---
name: gortex-clients-cloudresource-24-dirs
description: "Work in the clients/cloudresource +24 dirs area — 922 symbols across 31 files (69% cohesion)"
---

# clients/cloudresource +24 dirs

922 symbols | 31 files | 69% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/image-security/internal/contracts/image-security.types.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/cloudresource/types.go`
- `src/infra/clients/gitops/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | CommandContext, ReplaceAll, Sprintf |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | MeasuredValue, Verdict, ThresholdValue, TenantID, MetricName, ... |
| `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go` | from, FromState, to, ValidateTransition, StateMachineError, ... |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | minSamples, ctx, fenceErr, err, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | ctx, tenantID, err, key, workloadID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | statusCode, mapPrometheusHTTPStatus |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | tenantID, AdvanceRolloutStep, executionID, ctx |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | closure@53, TestRolloutStateMachine_Transitions, t, tt, tests |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | err, fs, targetRTO, targetRPO, primaryRegion, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | DRDataStoreType, DRSecretSyncSource |
| `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go` | err, ExecuteFailover, plan, clusterPort, err, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | start, SyncSecretsToDR, ctx, healthy, valid, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | reqURL, start, GoogleCloudDRAdapter, storeType, drRegion, ... |
| `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go` | TrafficRoutingPort, SecretReplicationPort, DependencyProbePort, DatabaseFailoverPort, ClusterFailoverPort |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | wf, db, store, probe, cluster, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | region, To, blocks, buildAdoptImportBlocks, TerraformImportBlock, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | ResolveRepositoryID, ctx, repoSlug, err, target, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | SlotViolations, CriticalCVECount, BlockReason, HasValidSBOM, SecretsCount, ... |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | vexMsg, slotViolations, resolveHighestPriority, guardMsg, highCount, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Namespace, AvailableMemory, ApprovedSpecHash, AnalysisMetrics, InconclusiveLimit, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | bucket, GenerateMeshAuthorizationPolicyYAML, GenerateAnalysisTemplateYAML, AuditLogging, errorDeltaQuery, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | effectiveCostCenter, bundle, cmd, stepSynthesizeCloud, buildRolloutConfig, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | files, files, revertPath, ctx, content, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | namespace, mutations, key, buildPDBYAML, cmd, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | bErr, mutations, explicitID, cmd, cmd, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | client, mutations, applied, err, t, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | sinkYAML, bucketYAML, TestGenerateLogSinkAndBucketYAML, t, cmd |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | spec, resourceID, now, err, now, ... |
| `src/infra/clients/cloudresource/manifest_generator.go` | spec, Annotations, err, sb, manifests, ... |
| `src/infra/clients/cloudresource/types.go` | DeletionProtection, Environment, DeletionProtection, WorkloadIdentityBindingSpec, AppUser, ... |
| `src/infra/clients/gitops/types.go` | Path, Content, ManifestFile |

## Connected Communities

- **app/bridges +42 dirs** (45 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (26 cross-edges)
- **clients/certificates +40 dirs** (25 cross-edges)
- **role-based-access-control/tests +48 dirs** (20 cross-edges)
- **infrastructure/adapters +41 dirs** (11 cross-edges)
- **environment-management/tests +10 dirs** (9 cross-edges)
- **clients/gateway +13 dirs** (7 cross-edges)
- **infrastructure/adapters +15 dirs** (7 cross-edges)
- **domain/rules +26 dirs** (6 cross-edges)
- **. +2 dirs · doRequest** (4 cross-edges)
- **app/bridges +30 dirs** (4 cross-edges)
- **infrastructure/adapters +7 dirs** (4 cross-edges)
- **internal/contracts +9 dirs** (4 cross-edges)
- **pkg/api +2 dirs · mapKubernetesError** (3 cross-edges)
- **clients/resilience +12 dirs** (3 cross-edges)
- **infrastructure/adapters +9 dirs** (3 cross-edges)
- **infrastructure/adapters +24 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (2 cross-edges)
- **clients/rollouts +7 dirs** (2 cross-edges)
- **clients/kms +16 dirs** (2 cross-edges)
- **features/deployment-strategies +17 dirs** (2 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)
- **app/bridges +18 dirs** (1 cross-edges)
- **disaster-recovery/internal · scanDRPlan** (1 cross-edges)
- **features/deployment-strategies · TestMetricAnalysis_Evaluation** (1 cross-edges)
- **features/deployment-strategies · TestInvariantP03_PrePodTrafficS…** (1 cross-edges)
- **. +2 dirs · EvaluateSidecar** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **features/image-security · TestValidateDigestVEX_D05** (1 cross-edges)
- **rest/v1 +7 dirs** (1 cross-edges)
- **infrastructure/adapters +25 dirs** (1 cross-edges)
- **. +1 dirs · extractPrometheusSamples** (1 cross-edges)
- **pkg/api +2 dirs · TestWorkloadProvisioningService…** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-498")
explore(operation:"context", task:"understand clients/cloudresource +24 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
