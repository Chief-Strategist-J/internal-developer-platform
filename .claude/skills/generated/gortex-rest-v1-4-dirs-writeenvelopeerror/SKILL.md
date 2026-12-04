---
name: gortex-rest-v1-4-dirs-writeenvelopeerror
description: "Work in the rest/v1 +4 dirs · writeEnvelopeError area — 274 symbols across 5 files (78% cohesion)"
---

# rest/v1 +4 dirs · writeEnvelopeError

274 symbols | 5 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go`
- `src/features/identity-integration/internal/contracts/identity-integration.types.go`
- `src/features/identity-integration/internal/domain/machines/identity-integration.machine.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`
- `src/infra/observability/instrument/span.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go` | err, status, r, retryable, ifMatch, ... |
| `src/features/identity-integration/internal/contracts/identity-integration.types.go` | UserStatus |
| `src/features/identity-integration/internal/domain/machines/identity-integration.machine.go` | to, TransitionUserState, from |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | ctx, err, err, desiredRoles, err, ... |
| `src/infra/observability/instrument/span.go` | attrs, ctx, extra, Span, err, ... |

## Entry Points

- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleUserByID`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleCITrustByID`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleSCIMUserByID`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleWorkloadIdentities`
- `src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleCITrust`

## Connected Communities

- **clients/certificates +40 dirs** (26 cross-edges)
- **identity-integration/internal · IdentityService** (18 cross-edges)
- **app/bridges +42 dirs** (11 cross-edges)
- **infrastructure/adapters +16 dirs** (10 cross-edges)
- **infrastructure/adapters +7 dirs** (8 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (8 cross-edges)
- **infrastructure/adapters +41 dirs** (5 cross-edges)
- **role-based-access-control/tests +48 dirs** (5 cross-edges)
- **environment-management/tests +10 dirs** (4 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **infrastructure/adapters +25 dirs** (3 cross-edges)
- **clients/kms +16 dirs** (3 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **app/bridges +30 dirs** (1 cross-edges)
- **. +5 dirs · Read** (1 cross-edges)
- **gitops-reconciliation/tests +17 dirs** (1 cross-edges)
- **identity-integration/internal · ExchangeToken** (1 cross-edges)
- **. +9 dirs** (1 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (1 cross-edges)
- **rest/v1 +18 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-296")
explore(operation:"context", task:"understand rest/v1 +4 dirs · writeEnvelopeError", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/identity-integration/internal/api/rest/v1/identity-integration.rest.handler.go::IdentityHandler.HandleUserByID"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
