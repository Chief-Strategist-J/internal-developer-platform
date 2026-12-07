---
name: gortex-infra-observability-19-dirs
description: "Work in the infra/observability +19 dirs area — 690 symbols across 29 files (75% cohesion)"
---

# infra/observability +19 dirs

690 symbols | 29 files | 75% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.opentelemetry.io/otel/sdk/resource`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/identity-integration.module.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/infra/chassis/chassis.go`
- `src/infra/chassis/chassis_test.go`
- `src/infra/chassis/spec.go`
- `src/infra/config/config.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/observability/instrument/launch.go`
- `src/infra/observability/logger.go`
- `src/infra/observability/middleware.go`
- `src/infra/observability/observability_test.go`
- `src/infra/observability/tracer.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Sprint, StatusText, TempDir, recover |
| `external-call::dep:go.opentelemetry.io/otel/sdk/resource` | go.opentelemetry.io/otel/sdk/resource |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | OutboxEventType |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | revision, appName, prune, TriggerSync, closure@37, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | events, ev, err, ctx, limit, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go` | err, relayOnce, ctx, closure@90 |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | closure@617, publishFn, ctx, publishOutboxEvent, ev, ... |
| `src/features/identity-integration/identity-integration.module.go` | svc, spanErr, interval, directoryReconciliationLifecycle, closure@179, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | level, msg, label, level, logHandlerEnvelopeError, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | isTenantDelegation, closure@853, logPath, ctx, EvaluateSplitBrain, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | w, w, ProvisionCluster, w, r, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go` | dec, spec, T, body, err, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ReservationSpec, ActiveWorkloadIDs, Attempt, IntentID, ResourceManifestResult, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | ProvisionWorkloadIdentity, closure@45, closure@30, ReconcileLedger, activeWorkloadIDs, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | clusterID, GetCluster, closure@44, ctx, ProvisionCluster, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | it, queryIntentRows, logger, PostgresProvisioningLedgerAdapter, ctx, ... |
| `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go` | ctx, ticker, ready, ctx, SelfServiceSweeperLifecycle, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ClusterProvisionerPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | pin, logger, err, attempt, cause, ... |
| `src/infra/chassis/chassis.go` | spec, adminMux, err, S, logger, ... |
| `src/infra/chassis/chassis_test.go` | spec, closure@48, t, t, code, ... |
| `src/infra/chassis/spec.go` | Needs, Logger, DependsOn, RegisterApiRoutes, BuildServices, ... |
| `src/infra/config/config.go` | Observability, ImageSecurity, Server, Database, EnvironmentManagement, ... |
| `src/infra/middleware/http_chain.middleware.go` | Recover, next, closure@187, recoverMiddleware, next |
| `src/infra/observability/instrument/launch.go` | level, Log, logger, fields, ctx, ... |
| `src/infra/observability/logger.go` | WithTenantID, String, key, payload, Level, ... |
| `src/infra/observability/middleware.go` | status, code, statusCode, ResponseWriter, logFields, ... |
| `src/infra/observability/observability_test.go` | closure@56, TestTelemetryMiddlewareTraceContextPropagation, buf, closure@52, ctx, ... |
| `src/infra/observability/tracer.go` | CurrentSpan, buildTracerResource, serviceName, err, res, ... |

## Connected Communities

- **infrastructure/adapters +44 dirs** (53 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (20 cross-edges)
- **infrastructure/adapters +19 dirs** (16 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (14 cross-edges)
- **infra/middleware +41 dirs** (12 cross-edges)
- **infrastructure/adapters +10 dirs** (11 cross-edges)
- **infrastructure/adapters +37 dirs** (11 cross-edges)
- **infrastructure/adapters +21 dirs** (10 cross-edges)
- **infrastructure/adapters +27 dirs** (8 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (7 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (5 cross-edges)
- **infrastructure/adapters +28 dirs · make** (5 cross-edges)
- **clients/cloudresource +14 dirs** (5 cross-edges)
- **features/role-based-access-control · TestRBACEdgeCases01_02_07_08_10** (4 cross-edges)
- **infra/observability +12 dirs** (4 cross-edges)
- **domain/rules +24 dirs** (4 cross-edges)
- **cmd/idp +16 dirs** (4 cross-edges)
- **infrastructure/lifecycle +11 dirs** (4 cross-edges)
- **rest/v1 +8 dirs** (4 cross-edges)
- **. +7 dirs** (3 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (3 cross-edges)
- **role-based-access-control/tests +10 dirs** (3 cross-edges)
- **rest/v1 +3 dirs · handleError** (3 cross-edges)
- **internal/service +8 dirs** (2 cross-edges)
- **clients/resilience +17 dirs** (2 cross-edges)
- **internal/service +1 dirs** (2 cross-edges)
- **internal/contracts +44 dirs** (2 cross-edges)
- **prometheus/client_golang +2 dirs** (2 cross-edges)
- **. +8 dirs · EncodeToString** (2 cross-edges)
- **infra/chassis +1 dirs** (1 cross-edges)
- **clients/gateway +16 dirs** (1 cross-edges)
- **infrastructure/adapters +28 dirs · int** (1 cross-edges)
- **features/role-based-access-control · TestRBACRoleHierarchyDAGAndEdge…** (1 cross-edges)
- **. +10 dirs** (1 cross-edges)
- **internal/contracts +14 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **. +6 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-537")
explore(operation:"context", task:"understand infra/observability +19 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
