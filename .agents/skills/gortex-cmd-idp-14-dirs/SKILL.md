---
name: gortex-cmd-idp-14-dirs
description: "Work in the cmd/idp +14 dirs area — 482 symbols across 22 files (77% cohesion)"
---

# cmd/idp +14 dirs

482 symbols | 22 files | 77% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/contract_parity_test.go`
- `src/cmd/idp/main.go`
- `src/cmd/idp/supervisor.go`
- `src/cmd/idp/supervisor_test.go`
- `src/features/autoscaling/tests/autoscaling_architecture_test.go`
- `src/features/cost-allocation/tests/cost-allocation_architecture_test.go`
- `src/features/environment-management/tests/environment_management_architecture_test.go`
- `src/features/environment-management/tests/environment_management_port_conformance_test.go`
- `src/features/environment-management/tests/environment_management_test.go`
- `src/features/image-security/tests/image_security_full_test.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.policy.rules.go`
- `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go`
- `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go`
- `src/features/service-templates/internal/domain/rules/publish-gate.rules.go`
- `src/features/service-templates/tests/service_templates_architecture_test.go`
- `src/features/service-templates/tests/service_templates_schema_test.go`
- `src/infra/config/config.go`
- `src/infra/config/config_test.go`
- `src/infra/db/db.migration-runner.go`
- `src/infra/db/db_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | ParseFile, filepath, OpenFile, Join, NewFileSet, ... |
| `src/app/contract_parity_test.go` | methods, path, spec, root, route, ... |
| `src/cmd/idp/main.go` | runDir, home |
| `src/cmd/idp/supervisor.go` | pid, tpStop, logFile, logsDir, err, ... |
| `src/cmd/idp/supervisor_test.go` | err, TestTerminatePIDFileSkipsSelfAndRemovesFile, pidPath, dir, t, ... |
| `src/features/autoscaling/tests/autoscaling_architecture_test.go` | TestAutoscalingArchitecture_ClosedFileSet, closure@133, err, raw, t, ... |
| `src/features/cost-allocation/tests/cost-allocation_architecture_test.go` | t, closure@147, raw, t, want, ... |
| `src/features/environment-management/tests/environment_management_architecture_test.go` | err, dir, core, mode, lines, ... |
| `src/features/environment-management/tests/environment_management_port_conformance_test.go` | r, w, gitAndCloudBuildMockMux |
| `src/features/environment-management/tests/environment_management_test.go` | TestEnvironmentManagementArchitecture_NoInlineCommentsOrCrossFeatureImports, t, err, closure@34 |
| `src/features/image-security/tests/image_security_full_test.go` | err, closure@36, t, TestImageSecurityArchitecture_NoInlineCommentsOrCrossFeatureImports |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.policy.rules.go` | token, v, wildcard, p |
| `src/features/kubernetes-workload-provisioning/internal/domain/rules/kubernetes-workload-provisioning.rules.go` | image, domain, parts, IsApprovedRegistry |
| `src/features/kubernetes-workload-provisioning/tests/kubernetes_workload_provisioning_rules_test.go` | TestValidateImageSupplyChain_ApprovedRegistries, t |
| `src/features/role-based-access-control/tests/role_based_access_control_architecture_test.go` | TestDatabasePhase5Architecture_PerFeatureMigrationsAndIsolation, err, t, upCount, root, ... |
| `src/features/service-templates/internal/domain/rules/publish-gate.rules.go` | m, lower, markers, hasEmbeddedCredentials, idx, ... |
| `src/features/service-templates/tests/service_templates_architecture_test.go` | checkASTSelector, closure@86, TestArchitecture_NoInlineCommentsAndFunctionLimits, file, fset, ... |
| `src/features/service-templates/tests/service_templates_schema_test.go` | t, doc, err, err, path, ... |
| `src/infra/config/config.go` | External, raw, err, dst, data, ... |
| `src/infra/config/config_test.go` | configPath, err, t, TestLoadConfigEnvironmentOverrides, cfg, ... |
| `src/infra/db/db.migration-runner.go` | scanFeatureMigrations, readErr, featuresRoot, out, featuresRoot, ... |
| `src/infra/db/db_test.go` | t, dir, t, err, parent, ... |

## Connected Communities

- **gitops-reconciliation/tests +44 dirs** (28 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (27 cross-edges)
- **infrastructure/adapters +59 dirs** (10 cross-edges)
- **infrastructure/adapters +68 dirs** (9 cross-edges)
- **internal/contracts +23 dirs** (6 cross-edges)
- **infrastructure/adapters +26 dirs** (5 cross-edges)
- **infrastructure/adapters +23 dirs** (5 cross-edges)
- **automated-rollback/tests +38 dirs** (5 cross-edges)
- **cmd/idp +4 dirs** (4 cross-edges)
- **. +2 dirs · LoadCLISettings** (2 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (2 cross-edges)
- **. +2 dirs · BuildPprofURL** (2 cross-edges)
- **automated-rollback/tests +8 dirs** (1 cross-edges)
- **service-templates/tests +1 dirs · TestSchema_ExhaustiveDomainErro…** (1 cross-edges)
- **internal/service +11 dirs** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RecordIntegrationCall** (1 cross-edges)
- **cmd/idp · TestClusterForwardTargetsInclud…** (1 cross-edges)
- **infra/config · applyEnvironmentOverrides** (1 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (1 cross-edges)
- **infrastructure/adapters +6 dirs** (1 cross-edges)
- **infrastructure/adapters +39 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **infra/middleware +32 dirs** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-752")
explore(operation:"context", task:"understand cmd/idp +14 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
