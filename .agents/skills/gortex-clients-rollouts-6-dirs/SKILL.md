---
name: gortex-clients-rollouts-6-dirs
description: "Work in the clients/rollouts +6 dirs area — 411 symbols across 11 files (80% cohesion)"
---

# clients/rollouts +6 dirs

411 symbols | 11 files | 80% cohesion

## When to Use

Use this skill when working on files in:
- `external-call::dep:github.com/stretchr/testify/assert`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/policy-as-code/internal/contracts/policy.contracts.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/policy-as-code/internal/infrastructure/ports/policy.repository.port.go`
- `src/features/policy-as-code/tests/policy_repository_test.go`
- `src/infra/clients/rollouts/analysis_generator.go`
- `src/infra/clients/rollouts/mesh_router.go`
- `src/infra/clients/rollouts/rollout_generator.go`
- `src/infra/clients/rollouts/rollout_test.go`
- `src/infra/clients/rollouts/types.go`

## Key Files

| File | Symbols |
|------|---------|
| `external-call::dep:github.com/stretchr/testify/assert` | github.com/stretchr/testify/assert |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | cfg, cmd, vs, buildMeshManifests, dr, ... |
| `src/features/policy-as-code/internal/contracts/policy.contracts.go` | LifecycleState, CursorID, KeysetFilterCriteria, EnforcementPoint, TenantID, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | closure@153, SaveViolation, now, CountActiveViolationsByPolicy, exists, ... |
| `src/features/policy-as-code/internal/infrastructure/ports/policy.repository.port.go` | PolicyRepositoryPort |
| `src/features/policy-as-code/tests/policy_repository_test.go` | err, id, list, TestMemoryRepository_ViolationsLifecycle, err, ... |
| `src/infra/clients/rollouts/analysis_generator.go` | err, latencyQuery, GenerateAnalysisTemplate, manifest, config, ... |
| `src/infra/clients/rollouts/mesh_router.go` | NewMeshRouterGenerator, config, config, GenerateVirtualService, MeshRouterGenerator, ... |
| `src/infra/clients/rollouts/rollout_generator.go` | GenerateArgoCDIgnoreDifferencesJSON, GenerateRolloutYAML, RolloutManifestGenerator, bytes, steps, ... |
| `src/infra/clients/rollouts/rollout_test.go` | emptyName, dr, gen, err, t, ... |
| `src/infra/clients/rollouts/types.go` | Address, RolloutManifest, AnalysisTemplateSpec, ArgoCDIgnoreDifference, Kind, ... |

## Connected Communities

- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (46 cross-edges)
- **internal/contracts +44 dirs** (44 cross-edges)
- **internal/contracts +14 dirs** (9 cross-edges)
- **infrastructure/adapters +19 dirs** (8 cross-edges)
- **infrastructure/adapters +6 dirs** (6 cross-edges)
- **infrastructure/adapters +37 dirs** (6 cross-edges)
- **clients/rollouts +5 dirs** (6 cross-edges)
- **infrastructure/adapters +28 dirs · make** (5 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (5 cross-edges)
- **clients/cloudresource +14 dirs** (5 cross-edges)
- **domain/rules +24 dirs** (4 cross-edges)
- **infrastructure/adapters +27 dirs** (4 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (2 cross-edges)
- **clients/resilience +17 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · int** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **clients/rollouts · buildCanaryStrategySpec** (1 cross-edges)
- **infra/middleware +41 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-502")
explore(operation:"context", task:"understand clients/rollouts +6 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
