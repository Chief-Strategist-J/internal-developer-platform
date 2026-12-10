---
name: gortex-infra-observability-27-dirs
description: "Work in the infra/observability +27 dirs area — 791 symbols across 39 files (73% cohesion)"
---

# infra/observability +27 dirs

791 symbols | 39 files | 73% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.opentelemetry.io/otel/sdk/resource`
- `src/cmd/idp/tunnel_adapter.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.types.go`
- `src/features/automated-rollback/internal/infrastructure/lifecycle/automated-rollback.outbox-relay.lifecycle.go`
- `src/features/automated-rollback/internal/infrastructure/lifecycle/automated-rollback.quarantine-reaper.lifecycle.go`
- `src/features/automated-rollback/internal/service/automated-rollback.service.go`
- `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/identity-integration.module.go`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/infrastructure-as-code/internal/infrastructure/lifecycle/infrastructure-as-code.outbox-relay.lifecycle.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go`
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
| `` | TempDir, Sprint |
| `external-call::dep:go.opentelemetry.io/otel/sdk/resource` | go.opentelemetry.io/otel/sdk/resource |
| `src/cmd/idp/tunnel_adapter.go` | fields, fields, exportEvent, ev, ctx |
| `src/features/automated-rollback/internal/contracts/automated-rollback.types.go` | StepName |
| `src/features/automated-rollback/internal/infrastructure/lifecycle/automated-rollback.outbox-relay.lifecycle.go` | err, ctx, closure@79, RunOnce |
| `src/features/automated-rollback/internal/infrastructure/lifecycle/automated-rollback.quarantine-reaper.lifecycle.go` | ctx, err, cancel, tickCtx, closure@96, ... |
| `src/features/automated-rollback/internal/service/automated-rollback.service.go` | closure@459, closure@462, closure@696, closure@465, stepHandlers, ... |
| `src/features/automated-rollback/internal/service/automated-rollback.settings.service.go` | relayOne, fErr, parked, ctx, rec, ... |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | teardownOrphanNamespace, ctx, nsName, closure@188, err, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | OutboxEventType |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | ctx, revision, closure@37, prune, dryRun, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | events, rows, limit, err, err, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go` | ctx, closure@90, relayOnce, err |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | publishFn, relayOutboxBatch, ev, ctx, closure@564, ... |
| `src/features/identity-integration/identity-integration.module.go` | loopCtx, ready, spanErr, ticker, Name, ... |
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | logHandlerEnvelopeError, label, r, level, status, ... |
| `src/features/infrastructure-as-code/internal/infrastructure/lifecycle/infrastructure-as-code.outbox-relay.lifecycle.go` | err, relayOnce, cancel, tick, ctx |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | closure@471, req, jti, authHeader, ctx, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | GetCluster, r, w, closure@33, mapProvisionError, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go` | spec, dec, DecodeWorkloadIdentitySpec, body, err, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | ClusterRecord, RawName, WorkloadIdentitySpec, ResourceKind, LedgerReconciliationReport, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | NormalizeResourceName, raw |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | closure@30, ctx, ReconcileLedger, ProvisionWorkloadIdentity, activeWorkloadIDs, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | clusterID, closure@58, GetCluster, ValidatePosture, spec, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | ctx, ctx, err, items, closure@34, ... |
| `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go` | svc, redisClient, interval, err, ticker, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | ClusterProvisionerPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | resID, plan, err, reserveBeforeEffect, releaseReservation, ... |
| `src/features/service-templates/internal/infrastructure/adapters/service-templates.merge3.adapter.go` | errMsg, exitErr, classifyGitMergeErr, out, err, ... |
| `src/infra/chassis/chassis.go` | ctx, logger, adminWrapped, code, composedApp, ... |
| `src/infra/chassis/chassis_test.go` | closure@37, t, closure@54, TestChassisConfigureInvalidPath, code, ... |
| `src/infra/chassis/spec.go` | ServiceSpec, RegisterApiRoutes, Needs, Identity, DependsOn, ... |
| `src/infra/config/config.go` | GCP, Environment, Rollback, AdminBindAddress, IaC, ... |
| `src/infra/middleware/http_chain.middleware.go` | Recover, next, next, closure@187, recoverMiddleware |
| `src/infra/observability/instrument/launch.go` | Log, template, fields, ctx, level, ... |
| `src/infra/observability/logger.go` | service, level, fields, level, entry, ... |
| `src/infra/observability/middleware.go` | ResponseWriter, r, closure@42, WriteHeader, status, ... |
| `src/infra/observability/observability_test.go` | handler, t, rec, TestTelemetryMiddlewareTraceContextPropagation, logger, ... |
| `src/infra/observability/tracer.go` | CurrentSpan, err, res, serviceName, spanName, ... |

## Connected Communities

- **infrastructure/adapters +41 dirs** (49 cross-edges)
- **rest/v1 +14 dirs** (17 cross-edges)
- **rest/v1 +8 dirs** (16 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (15 cross-edges)
- **infrastructure/adapters +68 dirs** (14 cross-edges)
- **app/bridges +46 dirs** (13 cross-edges)
- **environment-management/tests +28 dirs** (13 cross-edges)
- **infra/middleware +32 dirs** (12 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (11 cross-edges)
- **internal/contracts +23 dirs** (10 cross-edges)
- **infrastructure/adapters +26 dirs** (9 cross-edges)
- **infrastructure/adapters +7 dirs** (6 cross-edges)
- **automated-rollback/tests +8 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (6 cross-edges)
- **infrastructure/adapters +39 dirs** (6 cross-edges)
- **cmd/idp +6 dirs** (5 cross-edges)
- **automated-rollback/tests +38 dirs** (5 cross-edges)
- **infrastructure/adapters +23 dirs** (5 cross-edges)
- **. +9 dirs** (4 cross-edges)
- **infrastructure/adapters +59 dirs** (4 cross-edges)
- **cmd/idp +14 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (4 cross-edges)
- **role-based-access-control/tests +12 dirs** (4 cross-edges)
- **features/role-based-access-control · TestRBACEdgeCases01_02_07_08_10** (4 cross-edges)
- **internal/contracts +8 dirs** (3 cross-edges)
- **infrastructure/adapters +8 dirs** (3 cross-edges)
- **infrastructure/lifecycle +9 dirs** (3 cross-edges)
- **rest/v1 +2 dirs · failHandler** (3 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **infra/observability +2 dirs** (2 cross-edges)
- **infrastructure/adapters +1 dirs · ClientSpan** (2 cross-edges)
- **internal/contracts +15 dirs** (2 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (2 cross-edges)
- **. +6 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (1 cross-edges)
- **features/role-based-access-control · TestRBACRoleHierarchyDAGAndEdge…** (1 cross-edges)
- **internal/service +11 dirs** (1 cross-edges)
- **features/automated-rollback · RollbackPolicyConfig** (1 cross-edges)
- **. +6 dirs · Getenv** (1 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (1 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (1 cross-edges)
- **infra/chassis +1 dirs** (1 cross-edges)
- **infrastructure/adapters +33 dirs** (1 cross-edges)
- **infra/db +7 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-711")
explore(operation:"context", task:"understand infra/observability +27 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
