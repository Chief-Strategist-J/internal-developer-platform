---
name: gortex-gitops-reconciliation-tests-17-dirs
description: "Work in the gitops-reconciliation/tests +17 dirs area — 434 symbols across 29 files (75% cohesion)"
---

# gitops-reconciliation/tests +17 dirs

434 symbols | 29 files | 75% cohesion

## When to Use

Use this skill when working on files in:
- `external-call::dep:go.opentelemetry.io/otel`
- `external-call::dep:go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp`
- `external-call::dep:go.opentelemetry.io/otel/propagation`
- `external-call::dep:go.opentelemetry.io/otel/sdk/resource`
- `external-call::dep:go.opentelemetry.io/otel/sdk/trace`
- `external-call::dep:go.opentelemetry.io/otel/sdk/trace/tracetest`
- `src/features/autoscaling/tests/autoscaling_trace_test.go`
- `src/features/cost-allocation/tests/cost-allocation_trace_test.go`
- `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go`
- `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go`
- `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go`
- `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go`
- `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_fleet_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_integration_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go`
- `src/features/gitops-reconciliation/tests/gitops_reconciliation_task_lease_test.go`
- `src/features/identity-integration/tests/identity_integration_golden_spans_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/infra/observability/instrument/instrument_test.go`
- `src/infra/observability/instrument/span.go`
- `src/infra/observability/observability_test.go`
- `src/infra/observability/tracer.go`
- `src/shared/types/envelope.types.go`

## Key Files

| File | Symbols |
|------|---------|
| `external-call::dep:go.opentelemetry.io/otel` | go.opentelemetry.io/otel |
| `external-call::dep:go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp` | go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp |
| `external-call::dep:go.opentelemetry.io/otel/propagation` | go.opentelemetry.io/otel/propagation |
| `external-call::dep:go.opentelemetry.io/otel/sdk/resource` | go.opentelemetry.io/otel/sdk/resource |
| `external-call::dep:go.opentelemetry.io/otel/sdk/trace` | go.opentelemetry.io/otel/sdk/trace |
| `external-call::dep:go.opentelemetry.io/otel/sdk/trace/tracetest` | go.opentelemetry.io/otel/sdk/trace/tracetest |
| `src/features/autoscaling/tests/autoscaling_trace_test.go` | previous, closure@32, setupTracing, exporter, t, ... |
| `src/features/cost-allocation/tests/cost-allocation_trace_test.go` | exporter, provider, closure@30, t, setupTracing, ... |
| `src/features/gitops-reconciliation/internal/contracts/gitops-reconciliation.types.go` | ServiceID, AllowedSigningKey, IdempotencyKey, WindowAllowsManual, TaskLeaseRequired, ... |
| `src/features/gitops-reconciliation/internal/domain/rules/gitops-reconciliation.rules.go` | EvaluateFleetRingHealth, syncErr, CanInitiateSync, r, health, ... |
| `src/features/gitops-reconciliation/internal/domain/workflows/gitops-reconciliation.workflow.go` | DetermineFinalHealth, hasFailures |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.argocd.adapter.go` | authToken, NewArgoCDClientAdapter, serverURL |
| `src/features/gitops-reconciliation/internal/infrastructure/adapters/gitops-reconciliation.memory.repository.adapter.go` | NewMemoryGitOpsRepositoryAdapter |
| `src/features/gitops-reconciliation/internal/service/gitops-reconciliation.service.go` | checkIdempotencyReplay, restoreRevision, record, closure@669, ctx, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_e2e_test.go` | argo, closure@54, store, prevProp, router, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_fleet_test.go` | svc, t, cmd, err, res, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_integration_test.go` | resCfg, argoCfg, TestGitOpsReconciliationWithLiveArgoCDClient, replay, cmd, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_outbox_test.go` | name, outbox, t, err, closure@113, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rollback_test.go` | err, store, t, TestStatefulGitOpsRollbackOnDeploymentFailure, corruptCmd, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_rules_test.go` | TestCanInitiateSync, t |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_scenario_test.go` | t, second, first, TestGitOpsReconciliationAdversarialIdempotentReplay, svc, ... |
| `src/features/gitops-reconciliation/tests/gitops_reconciliation_task_lease_test.go` | t, err, argo, err, store, ... |
| `src/features/identity-integration/tests/identity_integration_golden_spans_test.go` | t, closure@35, setupIdentitySpanRecorder, tp, sr |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | err, svc, svc, verifier, closure@48, ... |
| `src/infra/observability/instrument/instrument_test.go` | tp, t, setupInstrumentTestTracer, sr, closure@30 |
| `src/infra/observability/instrument/span.go` | header, ctx, InjectHTTPHeaders |
| `src/infra/observability/observability_test.go` | t, TestRecordError_ServerErrorIsClassifiedAsServer, kv, tp, key, ... |
| `src/infra/observability/tracer.go` | otlpEndpoint, res, err, serviceName, shutdown, ... |
| `src/shared/types/envelope.types.go` | TraceContext, ParentSpanID, TraceID, SpanID |

## Connected Communities

- **role-based-access-control/tests +48 dirs** (28 cross-edges)
- **app/bridges +42 dirs** (22 cross-edges)
- **infrastructure/adapters +25 dirs** (21 cross-edges)
- **infrastructure/adapters +9 dirs** (7 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (7 cross-edges)
- **clients/kms +16 dirs** (6 cross-edges)
- **app/bridges +30 dirs** (5 cross-edges)
- **clients/certificates +40 dirs** (5 cross-edges)
- **infrastructure/adapters +41 dirs** (4 cross-edges)
- **features/gitops-reconciliation · TestTransitionSyncStateValidFlow** (4 cross-edges)
- **infrastructure/adapters +16 dirs** (3 cross-edges)
- **internal/contracts +9 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (2 cross-edges)
- **. +12 dirs** (2 cross-edges)
- **app/bridges +18 dirs** (2 cross-edges)
- **domain/rules +26 dirs** (2 cross-edges)
- **features/gitops-reconciliation · BuildModule** (2 cross-edges)
- **. +4 dirs** (2 cross-edges)
- **rest/v1 +18 dirs** (2 cross-edges)
- **clients/cloudresource +24 dirs** (1 cross-edges)
- **features/gitops-reconciliation · EvaluateSyncWindow** (1 cross-edges)
- **domain/rules +5 dirs** (1 cross-edges)
- **features/gitops-reconciliation · EvaluateSecretInGitOpsPath** (1 cross-edges)
- **features/gitops-reconciliation · SecretBackendConfig** (1 cross-edges)
- **infrastructure/adapters +15 dirs** (1 cross-edges)
- **. +2 dirs · TestPrometheusAdapter_FailureIn…** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-411")
explore(operation:"context", task:"understand gitops-reconciliation/tests +17 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
