---
name: gortex-rest-v1-18-dirs
description: "Work in the rest/v1 +18 dirs area — 321 symbols across 21 files (78% cohesion)"
---

# rest/v1 +18 dirs

321 symbols | 21 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/autoscaling/internal/api/rest/v1/autoscaling.router.go`
- `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.router.go`
- `src/features/deployment-orchestrator/internal/api/rest/v1/deployment-orchestrator.router.go`
- `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.router.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.router.go`
- `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go`
- `src/features/image-security/internal/api/rest/v1/image-security.router.go`
- `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.router.go`
- `src/features/platform-regime/internal/api/rest/v1/platform-regime.router.go`
- `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.router.go`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.router.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go`
- `src/features/service-catalog/internal/api/rest/v1/service-catalog.router.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/shared/errors/application.error.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Redirect, HandlerFunc, NopCloser, http, Error |
| `src/features/autoscaling/internal/api/rest/v1/autoscaling.router.go` | mux, evaluate, KernelRoutes, rbacMiddle, evaluate, ... |
| `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.router.go` | KernelRoutes |
| `src/features/deployment-orchestrator/internal/api/rest/v1/deployment-orchestrator.router.go` | next, KernelRoutes, DeploymentOrchestratorRouter, getByID, rbacMiddle, ... |
| `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.router.go` | closure@48, closure@40, plansHandler, rbacMiddle, DeploymentStrategiesRouter, ... |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | HandleEvidence, closure@358, meta, w, r |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.router.go` | singleFailoverHandler, approveIncidentHandler, singlePlanHandler, evidenceHandler, mux, ... |
| `src/features/environment-management/internal/api/rest/v1/environment-management.router.go` | routes, registryKernelRoutes, KernelRoutes |
| `src/features/gitops-reconciliation/internal/api/rest/v1/gitops-reconciliation.router.go` | secretConfigHandler, RegisterRoutes, mux, closure@56, singleReconcileHandler, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go` | closure@278, providersRead, mapRead, wifWrite, mapWrite, ... |
| `src/features/image-security/internal/api/rest/v1/image-security.router.go` | ImageSecurityRouter, next, vexRead, KernelRoutes, quarantine, ... |
| `src/features/kubernetes-workload-provisioning/internal/api/rest/v1/kubernetes-workload-provisioning.router.go` | wh, mux, workloadHandler, rbacMiddle, handler, ... |
| `src/features/platform-regime/internal/api/rest/v1/platform-regime.router.go` | RegisterRoutes, regimeHandler, activeHandler, mux |
| `src/features/policy-as-code/internal/api/rest/v1/policy-as-code.router.go` | auditScanHandler, reconcileHandler, RegisterRoutes, mux, subresourceHandler, ... |
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.router.go` | closure@235, closure@170, leastPrivPruneHandler, validateHierarchyHandler, closure@87, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go` | RegisterRoutes, postureHandler, closure@72, closure@50, readGuarded, ... |
| `src/features/service-catalog/internal/api/rest/v1/service-catalog.router.go` | mux, closure@24, RegisterRoutes, servicesHandler |
| `src/infra/middleware/idempotency.middleware.go` | statusCode, InFlight, closure@79, next, buf, ... |
| `src/infra/middleware/rbac.middleware.go` | RequirePermission, closure@39, next, action, resource |
| `src/shared/errors/application.error.go` | IsUnauthorizedError, err, appErr |
| `src/shared/kernel/kernel.go` | Handler, Method, Pattern, Route |

## Entry Points

- `src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go::IdentityRouter.RegisterRoutes`
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.router.go::RBACRouter.RegisterRoutes`
- `src/features/image-security/internal/api/rest/v1/image-security.router.go::ImageSecurityRouter.RegisterRoutes`

## Connected Communities

- **app/bridges +42 dirs** (21 cross-edges)
- **internal/contracts +3 dirs** (20 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (13 cross-edges)
- **clients/certificates +40 dirs** (5 cross-edges)
- **. +4 dirs** (5 cross-edges)
- **rest/v1 · handleError · policy-as-code.rest.handler** (5 cross-edges)
- **rest/v1 +2 dirs · writeErrorResponse** (4 cross-edges)
- **app/bridges +30 dirs** (4 cross-edges)
- **infrastructure/adapters +41 dirs** (4 cross-edges)
- **. +9 dirs** (3 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (3 cross-edges)
- **rest/v1 +1 dirs** (3 cross-edges)
- **infrastructure/adapters +16 dirs** (3 cross-edges)
- **rest/v1 · handleError · platform-regime.rest.handler** (2 cross-edges)
- **role-based-access-control/tests +48 dirs** (1 cross-edges)
- **. +2 dirs · set** (1 cross-edges)
- **. +5 dirs · Read** (1 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **environment-management/tests +10 dirs** (1 cross-edges)
- **. +2 dirs · WithAsyncJobAuthContext** (1 cross-edges)
- **internal/contracts +9 dirs** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-462")
explore(operation:"context", task:"understand rest/v1 +18 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go::IdentityRouter.RegisterRoutes"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
