---
name: gortex-infrastructure-adapters-23-dirs
description: "Work in the infrastructure/adapters +23 dirs area — 647 symbols across 34 files (64% cohesion)"
---

# infrastructure/adapters +23 dirs

647 symbols | 34 files | 64% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go`
- `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/deployment-strategies/tests/deployment_strategies_test.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/service-templates/internal/contracts/service-templates.types.go`
- `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go`
- `src/features/service-templates/tests/service_templates_constraints_test.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/cloudresource/types.go`
- `src/infra/clients/gitops/types.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Sprintf |
| `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go` | c, checks, Check, fields, touched, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | SidecarHealthy, ReplicasDesired, PodHealthReport, ExpectedVersion, ExecutionStatusUpdate, ... |
| `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go` | FromState, StateMachineError, Error, ToState |
| `src/features/deployment-strategies/internal/domain/rules/deployment-strategies.rules.go` | report, ValidateCanaryReadiness |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | err, awaitCanaryDrain, drainMsg, ctx, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_analysis.adapter.go` | vals, err, tenantID, metricQuery, ok, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_dr_guard.adapter.go` | workloadID, ctx, IsWorkloadFenced, key, tenantID, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_orchestrator.adapter.go` | stableImages, workloadID, forceErr, PromoteStableRevision, rep, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | tenantID, ctx, weightPct, SetTrafficWeight, CheckMeshHealth, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/memory_repository.adapter.go` | exists, UpdateExecutionStatus, key, upd, exec |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | statusCode, mapPrometheusHTTPStatus |
| `src/features/deployment-strategies/tests/deployment_strategies_test.go` | unreadyReport, err, err, missingSidecar, TestInvariantP03_PrePodTrafficShift, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | DRDataStoreType |
| `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go` | cluster, NewDRFailoverWorkflow, traffic, store, db |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | exists, ctx, exists, ctx, latency, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | reqURL, planName, primaryRegion, err, reqURL, ... |
| `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go` | DependencyProbePort, DatabaseFailoverPort, SecretReplicationPort, ClusterFailoverPort, TrafficRoutingPort |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | buildDrillAndEvidence, plan, evRec, rawUUID, rec, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | buildEnvSecretRefs, region, refs, env, pid |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | p2Count, criticalZeroDay, s, vexBlockReason, p0Count, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | cmd, step, r, hosts, buildRolloutSteps, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | meta, synthesizeCloudSQL, buildRolloutConfig, synthesizeWorkloadIdentity, cmd, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | files, buildManifestFiles, files, files, tenantID, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | certYAML, meta, hosts, wi, dataBuilder, ... |
| `src/features/service-templates/internal/contracts/service-templates.types.go` | Error |
| `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go` | IDGeneratorPort |
| `src/features/service-templates/tests/service_templates_constraints_test.go` | enableStmt, assertTableRLSPolicy, pat, t, code, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | NewUUID, n, prefix, NewPublicID, seqIDGen |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | workloadID, manifest, rec, ledger, ctx, ... |
| `src/infra/clients/cloudresource/manifest_generator.go` | buildDNSRecordManifest, marshalIAMManifests, manifests, role, Name, ... |
| `src/infra/clients/cloudresource/types.go` | GSAEmail, TTL, KSAName, TargetHost, Metadata, ... |
| `src/infra/clients/gitops/types.go` | ManifestFile, Path, Content |
| `src/shared/errors/application.error.go` | message, NewDeadlineExceededError |

## Connected Communities

- **infrastructure/adapters +59 dirs** (19 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (14 cross-edges)
- **infrastructure/adapters +7 dirs** (13 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (10 cross-edges)
- **infrastructure/adapters +68 dirs** (10 cross-edges)
- **internal/contracts +23 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (6 cross-edges)
- **infrastructure/adapters +39 dirs** (6 cross-edges)
- **automated-rollback/tests +38 dirs** (5 cross-edges)
- **internal/contracts +15 dirs** (3 cross-edges)
- **infrastructure/adapters +9 dirs** (3 cross-edges)
- **infrastructure/adapters +33 dirs** (3 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (3 cross-edges)
- **rest/v1 +14 dirs** (3 cross-edges)
- **infrastructure/adapters +41 dirs** (2 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (2 cross-edges)
- **. +1 dirs · TestSQLContract_KeysForeignKeys…** (2 cross-edges)
- **clients/gitops** (2 cross-edges)
- **infrastructure/adapters +26 dirs** (1 cross-edges)
- **internal/contracts +8 dirs** (1 cross-edges)
- **infra/observability +27 dirs** (1 cross-edges)
- **infrastructure/adapters +6 dirs** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **google +9 dirs** (1 cross-edges)
- **clients/rollouts +5 dirs** (1 cross-edges)
- **infra/middleware +32 dirs** (1 cross-edges)
- **cmd/idp +5 dirs** (1 cross-edges)
- **app/bridges +46 dirs** (1 cross-edges)
- **cmd/idp +14 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-746")
explore(operation:"context", task:"understand infrastructure/adapters +23 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
