---
name: gortex-internal-contracts-3-dirs
description: "Work in the internal/contracts +3 dirs area — 284 symbols across 5 files (80% cohesion)"
---

# internal/contracts +3 dirs

284 symbols | 5 files | 80% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/infra/middleware/rbac.middleware.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/role-based-access-control/internal/api/rest/v1/role-based-access-control.rest.handler.go` | message, w, closure@654, errCode, r, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go` | roles, SubjectID, p, TTLSeconds, EvaluationRequestFromAPI, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | Issuer, DenyPermissions, Subject, GroupMemberships, JTI, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | t, TestRoleBasedAccessControlRules_AuthorizationDecisionTable, tests, closure@108, now, ... |
| `src/infra/middleware/rbac.middleware.go` | ok, val, ctx, GetSubjectFromContext, sub |

## Connected Communities

- **gitops-reconciliation/tests +27 dirs** (26 cross-edges)
- **clients/certificates +40 dirs** (20 cross-edges)
- **internal/contracts +9 dirs** (15 cross-edges)
- **infrastructure/adapters +16 dirs** (13 cross-edges)
- **. +12 dirs** (9 cross-edges)
- **role-based-access-control/tests +48 dirs** (9 cross-edges)
- **features/deployment-strategies +17 dirs** (4 cross-edges)
- **app/bridges +42 dirs** (4 cross-edges)
- **domain/rules +5 dirs** (3 cross-edges)
- **rest/v1 +18 dirs** (3 cross-edges)
- **domain/rules +26 dirs** (2 cross-edges)
- **infrastructure/adapters +41 dirs** (1 cross-edges)
- **internal/service · EvaluateWithSidecarPDP** (1 cross-edges)
- **clients/gateway +13 dirs** (1 cross-edges)
- **features/role-based-access-control · EvaluateAuthorization** (1 cross-edges)
- **clients/resilience +12 dirs** (1 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-390")
explore(operation:"context", task:"understand internal/contracts +3 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
