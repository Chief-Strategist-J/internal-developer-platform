---
name: gortex-cmd-idp-16-dirs
description: "Work in the cmd/idp +16 dirs area — 411 symbols across 21 files (76% cohesion)"
---

# cmd/idp +16 dirs

411 symbols | 21 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/contract_parity_test.go`
- `src/cmd/idp/installer.go`
- `src/cmd/idp/main.go`
- `src/features/autoscaling/tests/autoscaling_architecture_test.go`
- `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go`
- `src/features/cost-allocation/tests/cost-allocation_architecture_test.go`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go`
- `src/features/environment-management/tests/environment_management_architecture_test.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go`
- `src/infra/config/config.go`
- `src/infra/config/config_test.go`
- `src/infra/db/db.migration-runner.go`
- `src/infra/db/db_test.go`
- `src/infra/observability/instrument/span.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Glob, Dir, Join, os, parser, ... |
| `src/app/contract_parity_test.go` | path, Components, OperationID, features, spec, ... |
| `src/cmd/idp/installer.go` | migrations, closure@275, collectEmbeddedMigrations, closure@269 |
| `src/cmd/idp/main.go` | entries, err, pidsDir, pidBytes, readErr, ... |
| `src/features/autoscaling/tests/autoscaling_architecture_test.go` | raw, t, closure@133, TestAutoscalingArchitecture_ClosedFileSet, err, ... |
| `src/features/cost-allocation/internal/api/rest/v1/cost-allocation.rest.handler.go` | tail, path, index, mapPathToRunAction |
| `src/features/cost-allocation/tests/cost-allocation_architecture_test.go` | err, t, err, closure@147, TestCostAllocationArchitecture_ContextDeclaresIngressAndPorts, ... |
| `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go` | closure@66, HandleDatasets, r, r, closure@191, ... |
| `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go` | path, err, r, err, path, ... |
| `src/features/environment-management/tests/environment_management_architecture_test.go` | file, file, file, parseASTFile, slashed, ... |
| `src/features/environment-management/tests/environment_management_test.go` | err, TestEnvironmentManagementArchitecture_NoInlineCommentsOrCrossFeatureImports, closure@34, t |
| `src/features/image-security/internal/infrastructure/adapters/image-security.k8s.inventory.adapter.go` | extractDigestFromImageRef, ref, idx |
| `src/features/image-security/tests/image_security_full_test.go` | err, TestImageSecurityArchitecture_NoInlineCommentsOrCrossFeatureImports, closure@36, t |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | hardCPU, ParseMegabytes, val, cores, gi, ... |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | t, TestValidateImageSupplyChain_ApprovedRegistries |
| `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go` | entries, TestDatabasePhase5Architecture_PerFeatureMigrationsAndIsolation, fset, t, root, ... |
| `src/infra/config/config.go` | defaultFile, LoadConfig, fi, data, dst, ... |
| `src/infra/config/config_test.go` | err, cfg, wd, err, TestLoadConfigEnvironmentOverrides, ... |
| `src/infra/db/db.migration-runner.go` | err, key, feature, recorded, items, ... |
| `src/infra/db/db_test.go` | dir, parent, err, dir, t, ... |
| `src/infra/observability/instrument/span.go` | idx, repoRelative, abs |

## Entry Points

- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go::DisasterRecoveryHandler.HandleSingleFailover`
- `src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go::DisasterRecoveryHandler.HandleSinglePlan`

## Connected Communities

- **gitops-reconciliation/tests +35 dirs** (23 cross-edges)
- **clients/gateway +16 dirs** (10 cross-edges)
- **infra/middleware +6 dirs** (8 cross-edges)
- **rest/v1 +3 dirs · writeError** (8 cross-edges)
- **internal/contracts +44 dirs** (8 cross-edges)
- **infrastructure/adapters +37 dirs** (7 cross-edges)
- **infrastructure/adapters +21 dirs** (6 cross-edges)
- **rest/v1 +1 dirs** (5 cross-edges)
- **domain/rules +24 dirs** (4 cross-edges)
- **clients/cloudresource +14 dirs** (4 cross-edges)
- **cmd/idp +6 dirs** (4 cross-edges)
- **infrastructure/adapters +19 dirs** (3 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (3 cross-edges)
- **. +8 dirs · EncodeToString** (2 cross-edges)
- **clients/resilience +17 dirs** (1 cross-edges)
- **infra/middleware +41 dirs** (1 cross-edges)
- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **. +1 dirs · extractPrometheusSamples** (1 cross-edges)
- **infra/config · applyEnvironmentOverrides** (1 cross-edges)
- **. +1 dirs · TestAutoscalingArchitecture_NoE…** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-579")
explore(operation:"context", task:"understand cmd/idp +16 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/disaster-recovery/internal/api/rest/v1/disaster-recovery.rest.handler.go::DisasterRecoveryHandler.HandleSingleFailover"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
