---
name: gortex-rest-v1-14-dirs
description: "Work in the rest/v1 +14 dirs area — 612 symbols across 18 files (76% cohesion)"
---

# rest/v1 +14 dirs

612 symbols | 18 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/disaster-recovery/tests/disaster_recovery_test.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-decommission.workflow.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/infra/middleware/ingress_meta.go`
- `src/infra/observability/tracer.go`
- `src/shared/utils/ingress_meta.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | TrimSuffix |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | ctx, err, err, ctx, getDrillRun, ... |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go` | routeTpl, next, NewDisasterRecoveryRouter, mux, handler, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.schema.go` | cmd, tenantID, ValidateTenantID |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | PlanID, BackupID, ApproveIncidentCommand, PublicID, DrillRunRecord, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | ctx, planName, route, exists, GetRoutingPolicy |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | Secret, ProbeAllPlansOnce, err, ServiceDeps, closure@601, ... |
| `src/features/disaster-recovery/tests/disaster_recovery_test.go` | errRestore, err, err, failbackFailCmd, completedOp, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | meta |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | DecommissionExecutionStep |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-decommission.workflow.go` | closure@31, err, ctx, cmd, executed, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | r, closure@655, StreamTerminalSession, closure@274, w, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | closure@168, ctx, event, EnqueueAuditEvent |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | revokedSubs, mu, closure@80, revokedJTIs, ctx, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | RevocationStorePort |
| `src/infra/middleware/ingress_meta.go` | names, r, ExtractIngressMetadata, name, reqID, ... |
| `src/infra/observability/tracer.go` | WithSpan, ctx, attrs, spanName, fn, ... |
| `src/shared/utils/ingress_meta.go` | IdempotencyKey, TenantID, AuditActorID, Page, UserID, ... |

## Connected Communities

- **gitops-reconciliation/tests +15 dirs** (10 cross-edges)
- **infrastructure/adapters +59 dirs** (9 cross-edges)
- **infrastructure/adapters +23 dirs** (9 cross-edges)
- **rest/v1 +2 dirs · completeRequest** (8 cross-edges)
- **rest/v1 +1 dirs** (7 cross-edges)
- **cmd/idp +14 dirs** (6 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (6 cross-edges)
- **rest/v1 +5 dirs · writeDomainError** (5 cross-edges)
- **google +9 dirs** (5 cross-edges)
- **rest/v1 +8 dirs** (5 cross-edges)
- **infrastructure/adapters +8 dirs** (5 cross-edges)
- **infra/observability +27 dirs** (4 cross-edges)
- **automated-rollback/tests +38 dirs** (3 cross-edges)
- **internal/contracts +15 dirs** (3 cross-edges)
- **infrastructure/adapters +39 dirs** (3 cross-edges)
- **environment-management/tests +28 dirs** (3 cross-edges)
- **infrastructure/adapters +41 dirs** (3 cross-edges)
- **features/disaster-recovery · TestDRStateMachineTransitions** (2 cross-edges)
- **infra/middleware +5 dirs** (2 cross-edges)
- **infra/middleware +1 dirs · TestPagination_SignedCursor_And…** (2 cross-edges)
- **infrastructure/adapters +7 dirs** (2 cross-edges)
- **infrastructure/adapters +68 dirs** (2 cross-edges)
- **disaster-recovery/internal · DRFailoverOperationRecord** (1 cross-edges)
- **infra/db +7 dirs** (1 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (1 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **internal/service · buildNewDRPlan** (1 cross-edges)
- **rest/v1 +2 dirs · failHandler** (1 cross-edges)
- **app/bridges +46 dirs** (1 cross-edges)
- **internal/contracts +8 dirs** (1 cross-edges)
- **disaster-recovery/internal · runCoreReadinessProbes** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-314")
explore(operation:"context", task:"understand rest/v1 +14 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
