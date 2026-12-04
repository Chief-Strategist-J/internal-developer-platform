---
name: gortex-12-dirs
description: "Work in the . +12 dirs area — 478 symbols across 13 files (71% cohesion)"
---

# . +12 dirs

478 symbols | 13 files | 71% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go`
- `src/infra/observability/tracer.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | errors, As |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | AccessGrantState |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ev, rows, err, ctx, state, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.secret.adapter.go` | err, err, cfg, ctx, ctx, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_secret_test.go` | cfg, adapter, err, err, saved, ... |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | TenantID, CreatedAt, Actor, IncidentTimelineEvent, Metadata, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.postgres.repository.adapter.go` | workloadID, events, PostgresWorkloadRepositoryAdapter, span, events, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_integration_test.go` | db, uniqueSuffix, fetched, err, err, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | Namespace, UpdatedAt, Justification, PublicID, CorrelationID, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.postgres.repository.adapter.go` | tenantID, rowsAffected, db, err, span, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | streamingSessionCloser, Close, cancel |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go` | closure@120, ctx, RunSweeper |
| `src/infra/observability/tracer.go` | attrs, Tracer, appErr, StartSpan, tracer, ... |

## Entry Points

- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go::PostgresProvisioningGovernanceAdapter.RunSweeper`

## Connected Communities

- **app/bridges +42 dirs** (46 cross-edges)
- **clients/certificates +40 dirs** (38 cross-edges)
- **domain/rules +26 dirs** (10 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (10 cross-edges)
- **infrastructure/adapters +41 dirs** (9 cross-edges)
- **clients/kms +16 dirs** (8 cross-edges)
- **infrastructure/adapters +7 dirs** (5 cross-edges)
- **role-based-access-control/tests +48 dirs** (5 cross-edges)
- **app/bridges +30 dirs** (4 cross-edges)
- **infrastructure/adapters +25 dirs** (3 cross-edges)
- **kubernetes-workload-provisioning/internal** (3 cross-edges)
- **clients/cloudresource +24 dirs** (2 cross-edges)
- **infrastructure/adapters +16 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **infrastructure/adapters +24 dirs** (1 cross-edges)
- **features/gitops-reconciliation · SecretBackendConfig** (1 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-476")
explore(operation:"context", task:"understand . +12 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.governance.adapter.go::PostgresProvisioningGovernanceAdapter.RunSweeper"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
