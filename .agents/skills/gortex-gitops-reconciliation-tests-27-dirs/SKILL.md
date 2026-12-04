---
name: gortex-gitops-reconciliation-tests-27-dirs
description: "Work in the gitops-reconciliation/tests +27 dirs area — 450 symbols across 30 files (57% cohesion)"
---

# gitops-reconciliation/tests +27 dirs

450 symbols | 30 files | 57% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cmd/idp/main.go`
- `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go`
- `src/features/deployment-orchestrator/internal/domain/machines/deployment-orchestrator.machine.go`
- `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go`
- `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go`
- `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go`
- `src/features/deployment-strategies/internal/service/deployment-strategies.service.go`
- `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go`
- `src/features/disaster-recovery/internal/service/disaster-recovery.service.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_live_argocd_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_live_postgres_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/health-checks/internal/api/rest/v1/health-checks.rest.handler.go`
- `src/features/health-checks/internal/contracts/health-checks.types.go`
- `src/features/health-checks/internal/service/health-checks.service.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go`
- `src/features/image-security/tests/image_security_rules_test.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/service-catalog/internal/api/rest/v1/service-catalog.rest.handler.go`
- `src/shared/types/envelope.types.go`
- `src/shared/utils/ingress_meta.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewEncoder, Now |
| `src/cmd/idp/main.go` | deadline, waitForPortOpen, timeout, port |
| `src/features/autoscaling/internal/api/rest/v1/autoscaling.rest.handler.go` | message, status, writeErrorResponse, writeEchoHeaders, w, ... |
| `src/features/deployment-orchestrator/internal/domain/machines/deployment-orchestrator.machine.go` | to, to, candidate, CanTransition, Transition, ... |
| `src/features/deployment-orchestrator/internal/infrastructure/adapters/gate_and_rollout.adapter.go` | req, ctx, RunPostDeployChecks, runID |
| `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go` | ctx, StartDeployment, closure@50, rawReq |
| `src/features/deployment-strategies/internal/domain/workflows/deployment-strategies.workflow.go` | isZeroRPS, err, samples, deadline, ctx, ... |
| `src/features/deployment-strategies/internal/service/deployment-strategies.service.go` | err, err, err, err, err, ... |
| `src/features/disaster-recovery/internal/contracts/disaster-recovery.types.go` | TenantID, PlanID, Scope, RunDrillCommand, Initiator, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.memory.repository.adapter.go` | ctx, UpdateFailbackOp, UpdateFailoverOp, op, ctx, ... |
| `src/features/disaster-recovery/internal/service/disaster-recovery.service.go` | closure@678, cmd, cmd, err, grantRec, ... |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.rest.handler.go` | cfg, start, ctx, signature, r, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.postgres.repository.adapter.go` | db, NewPostgresGitOpsRepositoryAdapter |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | closure@554, ctx, eventType, emitOutboxEvent, record |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_live_argocd_test.go` | err, baseURL, svc, phase, health, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_live_postgres_test.go` | closure@147, seedCmd, concurrency, db, err, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | GetApplicationStatus, appName, ctx, failRevision, NewMockFlakyArgoClient |
| `src/features/health-checks/internal/api/rest/v1/health-checks.rest.handler.go` | HandleSystemHealth, closure@58, r, w |
| `src/features/health-checks/internal/contracts/health-checks.types.go` | Components, Status, SystemHealthReport, Timestamp |
| `src/features/health-checks/internal/service/health-checks.service.go` | res, ctx, closure@27, EvaluateSystemHealth |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | now, allow |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | err, tenantID, err, ctx, RefreshSession, ... |
| `src/features/image-security/internal/infrastructure/adapters/image-security.http.scanner.adapter.go` | elapsed, allowRequest, now |
| `src/features/image-security/tests/image_security_rules_test.go` | cmd, TestEvaluateImageSecurityPolicy_ZeroDayWithValidWaiverPermitted, verdict, verdict, now, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | w, r, closure@686, StreamTerminalSession |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` | subject, IssueToken, closure@53, ctx |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | sessionID, ctx, decision, TrackStreamingSession, emitBreakGlassSIEMAlert, ... |
| `src/features/service-catalog/internal/api/rest/v1/service-catalog.rest.handler.go` | RegisterService, closure@34, code, r, errCode, ... |
| `src/shared/types/envelope.types.go` | CausationID, Success, Message, Data, CorrelationID, ... |
| `src/shared/utils/ingress_meta.go` | CorrelationID, meta, RequestID, IdempotencyKey, CausationID, ... |

## Entry Points

- `src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go::DeploymentOrchestratorService.StartDeployment`

## Connected Communities

- **app/bridges +42 dirs** (35 cross-edges)
- **clients/cloudresource +24 dirs** (31 cross-edges)
- **infrastructure/adapters +16 dirs** (14 cross-edges)
- **rest/v1 +18 dirs** (12 cross-edges)
- **. +4 dirs** (11 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (10 cross-edges)
- **internal/contracts +9 dirs** (7 cross-edges)
- **role-based-access-control/tests +48 dirs** (7 cross-edges)
- **clients/certificates +40 dirs** (7 cross-edges)
- **infrastructure/adapters +41 dirs** (7 cross-edges)
- **infrastructure/adapters +25 dirs** (7 cross-edges)
- **. +12 dirs** (6 cross-edges)
- **clients/gateway +13 dirs** (6 cross-edges)
- **. +7 dirs** (5 cross-edges)
- **domain/rules +26 dirs** (5 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (5 cross-edges)
- **internal/contracts +3 dirs** (5 cross-edges)
- **infrastructure/adapters +15 dirs** (4 cross-edges)
- **rest/v1 +4 dirs · HandleLiveness** (3 cross-edges)
- **domain/rules +5 dirs** (3 cross-edges)
- **infrastructure/adapters +9 dirs** (3 cross-edges)
- **environment-management/tests +10 dirs** (2 cross-edges)
- **app/bridges +30 dirs** (2 cross-edges)
- **clients/kms +16 dirs** (2 cross-edges)
- **features/deployment-strategies +17 dirs** (2 cross-edges)
- **features/gitops-reconciliation · BuildModule** (1 cross-edges)
- **. +1 dirs · portOpen** (1 cross-edges)
- **health-checks/internal** (1 cross-edges)
- **. +1 dirs · TestService_EvaluatePlan_Honour…** (1 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **infrastructure/ports +9 dirs** (1 cross-edges)
- **infrastructure/adapters +24 dirs** (1 cross-edges)
- **. +5 dirs · Read** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-512")
explore(operation:"context", task:"understand gitops-reconciliation/tests +27 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/deployment-orchestrator/internal/service/deployment-orchestrator.service.go::DeploymentOrchestratorService.StartDeployment"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
