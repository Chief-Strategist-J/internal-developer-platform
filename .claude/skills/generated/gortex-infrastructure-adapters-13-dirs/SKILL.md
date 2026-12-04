---
name: gortex-infrastructure-adapters-13-dirs
description: "Work in the infrastructure/adapters +13 dirs area — 892 symbols across 21 files (81% cohesion)"
---

# infrastructure/adapters +13 dirs

892 symbols | 21 files | 81% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/stretchr/testify/require`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/machines/environment-management.machine.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/environment-management/tests/environment_management_port_conformance_test.go`
- `src/features/environment-management/tests/environment_management_rules_machine_test.go`
- `src/features/environment-management/tests/environment_registry_test.go`
- `src/infra/clients/resilience/circuit_breaker.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/infra/clients/resilience/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | slices, Contains |
| `external-call::dep:github.com/stretchr/testify/require` | github.com/stretchr/testify/require |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | Environment |
| `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go` | svc |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | Approver, PerimeterID, PromoSoakSeconds, CreatedAt, Regions, ... |
| `src/features/environment-management/internal/domain/machines/environment-management.machine.go` | from, from, allowed, allowed, TransitionEnvironmentState, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | req, ValidatePromotionCreation, req, cleanPrefix, id, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | err, owned, ValidateTerraformPlanPolicy, resources, class, ... |
| `src/features/environment-management/internal/domain/workflows/environment-management.lifecycle.workflow.go` | mode, BuildPreviewTeardownWorkflowSteps, BuildOrderedRetireWorkflowSteps, Name, CompensationStep, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.adapter.go` | UUIDGenerator, Now, VerifyPosture, NewID, SystemClock |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.memory.registry.adapter.go` | flows, SaveEnvironment, p, op, f, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | ctx, regJSON, dcJSON, err, scanEnvironment, ... |
| `src/features/environment-management/internal/infrastructure/lifecycle/environment-management.reaper.lifecycle.go` | NewPreviewReaperLifecycle, Stop, PreviewReaperLifecycle, closure@65, ctx, ... |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go` | ClockPort, IDGeneratorPort, EnvironmentRegistryRepositoryPort |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | ctx, req, activeCount, err, srcType, ... |
| `src/features/environment-management/tests/environment_management_port_conformance_test.go` | ttlMax, err, cnt, t, pr, ... |
| `src/features/environment-management/tests/environment_management_rules_machine_test.go` | regSvc, revokedFlow, next, err, err, ... |
| `src/features/environment-management/tests/environment_registry_test.go` | spans, TestUpdateEnvironment_AndRetireProjectIDNonReuse, t, repo, sp, ... |
| `src/infra/clients/resilience/circuit_breaker.go` | RecordFailure, config, failureCount, state, RecordSuccess, ... |
| `src/infra/clients/resilience/resilience_test.go` | t, TestCircuitBreakerLifecycle, cb, cfg |
| `src/infra/clients/resilience/types.go` | CircuitState |

## Entry Points

- `src/features/environment-management/tests/environment_management_rules_machine_test.go::TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock`
- `src/features/environment-management/tests/environment_registry_test.go::TestEnvironmentRegistryLifecycleAndInvariants`

## Connected Communities

- **role-based-access-control/tests +48 dirs** (42 cross-edges)
- **domain/rules +26 dirs** (15 cross-edges)
- **app/bridges +42 dirs** (14 cross-edges)
- **clients/certificates +40 dirs** (11 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (9 cross-edges)
- **clients/kms +16 dirs** (7 cross-edges)
- **clients/resilience +12 dirs** (7 cross-edges)
- **infrastructure/adapters +25 dirs** (6 cross-edges)
- **infrastructure/adapters +15 dirs** (5 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (5 cross-edges)
- **clients/cloudresource +24 dirs** (5 cross-edges)
- **features/deployment-strategies +17 dirs** (4 cross-edges)
- **infrastructure/adapters +41 dirs** (4 cross-edges)
- **infrastructure/adapters +24 dirs** (3 cross-edges)
- **. +9 dirs** (3 cross-edges)
- **infrastructure/adapters +16 dirs** (3 cross-edges)
- **app/bridges +30 dirs** (2 cross-edges)
- **environment-management/internal · Promotion** (2 cross-edges)
- **. +5 dirs · Read** (2 cross-edges)
- **. +7 dirs** (2 cross-edges)
- **environment-management/internal · ClassifyTerraformDrift** (1 cross-edges)
- **environment-management/internal · TerraformRenderedConfig** (1 cross-edges)
- **environment-management/internal · AccessRequest** (1 cross-edges)
- **features/environment-management · buildRepositories** (1 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)
- **rest/v1 +4 dirs · writeEnvelopeError** (1 cross-edges)
- **gitops-reconciliation/tests +5 dirs** (1 cross-edges)
- **. +1 dirs · TestService_EvaluatePlan_Honour…** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **. +1 dirs · GitOpsOutboxRelayLifecycle** (1 cross-edges)
- **. +12 dirs** (1 cross-edges)
- **clients/resilience +2 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **clients/gateway +13 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-263")
explore(operation:"context", task:"understand infrastructure/adapters +13 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/environment-management/tests/environment_management_rules_machine_test.go::TestPromotionEmergency_ReaperLifecycle_AndPreviewTeardownBlock"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
