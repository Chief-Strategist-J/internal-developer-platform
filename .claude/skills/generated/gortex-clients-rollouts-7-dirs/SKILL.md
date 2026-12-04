---
name: gortex-clients-rollouts-7-dirs
description: "Work in the clients/rollouts +7 dirs area — 295 symbols across 12 files (78% cohesion)"
---

# clients/rollouts +7 dirs

295 symbols | 12 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/stretchr/testify/assert`
- `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go`
- `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go`
- `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go`
- `src/features/policy-as-code/tests/policy_repository_test.go`
- `src/infra/clients/rollouts/analysis_generator.go`
- `src/infra/clients/rollouts/mesh_router.go`
- `src/infra/clients/rollouts/rollout_generator.go`
- `src/infra/clients/rollouts/rollout_test.go`
- `src/infra/clients/rollouts/types.go`
- `src/infra/observability/instrument/depth.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | int32 |
| `external-call::dep:github.com/stretchr/testify/assert` | github.com/stretchr/testify/assert |
| `src/features/kubernetes-workload-provisioning/internal/domain/workflows/kubernetes-workload-provisioning.workflow.go` | stepSynthesizeRollout, cfg, stepSynthesizeMesh, ctx, closure@180, ... |
| `src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters/kubernetes-workload-provisioning.k8s.adapter.go` | vs, buildMeshManifests, dr, meshGen, cfg, ... |
| `src/features/policy-as-code/internal/infrastructure/adapters/policy.memory.repository.adapter.go` | ctx, key, UpdatePolicy, id, policy, ... |
| `src/features/policy-as-code/tests/policy_repository_test.go` | TestMemoryRepository_PolicyCRUDAndTenantIsolation, reconciledSecond, repo, found, t, ... |
| `src/infra/clients/rollouts/analysis_generator.go` | err, template, manifest, config, err, ... |
| `src/infra/clients/rollouts/mesh_router.go` | config, config, err, config, err, ... |
| `src/infra/clients/rollouts/rollout_generator.go` | manifestSteps, GenerateArgoCDIgnoreDifferencesJSON, config, GenerateRollout, stepMap, ... |
| `src/infra/clients/rollouts/rollout_test.go` | ok, ok, err, err, tls, ... |
| `src/infra/clients/rollouts/types.go` | ArgoCDIgnoreDifference, RolloutManifestConfig, PauseDuration, WorkloadDigest, Kind, ... |
| `src/infra/observability/instrument/depth.go` | init |

## Connected Communities

- **infrastructure/adapters +13 dirs** (48 cross-edges)
- **clients/certificates +40 dirs** (43 cross-edges)
- **infrastructure/adapters +41 dirs** (8 cross-edges)
- **role-based-access-control/tests +48 dirs** (7 cross-edges)
- **clients/kms +16 dirs** (7 cross-edges)
- **clients/cloudresource +24 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (5 cross-edges)
- **infrastructure/adapters +7 dirs** (5 cross-edges)
- **infrastructure/adapters +25 dirs** (3 cross-edges)
- **app/bridges +42 dirs** (2 cross-edges)
- **infrastructure/adapters +9 dirs** (2 cross-edges)
- **clients/resilience +12 dirs** (2 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **clients/argocd +1 dirs** (1 cross-edges)
- **app/bridges +30 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-451")
explore(operation:"context", task:"understand clients/rollouts +7 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
