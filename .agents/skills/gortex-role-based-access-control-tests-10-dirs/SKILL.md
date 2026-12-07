---
name: gortex-role-based-access-control-tests-10-dirs
description: "Work in the role-based-access-control/tests +10 dirs area — 434 symbols across 22 files (73% cohesion)"
---

# role-based-access-control/tests +10 dirs

434 symbols | 22 files | 73% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/app/bridges/bridge.helper.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/role-based-access-control/tests/role_based_access_control_authorizer_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go`
- `src/infra/clients/resilience/deadline.go`
- `src/infra/clients/resilience/executor.go`
- `src/infra/clients/resilience/resilience_test.go`
- `src/shared/kernel/capabilities/authz/authz.go`
- `src/shared/kernel/kernel.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | list, New, WithTimeout, Until |
| `src/app/bridges/bridge.helper.go` | cancel, err, executeGuardedBridgeFn, res, T, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go` | SubjectID, DurationSeconds, AccessGrantRequest, ApproverRole, RoleName, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | events, MemoryRBACAuditOutboxAdapter, mu, NewMemoryRBACAuditOutboxAdapter |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` | NewJWTTokenVerifierAdapter, issuer, issuer, secret, secretKey, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | mu, closure@150, ctx, BindUserRole, MemoryRevocationAdapter, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | NewPostgresRBACAdapter, pool |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | RBACAuditOutboxPort, RevocationStorePort, TokenVerifierPort |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | isTenantDelegation, RBACAuthorizerProvider, rawToken, err, err, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | tenantID, resource, repo, tenantID, taskLeaseHMACSecret, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | siemEmitter, cfg, revocationRepo, buildRBACService, deps, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_authorizer_test.go` | svc, TestAuthorizerCapabilityProvider_CheckEnforcesRBAC, portErr, portErr, grantRepo, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | spans, exporter, headers, TestRoleBasedAccessControlE2E_TraceHierarchyAndPropagation, subject, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go` | bindingRepo, err, err, tenantID, ctx, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go` | b, token, i, b, verifier, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | sub, err, t, revStore, err, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go` | bindingRepo, err, auditOutbox, svc, TestRoleBasedAccessControlScenario_JITLifecycleAndRevocation, ... |
| `src/infra/clients/resilience/deadline.go` | remaining, connectTimeout, ok, deadline, ctx, ... |
| `src/infra/clients/resilience/executor.go` | acquired, ctx, prepareExecution, err, release |
| `src/infra/clients/resilience/resilience_test.go` | cancel, ctx, err, validCtx, validCancel, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | Resource, Principal, Action, CheckRequest, TenantID |
| `src/shared/kernel/kernel.go` | Scopes, AuthTime, Principal, Subject, TenantID, ... |

## Connected Communities

- **gitops-reconciliation/tests +35 dirs** (19 cross-edges)
- **infrastructure/adapters +37 dirs** (19 cross-edges)
- **infrastructure/adapters +19 dirs** (18 cross-edges)
- **infrastructure/adapters +27 dirs** (15 cross-edges)
- **infrastructure/adapters +44 dirs** (13 cross-edges)
- **infrastructure/adapters +28 dirs · make** (8 cross-edges)
- **internal/contracts +44 dirs** (7 cross-edges)
- **infrastructure/adapters +10 dirs** (7 cross-edges)
- **internal/service +8 dirs** (6 cross-edges)
- **infra/observability +12 dirs** (5 cross-edges)
- **infrastructure/adapters +13 dirs** (4 cross-edges)
- **infrastructure/adapters +28 dirs · int** (2 cross-edges)
- **infra/middleware +41 dirs** (2 cross-edges)
- **infrastructure/adapters +21 dirs** (2 cross-edges)
- **gitops-reconciliation/tests +5 dirs · NewForbiddenError** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **infrastructure/adapters +12 dirs · github.com/stretchr/testify/req…** (1 cross-edges)
- **clients/resilience · TestBulkheadSaturation** (1 cross-edges)
- **rest/v1 +8 dirs** (1 cross-edges)
- **infra/observability +19 dirs** (1 cross-edges)
- **. +7 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-454")
explore(operation:"context", task:"understand role-based-access-control/tests +10 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
