---
name: gortex-infra-middleware-6-dirs
description: "Work in the infra/middleware +6 dirs area — 424 symbols across 10 files (82% cohesion)"
---

# infra/middleware +6 dirs

424 symbols | 10 files | 82% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go`
- `src/features/environment-management/internal/api/rest/v1/environment-management.rest.handler.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/infra/middleware/api_contract.go`
- `src/infra/middleware/api_contract_v2_test.go`
- `src/infra/middleware/pagination.go`
- `src/shared/types/envelope.types.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Is |
| `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go` | err, r, r, r, handleScanDrift, ... |
| `src/features/environment-management/internal/api/rest/v1/environment-management.rest.handler.go` | writeProblem, r, w, writeVersionedEnvelope, code, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | State, PostureStatus, EnvironmentAuditResponse, EnvUID, Findings |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.postgres.registry.adapter.go` | GetOperationByKey, err, op, idempotencyKey, ctx |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | ctx, envUID, ctx, envUID, ListFlows, ... |
| `src/infra/middleware/api_contract.go` | WriteVersionedSuccessEnvelope, data, w, status, r, ... |
| `src/infra/middleware/api_contract_v2_test.go` | pm2, closure@369, wrongTenant, wtErr, req1, ... |
| `src/infra/middleware/pagination.go` | WithPageMeta, items, err, hasMore, startIdx, ... |
| `src/shared/types/envelope.types.go` | PageMeta, HasMore, NextCursor |

## Entry Points

- `src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go::EnvironmentRegistryHandler.HandlePreviewByID`
- `src/features/environment-management/internal/api/rest/v1/environment-management.rest.handler.go::EnvironmentManagementHandler.HandleListProjects`

## Connected Communities

- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (16 cross-edges)
- **rest/v1 +11 dirs · WriteDomainError** (10 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (10 cross-edges)
- **rest/v1 +1 dirs** (8 cross-edges)
- **infra/middleware +41 dirs** (6 cross-edges)
- **cmd/idp +16 dirs** (6 cross-edges)
- **clients/cloudresource +14 dirs** (2 cross-edges)
- **infrastructure/adapters +28 dirs · make** (2 cross-edges)
- **rest/v1 +3 dirs · mapIdentityErrStatus** (2 cross-edges)
- **internal/contracts +44 dirs** (2 cross-edges)
- **domain/rules +24 dirs** (2 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **clients/resilience +17 dirs** (1 cross-edges)
- **infra/middleware · ParsePageRequest** (1 cross-edges)
- **environment-management/internal · TenantProjectRecord** (1 cross-edges)
- **environment-management/internal · Promotion** (1 cross-edges)
- **environment-management/internal · AccessRequest** (1 cross-edges)
- **infrastructure/adapters +19 dirs** (1 cross-edges)
- **infrastructure/adapters +37 dirs** (1 cross-edges)
- **infrastructure/adapters +3 dirs** (1 cross-edges)
- **rest/v1 +3 dirs · handleError** (1 cross-edges)
- **rest/v1 +4 dirs** (1 cross-edges)
- **. +8 dirs · EncodeToString** (1 cross-edges)
- **infrastructure/adapters +44 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-257")
explore(operation:"context", task:"understand infra/middleware +6 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/environment-management/internal/api/rest/v1/environment-management.registry.handler.go::EnvironmentRegistryHandler.HandlePreviewByID"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
