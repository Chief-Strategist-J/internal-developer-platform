---
name: gortex-internal-service-11-dirs
description: "Work in the internal/service +11 dirs area — 912 symbols across 23 files (86% cohesion)"
---

# internal/service +11 dirs

912 symbols | 23 files | 86% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/infrastructure-as-code/index.go`
- `src/features/infrastructure-as-code/internal/api/rest/v1/infrastructure-as-code.rest.handler.go`
- `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.schema.go`
- `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go`
- `src/features/infrastructure-as-code/internal/domain/machines/infrastructure-as-code.machine.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.approval.rules.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.rules.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.state.rules.go`
- `src/features/infrastructure-as-code/internal/domain/workflows/infrastructure-as-code.pipeline.workflow.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.catalog.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.events.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.pipeline.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.request.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.resources.service.go`
- `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.service.go`
- `src/features/infrastructure-as-code/tests/infrastructure_as_code_rules_test.go`
- `src/features/infrastructure-as-code/tests/infrastructure_as_code_test_doubles_test.go`
- `src/infra/db/db.error-mapper.go`
- `src/shared/errors/application.error.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | SplitN |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | Result, Run, Input |
| `src/features/infrastructure-as-code/index.go` | Module |
| `src/features/infrastructure-as-code/internal/api/rest/v1/infrastructure-as-code.rest.handler.go` | principalOf, r, err, sub |
| `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.schema.go` | Cloud, Inputs, DryRun, Module, CreateInput, ... |
| `src/features/infrastructure-as-code/internal/contracts/infrastructure-as-code.types.go` | Regions, DueAt, Policy, Assumptions, PublicID, ... |
| `src/features/infrastructure-as-code/internal/domain/machines/infrastructure-as-code.machine.go` | now, status, run, from, Cancellable, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.approval.rules.go` | who, pol, p, run, PlanFresh, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go` | p, b, b, tags, mErr, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.rules.go` | p, m, p, key, ExpiryFor, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.state.rules.go` | f, u, action, ClassifyUnmanaged, p, ... |
| `src/features/infrastructure-as-code/internal/domain/workflows/infrastructure-as-code.pipeline.workflow.go` | run, run, run, CommitKey, PlanKey, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.catalog.service.go` | ModulePrice, who, ev, mod, err, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.drift.service.go` | rErr, f, err, ctx, cloud, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.events.service.go` | ctx, events, limit, published, err, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.pipeline.service.go` | err, class, next, aErr, mod, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.request.service.go` | ctx, module, err, who, limits, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.resources.service.go` | Expected, class, err, err, err, ... |
| `src/features/infrastructure-as-code/internal/service/infrastructure-as-code.service.go` | saveApproval, payload, Cancel, ctx, err, ... |
| `src/features/infrastructure-as-code/tests/infrastructure_as_code_rules_test.go` | err, t, err, p, run, ... |
| `src/features/infrastructure-as-code/tests/infrastructure_as_code_test_doubles_test.go` | repo, in, err, approved, svc, ... |
| `src/infra/db/db.error-mapper.go` | err, pqErr, ok, mapConstraintViolation, ruleID, ... |
| `src/shared/errors/application.error.go` | message, NewIdempotencyKeyMissingError, message, ruleID, NewRuleViolationError |

## Connected Communities

- **automated-rollback/tests +38 dirs** (13 cross-edges)
- **infrastructure-as-code/tests +3 dirs** (10 cross-edges)
- **infrastructure/adapters +68 dirs** (9 cross-edges)
- **internal/contracts +15 dirs** (9 cross-edges)
- **app/bridges +46 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (3 cross-edges)
- **features/infrastructure-as-code · TestRules_UpgradeJustification_…** (3 cross-edges)
- **infra/middleware +32 dirs** (3 cross-edges)
- **infrastructure/adapters +23 dirs** (2 cross-edges)
- **internal/contracts +8 dirs** (2 cross-edges)
- **internal/contracts +23 dirs** (2 cross-edges)
- **infrastructure/adapters +59 dirs** (2 cross-edges)
- **infra/db +7 dirs** (2 cross-edges)
- **infrastructure/adapters +9 dirs** (2 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (2 cross-edges)
- **. +2 dirs · CostGate** (1 cross-edges)
- **domain/machines** (1 cross-edges)
- **rest/v1 +5 dirs · writeDomainError** (1 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (1 cross-edges)
- **. +2 dirs · BuildPprofURL** (1 cross-edges)
- **infrastructure/adapters +7 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)
- **infrastructure/adapters +33 dirs** (1 cross-edges)
- **infrastructure-as-code/internal · CheckState** (1 cross-edges)
- **rest/v1 +2 dirs · completeRequest** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-478")
explore(operation:"context", task:"understand internal/service +11 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
