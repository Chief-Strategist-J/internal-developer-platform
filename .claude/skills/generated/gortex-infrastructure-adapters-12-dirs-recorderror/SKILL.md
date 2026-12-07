---
name: gortex-infrastructure-adapters-12-dirs-recorderror
description: "Work in the infrastructure/adapters +12 dirs · RecordError area — 477 symbols across 14 files (74% cohesion)"
---

# infrastructure/adapters +12 dirs · RecordError

477 symbols | 14 files | 74% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/infra/clients/argocd/types.go`
- `src/infra/observability/tracer.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | AccessGrantState |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | err, out, out, err, ctx, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | EncryptedData, Namespace, Name, SecretReference, Mechanism, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | appName, h, GetApplicationStatus, span, err, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | err, err, tracer, ctx, ok, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go` | err, t, ctx, TestConfigurableSecretAdapter, resolved, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | IncidentTimelineEvent, Metadata, TenantID, Actor, ID, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | event, ListTimelineEvents, limit, err, row, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | err, TestPostgresAdapterValidationGuards, uniqueSuffix, err, err, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | TenantID, ExceptionStatus, ID, err, Validate, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | err, scanExceptionRecord, tenantID, toState, tenantID, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | Close, streamingSessionCloser, cancel |
| `src/infra/clients/argocd/types.go` | HealthStatusCode |
| `src/infra/observability/tracer.go` | attrs, err, StartSpan, ctx, GetTracer, ... |

## Connected Communities

- **infrastructure/adapters +44 dirs** (34 cross-edges)
- **internal/contracts +44 dirs** (24 cross-edges)
- **infrastructure/adapters +37 dirs** (12 cross-edges)
- **infrastructure/adapters +19 dirs** (10 cross-edges)
- **internal/contracts +14 dirs** (6 cross-edges)
- **infrastructure/adapters +6 dirs** (5 cross-edges)
- **domain/rules +24 dirs** (5 cross-edges)
- **infrastructure/adapters +27 dirs** (3 cross-edges)
- **policy-as-code/internal** (3 cross-edges)
- **infra/middleware +41 dirs** (3 cross-edges)
- **kubernetes-workload-provisioning/internal · scanWorkloadRecord** (3 cross-edges)
- **infra/observability +19 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (2 cross-edges)
- **gitops-reconciliation/internal · ConfigurableSecretAdapter** (2 cross-edges)
- **clients/cloudresource +14 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **infra/db +6 dirs** (2 cross-edges)
- **clients/argocd** (1 cross-edges)
- **infra/observability +12 dirs** (1 cross-edges)
- **infrastructure/adapters +10 dirs** (1 cross-edges)
- **. +6 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-540")
explore(operation:"context", task:"understand infrastructure/adapters +12 dirs · RecordError", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
