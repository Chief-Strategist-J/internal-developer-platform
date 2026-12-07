---
name: gortex-infrastructure-adapters-19-dirs
description: "Work in the infrastructure/adapters +19 dirs area — 644 symbols across 26 files (67% cohesion)"
---

# infrastructure/adapters +19 dirs

644 symbols | 26 files | 67% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cmd/idp/main.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-decommission.workflow.go`
- `src/features/policy-as-code/internal/service/policy-as-code.service.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.router.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.postgres.repository.adapter.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/infra/observability/tracer.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Now |
| `src/cmd/idp/main.go` | deadline, timeout, port, waitForPortOpen |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | pollInterval, pollInterval, workloadID, exec, s, ... |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | buildNewExecution, input, ctx, err, CreatePlan, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | PlanName, OverallStatus, PlanID, TargetRPOSeconds, PlanID, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | UpdateFailoverOp, op, op, ctx, ctx, ... |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | tenantID, probePort, closure@139, DisasterRecoveryService, result, ... |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | closure@532, record, eventType, emitOutboxEvent, ctx |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | DecommissionExecutionStep |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-decommission.workflow.go` | err, closure@31, cmd, ctx, executed, ... |
| `src/features/policy-as-code/internal/service/policy-as-code.service.go` | w, err, workloads, all, input, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | r, token, w, PruneLeastPrivilege, closure@216, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.router.go` | jitGrantDispatch, closure@85, closure@66, bindingDispatch |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go` | SubjectID, UnbindUserRoleRequest, TenantID, req, Roles, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | TenantID, Subject, ID, ExpiresAt, GroupMemberships, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | event, EnqueueAuditEvent, ctx, closure@168 |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` | subject, expTime, issuer, buildJWTClaims, expTime |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | ctx, mu, ctx, ctx, subjectID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | tx, execSaveGrant, childRole, parentRole, withFeatureTx, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | UnitOfWorkPort, UserBindingRepositoryPort, RoleDefinitionRepositoryPort, AccessGrantRepositoryPort, ExclusiveClaimPort |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | sessionID, emitBreakGlassSIEMAlert, decision, dispatchLifecycleAudit, req, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go` | now, i, req, res, b, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | now, closure@108, tests, tc, t, ... |
| `src/features/service-catalog/internal/infrastructure/adapters/service-catalog.postgres.repository.adapter.go` | RegisterService, service, ctx, closure@53 |
| `src/infra/middleware/rbac.middleware.go` | GetSubjectFromContext, ok, sub, val, ctx |
| `src/infra/observability/tracer.go` | err, fn, attrs, ctx, ctx, ... |

## Connected Communities

- **internal/contracts +44 dirs** (24 cross-edges)
- **infrastructure/adapters +44 dirs** (16 cross-edges)
- **clients/cloudresource +14 dirs** (15 cross-edges)
- **infra/observability +19 dirs** (14 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (13 cross-edges)
- **infrastructure/adapters +21 dirs** (10 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (9 cross-edges)
- **domain/rules +24 dirs** (9 cross-edges)
- **infrastructure/adapters +37 dirs** (7 cross-edges)
- **rest/v1 +8 dirs** (5 cross-edges)
- **. +7 dirs** (4 cross-edges)
- **infrastructure/adapters +28 dirs · make** (4 cross-edges)
- **infrastructure/adapters +10 dirs** (4 cross-edges)
- **internal/contracts +14 dirs** (3 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (3 cross-edges)
- **app/bridges +19 dirs** (3 cross-edges)
- **infrastructure/adapters +6 dirs** (3 cross-edges)
- **features/role-based-access-control · EvaluateAuthorization** (2 cross-edges)
- **rest/v1 +1 dirs** (2 cross-edges)
- **cmd/idp +6 dirs** (2 cross-edges)
- **infra/middleware +41 dirs** (2 cross-edges)
- **infra/middleware +4 dirs** (2 cross-edges)
- **role-based-access-control/tests +10 dirs** (1 cross-edges)
- **internal/service +8 dirs** (1 cross-edges)
- **infrastructure/lifecycle +11 dirs** (1 cross-edges)
- **rest/v1 +3 dirs · handleError** (1 cross-edges)
- **clients/gateway +16 dirs** (1 cross-edges)
- **features/role-based-access-control · bfsHierarchyPermissions** (1 cross-edges)
- **disaster-recovery/internal · runCoreReadinessProbes** (1 cross-edges)
- **rest/v1 +4 dirs** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **infrastructure/adapters +28 dirs · int** (1 cross-edges)
- **clients/resilience +17 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-432")
explore(operation:"context", task:"understand infrastructure/adapters +19 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
