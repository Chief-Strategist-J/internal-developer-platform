---
name: gortex-infrastructure-adapters-5-dirs
description: "Work in the infrastructure/adapters +5 dirs area — 467 symbols across 7 files (78% cohesion)"
---

# infrastructure/adapters +5 dirs

467 symbols | 7 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- `src/app/bridges/identity__rbac.bridge.go`
- `src/features/identity-integration/internal/contracts/identity-integration.types.go`
- `src/features/identity-integration/internal/domain/machines/identity-integration.machine.go`
- `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go`
- `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go`
- `src/features/identity-integration/internal/service/identity-integration.service.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/app/bridges/identity__rbac.bridge.go` | RevokeSessionAndPAMGrants, sessionID, tenantID, spec, reason, ... |
| `src/features/identity-integration/internal/contracts/identity-integration.types.go` | RevokedAt, EnvUID, CodeChallenge, TenantID, GroupsSnapshot, ... |
| `src/features/identity-integration/internal/domain/machines/identity-integration.machine.go` | TransitionUserState, to, from |
| `src/features/identity-integration/internal/domain/rules/identity-integration.rules.go` | m, amr, IsPhishingResistantMFA, method |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.http.idp.adapter.go` | audience, MintScopedToken, gcpSA, target, ttlSeconds, ... |
| `src/features/identity-integration/internal/infrastructure/adapters/identity-integration.memory.repository.adapter.go` | s, req, revokedAt, RevokeSubjectSessions, k |
| `src/features/identity-integration/internal/service/identity-integration.service.go` | evType, tenantID, sig, sess, ActivateBreakglass, ... |

## Connected Communities

- **internal/contracts +44 dirs** (21 cross-edges)
- **infrastructure/adapters +19 dirs** (13 cross-edges)
- **. +7 dirs** (7 cross-edges)
- **rest/v1 +8 dirs** (7 cross-edges)
- **infrastructure/adapters +6 dirs** (7 cross-edges)
- **infrastructure/adapters +28 dirs · make** (5 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (4 cross-edges)
- **infrastructure/adapters +44 dirs** (3 cross-edges)
- **infrastructure/adapters +37 dirs** (3 cross-edges)
- **. +8 dirs · EncodeToString** (2 cross-edges)
- **clients/cloudresource +14 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (2 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **identity-integration/internal** (1 cross-edges)
- **app/bridges +6 dirs · RecordIntegrationCall** (1 cross-edges)
- **clients/gateway +16 dirs** (1 cross-edges)
- **internal/contracts +14 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-330")
explore(operation:"context", task:"understand infrastructure/adapters +5 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
