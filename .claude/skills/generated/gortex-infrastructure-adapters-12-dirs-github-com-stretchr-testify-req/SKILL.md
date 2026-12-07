---
name: gortex-infrastructure-adapters-12-dirs-github-com-stretchr-testify-req
description: "Work in the infrastructure/adapters +12 dirs · github.com/stretchr/testify/req… area — 1140 symbols across 22 files (81% cohesion)"
---

# infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…

1140 symbols | 22 files | 81% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/stretchr/testify/require`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/machines/environment-management.machine.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/environment-management/internal/service/environment-management.service.go`
- `src/features/environment-management/tests/environment_management_port_conformance_test.go`
- `src/features/environment-management/tests/environment_management_rules_machine_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/infra/clients/resilience/circuit_breaker.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/infra/clients/resilience/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Date |
| `external-call::dep:github.com/stretchr/testify/require` | github.com/stretchr/testify/require |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Environment |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | AddRegions, TenantRef, TerraformPlanCheckRequest, DriftIntervalSeconds, State, ... |
| `src/features/environment-management/internal/domain/machines/environment-management.machine.go` | allowed, TransitionFlowState, to, to, from, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | req, k, mergeLayer, id, ValidatePromotionSoakAndAttestation, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | f, AdditiveIAMOnly, f, cfg, EnvUID, ... |
| `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go` | BuildAddRegionWorkflowSteps, Name, ID, CompensationStep, mode, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | NewControlPlaneHTTPAdapter, STSBaseURL, BearerToken, disabled, timeout, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | NewID, UUIDGenerator, Now, SystemClock |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | env, ok, c, envs, a, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | regJSON, err, numJSON, idJSON, scanEnvironment, ... |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | ready, driftInterval, Stop, runLoop, svc, ... |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go` | EnvironmentRegistryRepositoryPort, ControlPlanePort, IDGeneratorPort, ClockPort |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | targetEnvUID, ListEnvironments, now, raw, out, ... |
| `src/features/environment-management/internal/service/environment-management.service.go` | now |
| `src/features/environment-management/tests/environment_management_port_conformance_test.go` | TestGCPHTTPProvisioner_LROAndIAMETagRetry, cnt, closure@219, suffix, srv, ... |
| `src/features/environment-management/tests/environment_management_rules_machine_test.go` | repOK, err, err, regSvc, ctx, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | svc, setupSeededRegistry, err, mux, expCnt, ... |
| `src/infra/clients/resilience/circuit_breaker.go` | evaluateStateChange, Allow, State |
| `src/infra/clients/resilience/resilience_test.go` | t, cfg, TestCircuitBreakerLifecycle, cb |
| `src/infra/clients/resilience/types.go` | CircuitState |

## Entry Points

- `src/features/environment-management/tests/environment_management_rules_machine_test.go::TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock`
- `src/features/environment-management/tests/environment_registry_test.go::TestEnvironmentRegistryLifecycleAndInvariants`
- `src/features/environment-management/tests/environment_registry_test.go::TestEnvironmentRegistryHTTPRoutes`

## Connected Communities

- **infra/middleware +41 dirs** (36 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (26 cross-edges)
- **infrastructure/adapters +28 dirs · make** (22 cross-edges)
- **domain/rules +24 dirs** (20 cross-edges)
- **infrastructure/adapters +27 dirs** (17 cross-edges)
- **internal/contracts +44 dirs** (12 cross-edges)
- **infrastructure/adapters +37 dirs** (9 cross-edges)
- **infrastructure/adapters +19 dirs** (9 cross-edges)
- **clients/resilience +17 dirs** (9 cross-edges)
- **internal/contracts +14 dirs** (7 cross-edges)
- **clients/cloudresource +14 dirs** (7 cross-edges)
- **infrastructure/adapters +44 dirs** (7 cross-edges)
- **clients/gateway +16 dirs** (6 cross-edges)
- **infrastructure/adapters +21 dirs** (6 cross-edges)
- **rest/v1 +8 dirs** (5 cross-edges)
- **infra/observability +12 dirs** (5 cross-edges)
- **rest/v1 +11 dirs · HandlerFunc** (4 cross-edges)
- **. +8 dirs · EncodeToString** (4 cross-edges)
- **domain/rules · EvaluateAdoptionAudit** (3 cross-edges)
- **clients/resilience · runAttemptLoop** (3 cross-edges)
- **environment-management/internal · Promotion** (3 cross-edges)
- **internal/service +8 dirs** (3 cross-edges)
- **infrastructure/adapters +13 dirs** (2 cross-edges)
- **clients/resilience +2 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **infra/observability +19 dirs** (2 cross-edges)
- **cmd/idp +16 dirs** (2 cross-edges)
- **infrastructure/lifecycle +11 dirs** (2 cross-edges)
- **environment-management/internal · callControlPlaneTypedJSON** (2 cross-edges)
- **. +6 dirs** (2 cross-edges)
- **infrastructure/adapters · CommitTerraformAndOpenPR** (1 cross-edges)
- **environment-management/internal · AccessRequest** (1 cross-edges)
- **infrastructure/adapters · CreateProject** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **infrastructure/adapters · doGCPTypedJSON** (1 cross-edges)
- **features/environment-management · buildRepositories** (1 cross-edges)
- **infra/middleware +6 dirs** (1 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (1 cross-edges)
- **infrastructure/adapters · ExchangeSTSToken** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-276")
explore(operation:"context", task:"understand infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/environment-management/tests/environment_management_rules_machine_test.go::TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
