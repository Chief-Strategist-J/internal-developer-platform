---
name: gortex-rest-v1-7-dirs
description: "Work in the rest/v1 +7 dirs area — 361 symbols across 13 files (80% cohesion)"
---

# rest/v1 +7 dirs

361 symbols | 13 files | 80% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.router.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go`
- `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/infra/clients/gitops/committer.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.rest.handler.go` | NewKubernetesWorkloadHandler, s |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.router.go` | m, h, NewKubernetesWorkloadRouter |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes_workload_handler_test.go` | setupTestHandler, svc, store, k8sClient |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | WorkloadProvisionRecord, BreakglassJustification, AuditDestinationBucket, PublicID, CPURequest, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.gitops.adapter.go` | branch, email, NewGitOpsDeliveryAdapter, committer, branch, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | NewKubernetesClientAdapter, client, NewLiveKubernetesClientAdapter, adapter, endpoint |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.memory.repository.adapter.go` | byKey, ctx, tenantID, GetByID, existing, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/ports/kubernetes-workload-provisioning.repository.port.go` | WorkloadStorePort, GitOpsDeliveryPort, K8sClientPort |
| `src/features/kubernetes-workload-provisioning/internal/service/kubernetes-workload-provisioning.service.go` | tenantID, guard, ok, ciphertext, timeout, ... |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | Config, handler, realK8s, store, PolicyGuard, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_async_drift_test.go` | asyncCtx, err, TestWorkloadProvisioning_AsyncJobDriftEnforcedViaConsumerPort, store, ctx, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | result, TestWorkloadProvisioningQuotaExceeded, gitopsAdapter, err, list, ... |
| `src/infra/clients/gitops/committer.go` | GitManifestCommitter, signingSecret, NewGitManifestCommitter, signingSecret, signingSecret |

## Connected Communities

- **infrastructure/adapters +25 dirs** (13 cross-edges)
- **role-based-access-control/tests +48 dirs** (13 cross-edges)
- **clients/certificates +40 dirs** (7 cross-edges)
- **app/bridges +42 dirs** (6 cross-edges)
- **clients/gateway +13 dirs** (5 cross-edges)
- **infrastructure/adapters +7 dirs** (4 cross-edges)
- **features/kubernetes-workload-provisioning · TransitionWorkloadState** (4 cross-edges)
- **infrastructure/adapters +9 dirs** (4 cross-edges)
- **clients/cloudresource +24 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (2 cross-edges)
- **clients/kms +16 dirs** (2 cross-edges)
- **infrastructure/adapters +16 dirs** (2 cross-edges)
- **domain/rules +26 dirs** (2 cross-edges)
- **infrastructure/adapters +41 dirs** (1 cross-edges)
- **. +2 dirs · WithAsyncJobAuthContext** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **client-go +4 dirs** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **features/kubernetes-workload-provisioning · TestValidateSpecApprovalProduct…** (1 cross-edges)
- **environment-management/tests +10 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-346")
explore(operation:"context", task:"understand rest/v1 +7 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
