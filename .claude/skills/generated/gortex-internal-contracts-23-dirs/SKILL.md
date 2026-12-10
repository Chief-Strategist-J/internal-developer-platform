---
name: gortex-internal-contracts-23-dirs
description: "Work in the internal/contracts +23 dirs area — 491 symbols across 32 files (71% cohesion)"
---

# internal/contracts +23 dirs

491 symbols | 32 files | 71% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:golang.org/x/oauth2/google`
- `src/cmd/idp/gcp_bootstrap.go`
- `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go`
- `src/features/autoscaling/internal/contracts/autoscaling.schema.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.schema.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/tests/cost-allocation_service_test.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go`
- `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go`
- `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/rules/environment-management.rules.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go`
- `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go`
- `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go`
- `src/infra/clients/backup/backup_generator.go`
- `src/infra/clients/resilience/http_client.go`
- `src/infra/config/config.go`
- `src/infra/config/config_test.go`
- `src/infra/db/db.pool.go`
- `src/infra/db/db_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Errorf |
| `external-call::dep:golang.org/x/oauth2/google` | golang.org/x/oauth2/google |
| `src/cmd/idp/gcp_bootstrap.go` | ts, dryRun, tok, resolveCLIAdminToken, cfgErr, ... |
| `src/features/automated-rollback/internal/contracts/automated-rollback.settings.go` | isStr, dst, it, ok, items, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | evaluateIngestion, isKnownVPAMode, evaluateEnums, input, plan, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | SignalState, VPAMode, ReplicaWriter |
| `src/features/cost-allocation/internal/contracts/cost-allocation.schema.go` | input, checks, input, isKnownIdleSpread, evaluateIdentity, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | RuleSets, Lines, Invoice, ExportGapDays, Projects, ... |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | name, closure@118, closure@130, mutations, closure@126, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | validateCanarySteps, plan, ValidateRolloutPlan, previousWeight, step, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | CorrelationID, ID, StepIndex, Steps, PauseDuration, ... |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | execUpdateExecutionStatus, err, plan, ctx, args, ... |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | URL, req, err, respBytes, req, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | ExecuteRestorePlan, backupID, clusterID, ctx, err, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | TerraformPlanResource, ProjectID, Roles, Address, DataBearing, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | literals, matchesProtectedLiteral, merged, allowedFlowTargets, v, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | retention, allowedTargets, res, files, secretMarkers, ... |
| `src/features/infrastructure-as-code/internal/domain/rules/infrastructure-as-code.generate.rules.go` | v, raw, doc, run, mods, ... |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | ID, TenantID, Resource, Decision, Reason, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | sum, err, ctx, ctx, ctx, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | ctx, RevokeJTI, subjectID, jti, closure@139, ... |
| `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go` | relayBatch, ctx, closure@99 |
| `src/features/self-service-provisioning/internal/contracts/self-service-provisioning.types.go` | RawName, TenantID, Status, NormalizedName, TTLSeconds, ... |
| `src/features/self-service-provisioning/internal/domain/rules/self-service-provisioning.rules.go` | req, req, quotaUsed, ipUsed, ValidateCapacityReservation, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.memory.reservation.adapter.go` | ipUsed, ctx, ttl, buildReservationRecord, quotaUsed, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | err, insertReservationTx, err, tx, req, ... |
| `src/infra/clients/backup/backup_generator.go` | cfg, validateRestorePlanConfig |
| `src/infra/clients/resilience/http_client.go` | closure@56, maxHops, targetHost, buildSameHostRedirectCheck, maxHops |
| `src/infra/config/config.go` | SentinelAddrs, validatePortConfig, item, err, ArgoCDConfig, ... |
| `src/infra/config/config_test.go` | err, err, cfg, cfg, t, ... |
| `src/infra/db/db.pool.go` | ident, ValidateIdentifier, err, stmts, err, ... |
| `src/infra/db/db_test.go` | TestBuildSessionPreludeStatements_RejectsInvalidIdentifiers, stmts, err, t, err |

## Connected Communities

- **infrastructure/adapters +59 dirs** (17 cross-edges)
- **gitops-reconciliation/tests +44 dirs** (15 cross-edges)
- **infrastructure/adapters +23 dirs** (11 cross-edges)
- **infrastructure/adapters +41 dirs** (7 cross-edges)
- **infrastructure/adapters +7 dirs** (7 cross-edges)
- **infrastructure/adapters +26 dirs** (6 cross-edges)
- **gitops-reconciliation/tests +15 dirs** (6 cross-edges)
- **infra/middleware +32 dirs** (6 cross-edges)
- **internal/contracts +15 dirs** (6 cross-edges)
- **automated-rollback/tests +38 dirs** (5 cross-edges)
- **rest/v1 +14 dirs** (5 cross-edges)
- **infrastructure/adapters +68 dirs** (4 cross-edges)
- **kubernetes-workload-provisioning/tests +18 dirs** (3 cross-edges)
- **infrastructure/adapters +39 dirs** (3 cross-edges)
- **cmd/idp +6 dirs** (3 cross-edges)
- **app/bridges +46 dirs** (2 cross-edges)
- **. +7 dirs** (2 cross-edges)
- **role-based-access-control/tests +12 dirs** (2 cross-edges)
- **internal/infrastructure · withFeatureTx** (1 cross-edges)
- **infrastructure/adapters +16 dirs · NewDownstreamUnavailableError** (1 cross-edges)
- **environment-management/tests +28 dirs** (1 cross-edges)
- **cmd/idp +4 dirs** (1 cross-edges)
- **features/cost-allocation · compliantInput** (1 cross-edges)
- **infra/observability +27 dirs** (1 cross-edges)
- **google +9 dirs** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **infra/db +7 dirs** (1 cross-edges)
- **infrastructure/adapters +11 dirs · RunTraced** (1 cross-edges)
- **. +4 dirs** (1 cross-edges)
- **rest/v1 +4 dirs · writeRegistryErr** (1 cross-edges)
- **infrastructure/adapters +1 dirs · BeginFeatureTx** (1 cross-edges)
- **infrastructure/adapters +9 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-745")
explore(operation:"context", task:"understand internal/contracts +23 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
