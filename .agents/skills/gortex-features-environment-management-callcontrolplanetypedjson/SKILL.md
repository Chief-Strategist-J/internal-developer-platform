---
name: gortex-features-environment-management-callcontrolplanetypedjson
description: "Work in the features/environment-management · callControlPlaneTypedJSON area — 734 symbols across 9 files (82% cohesion)"
---

# features/environment-management · callControlPlaneTypedJSON

734 symbols | 9 files | 82% cohesion

## When to Use

Use this skill when working on files in:
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.bootstrap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/adapters/environment-management.githost.http.adapter.go`
- `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go`
- `src/features/environment-management/internal/service/environment-management.registry.service.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | HasExternalIPs, HasExistingTFState, AllowedFolders, BillingLinked, RequiredAPIs, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.bootstrap.http.adapter.go` | proj, err, email, ServiceAccount, policy, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.controlplane.http.adapter.go` | err, spec, op, ctx, accessPolicy, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.dnsiap.http.adapter.go` | err, err, ctx, loggingEntriesListResp, subnetCIDR, ... |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.gcp.http.adapter.go` | iamGetPolicyReq, Options |
| `src/features/environment-management/internal/infrastructure/adapters/environment-management.githost.http.adapter.go` | githubPRResp, ExpiresAt, ctx, SourceBranch, jwtTok, ... |
| `src/features/environment-management/internal/infrastructure/ports/environment-management.registry.ports.go` | GitHostPort |
| `src/features/environment-management/internal/service/environment-management.registry.service.go` | resolvePostureInput, err, failed, in, ctx, ... |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | VerifyPosture |

## Connected Communities

- **infrastructure/adapters +59 dirs** (29 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (13 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (11 cross-edges)
- **automated-rollback/tests +38 dirs** (11 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (9 cross-edges)
- **rest/v1 +4 dirs · writeMappedErr** (4 cross-edges)
- **infrastructure/adapters +23 dirs** (4 cross-edges)
- **infrastructure/adapters +26 dirs** (4 cross-edges)
- **internal/contracts +15 dirs** (4 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (3 cross-edges)
- **infrastructure/adapters +7 dirs** (3 cross-edges)
- **infra/middleware +32 dirs** (2 cross-edges)
- **infrastructure/adapters +68 dirs** (2 cross-edges)
- **infrastructure/adapters · checkOrgPolicyEnforced** (2 cross-edges)
- **infrastructure/adapters +3 dirs · mapKubernetesError** (2 cross-edges)
- **environment-management/tests +28 dirs** (1 cross-edges)
- **infrastructure/adapters +39 dirs** (1 cross-edges)
- **infrastructure/adapters +5 dirs · mapPGError** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-352")
explore(operation:"context", task:"understand features/environment-management · callControlPlaneTypedJSON", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
