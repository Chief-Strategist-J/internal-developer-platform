---
name: gortex-role-based-access-control-tests-12-dirs
description: "Work in the role-based-access-control/tests +12 dirs area — 713 symbols across 27 files (75% cohesion)"
---

# role-based-access-control/tests +12 dirs

713 symbols | 27 files | 75% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/tests/environment_management_test_doubles_test.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go`
- `src/features/role-based-access-control/internal/service/role-based-access-control.service.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_authorizer_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go`
- `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go`
- `src/infra/clients/resilience/deadline.go`
- `src/infra/clients/resilience/executor.go`
- `src/infra/middleware/http_chain.middleware.go`
- `src/infra/middleware/rbac.middleware.go`
- `src/shared/kernel/capabilities/authz/authz.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | New, Until, list, EqualFold, delete |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | ValidateFlowCreation, sourceClass, req, targetClass |
| `src/features/environment-management/tests/environment_management_test_doubles_test.go` | RevokeFlowControls, flow |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.schema.go` | IdempotencyKey, SubjectID, SubjectID, Version, SubjectID, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | ChangeFreezeActive, TargetNamespace, EvaluationResult, GlobalAuthorityDown, BreakGlass, ... |
| `src/features/role-based-access-control/internal/domain/rules/role-based-access-control.rules.go` | checkEffectivePermissionAndABAC, res, now, resourceMatch, hour, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | mu, NewMemoryRBACAuditOutboxAdapter, MemoryRBACAuditOutboxAdapter, events |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.jwt.repository.adapter.go` | secret, issuer, issuer, NewJWTTokenVerifierAdapter |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.memory.repository.adapter.go` | tenantID, id, ctx, mu, BindUserRole, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.postgres.repository.adapter.go` | NewPostgresRBACAdapter, pool |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | RBACAuditOutboxPort, AccessGrantRepositoryPort |
| `src/features/role-based-access-control/internal/service/role-based-access-control.authz.provider.service.go` | ctx, targetTenantID, bg, AuthenticateAndAuthorizeHTTP, buildCheckEvalRequest, ... |
| `src/features/role-based-access-control/internal/service/role-based-access-control.service.go` | decisionLabel, closure@708, res, ctx, verifier, ... |
| `src/features/role-based-access-control/role-based-access-control.module.go` | cfg, buildRBACService, outbox, siemEmitter, rbacPostgres, ... |
| `src/features/role-based-access-control/tests/role-based-access-control_phase3_test.go` | deniedRes, res, res, svc, report, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_authorizer_test.go` | portErr, revocation, t, dec, dec, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_e2e_test.go` | authed, token, TestRoleBasedAccessControlE2E_ErrorSpanRecording, ctx, TestRoleBasedAccessControlE2E_IngressEnforcesABACFreeze, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go` | binding, ctx, t, tenantID, bindingRepo, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_performance_test.go` | err, revocation, verifier, ctx, grantRepo, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_policy_test.go` | mockRBACOutbox, svc, memOutbox, ctx, fail, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_rules_test.go` | now, tests, tc, t, closure@108, ... |
| `src/features/role-based-access-control/tests/role_based_access_control_scenario_test.go` | bindingRepo, err, err, revocation, TestRoleBasedAccessControlScenario_JITLifecycleAndRevocation, ... |
| `src/infra/clients/resilience/deadline.go` | connectTimeout, ok, margin, deadline, ValidateDeadlineBudget, ... |
| `src/infra/clients/resilience/executor.go` | prepareExecution, release, err, acquired, ctx |
| `src/infra/middleware/http_chain.middleware.go` | hdrVer, matchesPathAPIVersion, r |
| `src/infra/middleware/rbac.middleware.go` | targetTenant, err, r, ttlSeconds, ageSec, ... |
| `src/shared/kernel/capabilities/authz/authz.go` | RequireStepUpMFA, TargetTenantID, Resource, CheckRequest, BreakGlassApproved, ... |

## Connected Communities

- **gitops-reconciliation/tests +44 dirs** (26 cross-edges)
- **infrastructure/adapters +68 dirs** (23 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (20 cross-edges)
- **environment-management/tests +28 dirs** (16 cross-edges)
- **infrastructure/adapters +59 dirs** (16 cross-edges)
- **infrastructure/adapters +41 dirs** (16 cross-edges)
- **infrastructure/adapters +39 dirs** (14 cross-edges)
- **rest/v1 +14 dirs** (10 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (9 cross-edges)
- **infra/observability +27 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +16 dirs** (5 cross-edges)
- **internal/contracts +23 dirs** (5 cross-edges)
- **app/bridges +46 dirs** (4 cross-edges)
- **features/role-based-access-control · EvaluateAuthorization** (3 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (3 cross-edges)
- **automated-rollback/tests +38 dirs** (3 cross-edges)
- **infrastructure/adapters +23 dirs** (2 cross-edges)
- **infrastructure/adapters +9 dirs** (2 cross-edges)
- **infrastructure/adapters +16 dirs · NewHTTPClient** (2 cross-edges)
- **cmd/idp +6 dirs** (2 cross-edges)
- **infra/middleware +32 dirs** (2 cross-edges)
- **infrastructure/adapters +33 dirs** (2 cross-edges)
- **clients/resilience · TestBulkheadSaturation** (1 cross-edges)
- **infrastructure/adapters +7 dirs** (1 cross-edges)
- **features/role-based-access-control · TestEvaluateEBPFHookEnforcement** (1 cross-edges)
- **clients/resilience · runAttemptLoop** (1 cross-edges)
- **. +2 dirs · applyIntEnvOverrides** (1 cross-edges)
- **role-based-access-control/internal** (1 cross-edges)
- **internal/contracts +19 dirs** (1 cross-edges)
- **. +6 dirs · VerifyWebhookHMAC** (1 cross-edges)
- **cmd/idp +4 dirs** (1 cross-edges)
- **internal/contracts +8 dirs** (1 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-570")
explore(operation:"context", task:"understand role-based-access-control/tests +12 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
