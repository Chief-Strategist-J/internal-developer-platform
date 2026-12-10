---
name: gortex-service-templates-tests-8-dirs
description: "Work in the service-templates/tests +8 dirs area — 666 symbols across 13 files (82% cohesion)"
---

# service-templates/tests +8 dirs

666 symbols | 13 files | 82% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/service-templates/internal/contracts/service-templates.types.go`
- `src/features/service-templates/internal/domain/machines/service-templates.instantiation.machine.go`
- `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go`
- `src/features/service-templates/internal/domain/workflows/service-templates.instantiation.workflow.go`
- `src/features/service-templates/internal/infrastructure/ports/service-templates.repository.port.go`
- `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go`
- `src/features/service-templates/internal/service/service-templates.service.go`
- `src/features/service-templates/tests/service_templates_service_test.go`
- `src/features/service-templates/tests/service_templates_telemetry_test.go`
- `src/features/service-templates/tests/service_templates_test_helpers_test.go`
- `src/features/service-templates/tests/service_templates_workflows_test.go`
- `src/infra/observability/instrument/span.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | sha1, Sum |
| `src/features/service-templates/internal/contracts/service-templates.types.go` | TemplateSHA, CreatedAt, UpgradePR, TemplateVersion, ScaffoldRequest, ... |
| `src/features/service-templates/internal/domain/machines/service-templates.instantiation.machine.go` | next, event, ok, current, scaffoldTransitionKey, ... |
| `src/features/service-templates/internal/domain/rules/upgrade-merge.rules.go` | targetTpl, ValidateExpectedVersion, lineage, ShouldUpgradeLineage, current, ... |
| `src/features/service-templates/internal/domain/workflows/service-templates.instantiation.workflow.go` | cmd, now, err, nextStatus, IdempotencyKey, ... |
| `src/features/service-templates/internal/infrastructure/ports/service-templates.repository.port.go` | TemplateRepositoryPort |
| `src/features/service-templates/internal/infrastructure/ports/service-templates.scaffolder.port.go` | RepoURL, MergedFiles, Branch, FetchRepoTreeInput, TenantID, ... |
| `src/features/service-templates/internal/service/service-templates.service.go` | ScaffoldID, mapPortErr, plan, err, req, ... |
| `src/features/service-templates/tests/service_templates_service_test.go` | err, scaffolds, ver, err, triggerConsecutiveConflictingUpgrades, ... |
| `src/features/service-templates/tests/service_templates_telemetry_test.go` | err, t, ctx, sp, spans, ... |
| `src/features/service-templates/tests/service_templates_test_helpers_test.go` | req, GetUpgradePRByID, evt, evt, key, ... |
| `src/features/service-templates/tests/service_templates_workflows_test.go` | cmd, err, tpl, now, TestWorkflow_PrepareInstantiationAndUUIDv5, ... |
| `src/infra/observability/instrument/span.go` | val, fn, ctx, minDepth, err, ... |

## Connected Communities

- **infrastructure/adapters +41 dirs** (21 cross-edges)
- **infrastructure/adapters +26 dirs** (18 cross-edges)
- **domain/rules +6 dirs** (14 cross-edges)
- **infra/observability +27 dirs** (13 cross-edges)
- **infrastructure/adapters +68 dirs** (12 cross-edges)
- **automated-rollback/tests +38 dirs** (11 cross-edges)
- **infrastructure/adapters +39 dirs** (6 cross-edges)
- **environment-management/tests +28 dirs** (5 cross-edges)
- **features/service-templates · TestAdapter_SandboxRendererStri…** (4 cross-edges)
- **infra/db +7 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (3 cross-edges)
- **infrastructure/adapters +23 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (2 cross-edges)
- **infrastructure-as-code/tests +3 dirs** (2 cross-edges)
- **features/service-templates · TestMachines_ScaffoldAndUpgrade…** (2 cross-edges)
- **infra/middleware +32 dirs** (2 cross-edges)
- **. +3 dirs · TestAdapter_ThreeWayMergeCleanA…** (2 cross-edges)
- **service-templates/tests · TestTelemetry_FailureRecordsOri…** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (1 cross-edges)
- **. +4 dirs** (1 cross-edges)
- **observability/instrument** (1 cross-edges)
- **clients/admission +3 dirs** (1 cross-edges)
- **infrastructure/adapters +59 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-623")
explore(operation:"context", task:"understand service-templates/tests +8 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
