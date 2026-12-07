---
name: gortex-clients-cloudresource-14-dirs
description: "Work in the clients/cloudresource +14 dirs area — 636 symbols across 20 files (66% cohesion)"
---

# clients/cloudresource +14 dirs

636 symbols | 20 files | 66% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/image-security/internal/domain/rules/image-security.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/infra/clients/cloudresource/cloud_resource_client.go`
- `src/infra/clients/cloudresource/manifest_generator.go`
- `src/infra/clients/cloudresource/types.go`
- `src/infra/clients/gitops/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | CommandContext, Since, Sprintf |
| `src/features/deployment-strategies/internal/domain/machines/deployment-strategies.machine.go` | Error |
| `src/features/deployment-strategies/internal/infrastructure/adapters/fake_traffic.adapter.go` | err, workloadID, tenantID, key, SetTrafficWeight, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/prometheus_analysis.adapter.go` | statusCode, mapPrometheusHTTPStatus |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | Scope, AbortFailoverCommand, TenantID, RunDrillCommand, Actor, ... |
| `src/features/disaster-recovery/internal/domain/workflows/disaster-recovery.workflow.go` | traffic, db, cluster, store, NewDRFailoverWorkflow |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | ctx, CheckDNSRoutingPrecreated, exists, CheckCertificateValidity, ctx, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | cfg, statusCode, start, planName, CheckDNSRoutingPrecreated, ... |
| `src/features/disaster-recovery/internal/infrastructure/ports/disaster-recovery.repository.port.go` | DependencyProbePort, SecretReplicationPort, TrafficRoutingPort, ClusterFailoverPort, DatabaseFailoverPort |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | AbortFailover, err, cmd, plan, abortedOp, ... |
| `src/features/image-security/internal/domain/rules/image-security.rules.go` | vexBlockReason, now, p1Count, imageVulnSummary, highOldFix, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | ViolationMessage, AvailableMemory, QuotaCheckResult, AvailableCPU, SufficientHeadroom |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | totalPods, quota, errQuery, ports, availCPU, ... |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | cmd, buildRolloutConfig, meta, cmd, cmd, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | req, revertPath, workloadName, err, tenantID, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | spec, certYAML, meta, buildCertificateYAML, hosts, ... |
| `src/infra/clients/cloudresource/cloud_resource_client.go` | err, ctx, records, manifest, metadata, ... |
| `src/infra/clients/cloudresource/manifest_generator.go` | dnsRecordSetManifest, Type, sqlUserManifest, Annotations, sqlUserSpec, ... |
| `src/infra/clients/cloudresource/types.go` | KSAName, WorkloadIdentityBindingSpec, ResourceLedgerRecord, Metadata, WorkloadID, ... |
| `src/infra/clients/gitops/types.go` | Path, ManifestFile, Content |

## Connected Communities

- **infrastructure/adapters +19 dirs** (18 cross-edges)
- **internal/contracts +44 dirs** (14 cross-edges)
- **infrastructure/adapters +44 dirs** (13 cross-edges)
- **infrastructure/adapters +37 dirs** (11 cross-edges)
- **cmd/idp +16 dirs** (6 cross-edges)
- **infrastructure/adapters +21 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (4 cross-edges)
- **domain/rules +24 dirs** (4 cross-edges)
- **infrastructure/adapters +28 dirs · make** (3 cross-edges)
- **infrastructure/adapters +6 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **infra/middleware +41 dirs** (2 cross-edges)
- **infrastructure/adapters +13 dirs** (2 cross-edges)
- **internal/contracts +14 dirs** (2 cross-edges)
- **clients/gitops** (2 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (2 cross-edges)
- **infra/observability +19 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **clients/resilience +17 dirs** (1 cross-edges)
- **features/disaster-recovery · TestDRStateMachineTransitions** (1 cross-edges)
- **clients/rollouts +5 dirs** (1 cross-edges)
- **clients/gateway +16 dirs** (1 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-573")
explore(operation:"context", task:"understand clients/cloudresource +14 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
