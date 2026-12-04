---
name: gortex-clients-cloudresource-25-dirs
description: "Work in the clients/cloudresource +25 dirs area — 924 symbols across 32 files (69% cohesion)"
---

# clients/cloudresource +25 dirs

924 symbols | 32 files | 69% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:k8s.io/apimachinery/pkg/util/intstr`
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
| `` | ReplaceAll, Sprintf, CommandContext |
| `external-call::dep:k8s.io/apimachinery/pkg/util/intstr` | k8s.io/apimachinery/pkg/util/intstr |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | PauseDuration, ID, Metrics, ThresholdValue, TenantID, ... |
| `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go` | to, ValidateTransition, from, Error, from, ... |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | ExecuteStepProgression, drainMsg, ctx, analysis, nextIndex, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | ctx, workloadID, weightPct, SetTrafficWeight, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | mapPrometheusHTTPStatus, statusCode |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | executionID, tenantID, AdvanceRolloutStep, ctx |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | closure@53, tt, t, TestRolloutStateMachine_Transitions, tests |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | baseURL, standbyCluster, fs, ctx, primaryRegion, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | DRSecretSyncSource, DRDataStoreType |
| `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go` | ready, clusterPort, err, store, plan, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | exists, CheckCertificateValidity, ctx, latency, key, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | storeType, ctx, storeType, resp, buf, ... |
| `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go` | SecretReplicationPort, TrafficRoutingPort, DatabaseFailoverPort, ClusterFailoverPort, DependencyProbePort |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | secret, NewDisasterRecoveryService, cluster, traffic, wf, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | TerraformImportBlock, To, pid, blocks, region, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | repoSlug, target, ResolveRepositoryID, resp, err, ... |
| `src/features/image-security/internal/contracts/image-security.types.go` | Prio2Count, WaiverApplied, SlotViolations, SecretsCount, PrioUCount, ... |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | EvaluateImageSecurityPolicy, now, criticalZeroDay, cmd, guardMsg, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Count, CPULimit, DestinationBucket, ServiceID, ArgoCDApplicationYAML, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | consecLimit, CPURequest, DefaultLimitMemory, m, resolveAuditDefaults, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | meta, cmd, closure@239, meta, stepSynthesizeCloud, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | err, req, files, RevertManifestBundle, CommitManifestBundle, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | buildPDBObject, workloadName, hosts, cmd, quotas, ... |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | clean, fallbackID, derivePublicID, explicitID, clean |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | ctx, cmd, err, client, err, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | sinkYAML, TestGenerateLogSinkAndBucketYAML, bucketYAML, cmd, t |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | ledger, executor, manifest, workloadID, result, ... |
| `src/infra/clients/cloudresource/manifest_generator.go` | ValidateIAMRole, KCCMetadata, Annotations, wiBinding, GenericKCCManifest, ... |
| `src/infra/clients/cloudresource/types.go` | WorkloadID, ManifestYAML, UpdatedAt, TargetIPs, ManifestResult, ... |
| `src/infra/clients/gitops/types.go` | ManifestFile, Path, Content |

## Connected Communities

- **app/bridges +42 dirs** (46 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (26 cross-edges)
- **clients/certificates +40 dirs** (25 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (20 cross-edges)
- **infrastructure/adapters +42 dirs** (11 cross-edges)
- **clients/gateway +13 dirs** (7 cross-edges)
- **infrastructure/adapters +15 dirs** (7 cross-edges)
- **domain/rules +26 dirs** (6 cross-edges)
- **internal/contracts +9 dirs** (5 cross-edges)
- **infrastructure/adapters +7 dirs · NewNotFoundError** (5 cross-edges)
- **pkg/api +2 dirs · mapKubernetesError** (4 cross-edges)
- **. +2 dirs · doRequest** (4 cross-edges)
- **infrastructure/adapters +7 dirs · RunTraced** (3 cross-edges)
- **app/bridges +29 dirs** (3 cross-edges)
- **environment-management/tests +12 dirs** (3 cross-edges)
- **app/bridges +24 dirs** (3 cross-edges)
- **clients/rollouts +7 dirs** (2 cross-edges)
- **infrastructure/adapters +23 dirs** (2 cross-edges)
- **features/deployment-strategies +26 dirs** (2 cross-edges)
- **features/deployment-strategies · TestMetricAnalysis_Evaluation** (1 cross-edges)
- **rest/v1 +7 dirs** (1 cross-edges)
- **disaster-recovery/internal · scanDRPlan** (1 cross-edges)
- **clients/resilience +13 dirs** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **infrastructure/adapters +22 dirs** (1 cross-edges)
- **features/deployment-strategies · TestInvariantP03_PrePodTrafficS…** (1 cross-edges)
- **clients/kms +16 dirs** (1 cross-edges)
- **. +2 dirs · EvaluateSidecar** (1 cross-edges)
- **pkg/api +2 dirs · TestWorkloadProvisioningService…** (1 cross-edges)
- **features/image-security · TestValidateDigestVEX_D05** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-490")
explore(operation:"context", task:"understand clients/cloudresource +25 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
