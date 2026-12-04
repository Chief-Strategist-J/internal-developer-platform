---
name: gortex-features-deployment-strategies-26-dirs
description: "Work in the features/deployment-strategies +26 dirs area — 320 symbols across 31 files (75% cohesion)"
---

# features/deployment-strategies +26 dirs

320 symbols | 31 files | 75% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/modules.go`
- `src/features/autoscaling/autoscaling.module.go`
- `src/features/cost-allocation/cost-allocation.module.go`
- `src/features/deployment-orchestrator/deployment-orchestrator.module.go`
- `src/features/deployment-strategies/deployment-strategies.module.go`
- `src/features/deployment-strategies/index.go`
- `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.rest.handler.go`
- `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.router.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/disaster-recovery/disaster-recovery.module.go`
- `src/features/environment-management/environment-management.module.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/gitops-reconciliation/gitops-reconciliation.module.go`
- `src/features/health-checks/health-checks.module.go`
- `src/features/identity-integration/identity-integration.module.go`
- `src/features/identity-integration/index.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.postgres.repository.adapter.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go`
- `src/features/platform-regime/platform-regime.module.go`
- `src/features/policy-as-code/policy-as-code.module.go`
- `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.prune-scheduler.lifecycle.go`
- `src/features/self-service-provisioning/self-service-provisioning.module.go`
- `src/features/service-catalog/service-catalog.module.go`
- `src/infra/chassis/chassis.go`
- `src/infra/config/config.go`
- `src/infra/middleware/idempotency.middleware.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Duration |
| `src/app/modules.go` | out, modules, modules, NewRegistry, m, ... |
| `src/features/autoscaling/autoscaling.module.go` | Name, EventHandlers, mux, Lifecycles, Provides, ... |
| `src/features/cost-allocation/cost-allocation.module.go` | catalogBridge, Lifecycles, Routes, RegisterRoutes, CostAllocationModule, ... |
| `src/features/deployment-orchestrator/deployment-orchestrator.module.go` | Routes, DeploymentOrchestratorModule, EventHandlers, Provides, routes, ... |
| `src/features/deployment-strategies/deployment-strategies.module.go` | isProd, RBACMiddleware, resCfg, DRGuard, Config, ... |
| `src/features/deployment-strategies/index.go` | deps, NewModule |
| `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.rest.handler.go` | NewDeploymentStrategiesHandler, svc |
| `src/features/deployment-strategies/internal/api/rest/v1/deployment-strategies.router.go` | rbacM, NewDeploymentStrategiesRouter, idempM, handler |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | db, NewPostgresRepositoryAdapter |
| `src/features/disaster-recovery/disaster-recovery.module.go` | mux, bridge, BridgeProvider, cliHandler, handler, ... |
| `src/features/environment-management/environment-management.module.go` | Provides, Name, svc, router, lifecycles, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | nextReap, maxReap, ValidatePreviewExtension, preview, classTTLMax, ... |
| `src/features/gitops-reconciliation/gitops-reconciliation.module.go` | svc, mux, RegisterRoutes, Provides, Name, ... |
| `src/features/health-checks/health-checks.module.go` | HealthChecksModule, handler, Name, svc, EventHandlers, ... |
| `src/features/identity-integration/identity-integration.module.go` | interval, oidc, Routes, BuildModule, Repo, ... |
| `src/features/identity-integration/index.go` | deps, NewModule |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | svc, NewIdentityHandler |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.router.go` | NewIdentityRouter, rbacM, handler, idempM |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.postgres.repository.adapter.go` | NewPostgresRepositoryAdapter, db |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | gitHost, jwks, SetDownstreamRevoker, SetJWKSAndGitHost, revoker |
| `src/features/kubernetes-workload-provisioning/kubernetes-workload-provisioning.module.go` | mux, Name, svc, handler, Routes, ... |
| `src/features/platform-regime/platform-regime.module.go` | RegisterRoutes, bridge, Lifecycles, Provides, PlatformRegimeModule, ... |
| `src/features/policy-as-code/policy-as-code.module.go` | handler, BridgeProvider, Lifecycles, router, PolicyAsCodeModule, ... |
| `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.prune-scheduler.lifecycle.go` | PruneSchedulerLifecycle, leasePort, ready, done, svc, ... |
| `src/features/self-service-provisioning/self-service-provisioning.module.go` | Routes, Lifecycles, routes, svc, Provides, ... |
| `src/features/service-catalog/service-catalog.module.go` | handler, EventHandlers, svc, mux, router, ... |
| `src/infra/chassis/chassis.go` | publicServer, app, metricsServer, metricsHandler, cfg, ... |
| `src/infra/config/config.go` | ImageSecurity, Database, Identity, AdminBindAddress, port, ... |
| `src/infra/middleware/idempotency.middleware.go` | records, redisClient, mu, IdempotencyMiddleware |
| `src/shared/kernel/kernel.go` | EventHandler, Lifecycle, Handler, EventType, Module |

## Connected Communities

- **app/bridges +29 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +49 dirs** (3 cross-edges)
- **clients/cloudresource +25 dirs** (3 cross-edges)
- **domain/rules +26 dirs** (2 cross-edges)
- **rest/v1 +18 dirs** (2 cross-edges)
- **clients/certificates +40 dirs** (2 cross-edges)
- **features/deployment-strategies · wireControlPlaneAdapters** (2 cross-edges)
- **prometheus/client_golang +2 dirs** (1 cross-edges)
- **infrastructure/adapters +16 dirs** (1 cross-edges)
- **infrastructure/ports +9 dirs** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **infrastructure/adapters +22 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-502")
explore(operation:"context", task:"understand features/deployment-strategies +26 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
