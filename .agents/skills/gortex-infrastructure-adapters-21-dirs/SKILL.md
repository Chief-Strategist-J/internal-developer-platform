---
name: gortex-infrastructure-adapters-21-dirs
description: "Work in the infrastructure/adapters +21 dirs area — 424 symbols across 30 files (72% cohesion)"
---

# infrastructure/adapters +21 dirs

424 symbols | 30 files | 72% cohesion

## When to Use

Use this skill when working on files in:
- ``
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
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/role-based-access-control/role-based-access-control.module.go`
- `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go`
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
| `` | slices, Errorf, NewRequestWithContext, Contains |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | writer, input, value, plan, isKnownIngestSignal, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | VPAMode, ReplicaWriter, SignalState |
| `src/features/cost-allocation/internal/contracts/cost-allocation.schema.go` | ruleSet, evaluateRequests, value, seen, evaluateLines, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | SourceKind, IdleSpread, AllocationInput, RunID, Lines, ... |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | t, closure@122, closure@134, closure@131, closure@119, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | previousWeight, ValidateRolloutPlan, step, previousWeight, validateCanarySteps, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go` | Metrics, WeightPct, CanaryStep, PauseDuration, StepIndex |
| `src/features/deployment-strategies/internal/infrastructure/adapters/postgres_repository.adapter.go` | err, err, ctx, stepsJSON, execInsertPlan |
| `src/features/disaster-recovery/internal/api/cli/v1/disaster-recovery.cli.handler.go` | ctx, err, resp, BodyJSON, doRequest, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | cfg, err, clusterID, namespace, backupID, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | OwnerRole, ProjectID, Action, DataBearing, Region, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.rules.go` | merged, val, ValidateRegionsSubset, guardMergedConfigValues, k, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | ownedProjects, res, allowedRegions, checkPlanResource, retention |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Enabled, SourceBackupPlan, TargetCluster, RestorePlanConfig, ConflictPolicy |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | Reason, OccurredAt, ID, TenantID, RBACAuditEvent, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | occurredAt, req, resp, doTicketRequest, ctx, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | jti, addr, RevokeSubject, subjectID, ctx, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | HealthCheck, ctx, base, err, resp, ... |
| `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go` | err, relayBatch, err, ev, events, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | InvalidationAckPort |
| `src/features/role-based-access-control/role-based-access-control.module.go` | timeout, cfg, buildRevocationRepo |
| `src/features/role-based-access-control/tests/role_based_access_control_integration_test.go` | err, revoked, testJTI, err, revoked, ... |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | err, quotaUsed, err, ctx, pqErr, ... |
| `src/infra/clients/backup/backup_generator.go` | cfg, validateRestorePlanConfig |
| `src/infra/clients/resilience/http_client.go` | maxHops, buildSameHostRedirectCheck, maxHops, targetHost, closure@56 |
| `src/infra/config/config.go` | Issuer, Address, KubernetesConfig, ServerConfig, Token, ... |
| `src/infra/config/config_test.go` | t, TestValidateConfigShortSecret, cfg, err, err, ... |
| `src/infra/db/db.pool.go` | scope, execErr, db, ctx, err, ... |
| `src/infra/db/db_test.go` | err, err, t, TestBuildSessionPreludeStatements_RejectsInvalidIdentifiers, stmts |

## Connected Communities

- **infrastructure/adapters +19 dirs** (15 cross-edges)
- **internal/contracts +44 dirs** (13 cross-edges)
- **gitops-reconciliation/tests +35 dirs** (13 cross-edges)
- **infrastructure/adapters +44 dirs** (8 cross-edges)
- **clients/cloudresource +14 dirs** (7 cross-edges)
- **infrastructure/adapters +37 dirs** (7 cross-edges)
- **infra/middleware +41 dirs** (6 cross-edges)
- **infrastructure/adapters +12 dirs · RecordError** (5 cross-edges)
- **rest/v1 +8 dirs** (4 cross-edges)
- **infrastructure/adapters +28 dirs · make** (4 cross-edges)
- **. +8 dirs · EncodeToString** (2 cross-edges)
- **self-service-provisioning/internal** (2 cross-edges)
- **internal/service +8 dirs** (2 cross-edges)
- **infrastructure/adapters +10 dirs** (2 cross-edges)
- **internal/contracts +14 dirs** (2 cross-edges)
- **cmd/idp +6 dirs** (2 cross-edges)
- **clients/gateway +16 dirs** (2 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **infrastructure/adapters +13 dirs** (1 cross-edges)
- **domain/rules +24 dirs** (1 cross-edges)
- **features/cost-allocation · compliantInput** (1 cross-edges)
- **infrastructure/adapters +27 dirs** (1 cross-edges)
- **infra/middleware +6 dirs** (1 cross-edges)
- **infra/db +6 dirs** (1 cross-edges)
- **app/bridges +19 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-571")
explore(operation:"context", task:"understand infrastructure/adapters +21 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
