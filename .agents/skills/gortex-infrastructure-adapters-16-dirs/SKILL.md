---
name: gortex-infrastructure-adapters-16-dirs
description: "Work in the infrastructure/adapters +16 dirs area — 547 symbols across 27 files (72% cohesion)"
---

# infrastructure/adapters +16 dirs

547 symbols | 27 files | 72% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/identity-integration/identity-integration.module.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go`
- `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go`
- `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go`
- `src/infra/chassis/chassis.go`
- `src/infra/chassis/chassis_test.go`
- `src/infra/chassis/spec.go`
- `src/infra/observability/instrument/launch.go`
- `src/infra/observability/logger.go`
- `src/infra/observability/middleware.go`
- `src/infra/observability/observability_test.go`
- `src/infra/observability/tracer.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | recover, Stack, StatusText, NotifyContext, TempDir, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | OutboxEventType |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | appName, revision, ctx, appName, syncPhase, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go` | MarkPublished, eventID, ctx, closure@115, ctx, ... |
| `src/features/gitops-reconciliation/internal/infrastructure/lifecycle/gitops-reconciliation.outbox-relay.lifecycle.go` | ctx, relayOnce, closure@89, err |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | relaySingleOutboxEvent, logger, eventCtx, closure@620, ev, ... |
| `src/features/identity-integration/identity-integration.module.go` | ready, closure@152, Ready, Name, interval, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | ctx, jti, snapshotAge, conn, VerifyTokenIssuanceAccess, ... |
| `src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go` | err, closure@144, closure@34, mapProvisionError, ReconcileLedger, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.schema.go` | err, traceparent, err, msg, spec, ... |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | LedgerReconciliationReport, ResourceManifestResult, WorkloadIdentitySpec, ClusterRecord, ClusterPostureReport, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | NormalizeResourceName, raw |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.cnrm.cloudresource.adapter.go` | closure@30, spec, client, ctx, ProvisionWorkloadIdentity, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.gke.cluster.adapter.go` | clusterID, ValidatePosture, closure@58, closure@44, clusterID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.governance.adapter.go` | IsDNSInCooldown, dnsName, ctx, closure@79 |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.ledger.adapter.go` | errMsg, closure@73, ctx, attempt, intentID, ... |
| `src/features/self-service-provisioning/internal/infrastructure/lifecycle/self-service-provisioning.sweeper.lifecycle.go` | ctx, err, runCycleWithLease, logger, closure@112, ... |
| `src/features/self-service-provisioning/internal/infrastructure/ports/self-service-provisioning.clients.port.go` | CloudResourceProvisionerPort, ClusterProvisionerPort |
| `src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go` | ctx, clusterPort, recordIntentBeforeEffect, ok, approvalPort, ... |
| `src/infra/chassis/chassis.go` | hasError, closure@245, env, args, cfg, ... |
| `src/infra/chassis/chassis_test.go` | t, logger, t, args, TestChassisPreflightInvalidFlag, ... |
| `src/infra/chassis/spec.go` | Needs, ExecuteCommand, StartBackgroundWorkers, Identity, ServiceSpec, ... |
| `src/infra/observability/instrument/launch.go` | fields, ctx, closure@26, template, Log, ... |
| `src/infra/observability/logger.go` | fields, ctx, WithTenantID, emit, Int64, ... |
| `src/infra/observability/middleware.go` | IngressTelemetryMiddleware, closure@31, next |
| `src/infra/observability/observability_test.go` | traceID, buf, TestStructuredLoggingFormat, shutdown, rec, ... |
| `src/infra/observability/tracer.go` | StartServerSpan, spanName, fn, span, attrs, ... |

## Entry Points

- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go::PostgresOutboxAdapter.FetchUnpublished`
- `src/features/identity-integration/identity-integration.module.go::directoryReconciliationLifecycle.Start`

## Connected Communities

- **app/bridges +42 dirs** (70 cross-edges)
- **role-based-access-control/tests +48 dirs** (21 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (19 cross-edges)
- **infrastructure/adapters +41 dirs** (14 cross-edges)
- **internal/contracts +9 dirs** (12 cross-edges)
- **infrastructure/adapters +9 dirs** (11 cross-edges)
- **. +12 dirs** (11 cross-edges)
- **infrastructure/adapters +15 dirs** (10 cross-edges)
- **infrastructure/adapters +25 dirs** (10 cross-edges)
- **features/deployment-strategies +17 dirs** (7 cross-edges)
- **clients/certificates +40 dirs** (7 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (7 cross-edges)
- **. +4 dirs** (6 cross-edges)
- **app/bridges +30 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (4 cross-edges)
- **features/role-based-access-control · TestRBACEdgeCases01_02_07_08_10** (4 cross-edges)
- **domain/rules +26 dirs** (4 cross-edges)
- **rest/v1 +4 dirs · HandleLiveness** (3 cross-edges)
- **domain/rules +5 dirs** (3 cross-edges)
- **clients/cloudresource +24 dirs** (3 cross-edges)
- **infra/config +7 dirs** (2 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (2 cross-edges)
- **internal/service +1 dirs** (2 cross-edges)
- **clients/resilience +12 dirs** (2 cross-edges)
- **. +2 dirs · set** (2 cross-edges)
- **rest/v1 +18 dirs** (2 cross-edges)
- **. +5 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **internal/contracts · DecodeReconcileLedgerRequest** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **clients/gateway +13 dirs** (1 cross-edges)
- **. +2 dirs · WithAsyncJobAuthContext** (1 cross-edges)
- **. +1 dirs · TestService_EvaluatePlan_Honour…** (1 cross-edges)
- **internal/service · EvaluateWithSidecarPDP** (1 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (1 cross-edges)
- **clients/argocd +1 dirs** (1 cross-edges)
- **. +2 dirs · doRequest** (1 cross-edges)
- **infrastructure/adapters +24 dirs** (1 cross-edges)
- **. +5 dirs · Read** (1 cross-edges)
- **. +1 dirs · GitOpsOutboxRelayLifecycle** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **features/role-based-access-control · ValidateRoleHierarchyDAG** (1 cross-edges)
- **clients/kms +16 dirs** (1 cross-edges)
- **features/role-based-access-control · EvaluateAuthorization** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-472")
explore(operation:"context", task:"understand infrastructure/adapters +16 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.outbox.adapter.go::PostgresOutboxAdapter.FetchUnpublished"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
