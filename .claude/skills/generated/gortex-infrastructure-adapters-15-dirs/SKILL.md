---
name: gortex-infrastructure-adapters-15-dirs
description: "Work in the infrastructure/adapters +15 dirs area — 270 symbols across 24 files (65% cohesion)"
---

# infrastructure/adapters +15 dirs

270 symbols | 24 files | 65% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/features/autoscaling/internal/contracts/autoscaling.schema.go`
- `src/features/autoscaling/internal/contracts/autoscaling.types.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.schema.go`
- `src/features/cost-allocation/internal/contracts/cost-allocation.types.go`
- `src/features/cost-allocation/tests/cost-allocation_service_test.go`
- `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go`
- `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go`
- `src/features/environment-management/internal/contracts/environment-management.registry.types.go`
- `src/features/environment-management/internal/domain/rules/environment-management.terraform.go`
- `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go`
- `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go`
- `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go`
- `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go`
- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go`
- `src/infra/clients/backup/backup_generator.go`
- `src/infra/clients/backup/backup_test.go`
- `src/infra/clients/backup/types.go`
- `src/infra/config/config.go`
- `src/infra/config/config_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | PathEscape, Errorf, NewRequestWithContext |
| `src/features/autoscaling/internal/contracts/autoscaling.schema.go` | value, isKnownVPAMode, value, isKnownIngestSignal, value, ... |
| `src/features/autoscaling/internal/contracts/autoscaling.types.go` | VPAMode, SignalState, ReplicaWriter |
| `src/features/cost-allocation/internal/contracts/cost-allocation.schema.go` | value, EvaluateInputSchema, value, check, line, ... |
| `src/features/cost-allocation/internal/contracts/cost-allocation.types.go` | Lines, AllocationInput, SourceKind, PlatformCostCenter, IdleSpread, ... |
| `src/features/cost-allocation/tests/cost-allocation_service_test.go` | closure@131, closure@119, closure@121, closure@134, closure@118, ... |
| `src/features/deployment-strategies/internal/contracts/deployment-strategies.schema.go` | ValidateRolloutPlan, previousWeight, previousWeight, idx, step |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.cloud.adapter.go` | backupID, ctx, err, namespace, cfg, ... |
| `src/features/disaster-recovery/internal/infrastructure/adapters/disaster-recovery.gcp.adapter.go` | ExecuteRestorePlan, err, backupID, cfg, ctx, ... |
| `src/features/environment-management/internal/contracts/environment-management.registry.types.go` | DataBearing, Region, Address, TerraformPlanResource, ProjectID, ... |
| `src/features/environment-management/internal/domain/rules/environment-management.terraform.go` | retention, res, ownedProjects, allowedRegions, checkPlanResource |
| `src/features/kubernetes-workload-provisioning/internal/contracts/kubernetes-workload-provisioning.types.go` | Enabled, TargetCluster, ConflictPolicy, RestorePlanConfig, SourceBackupPlan |
| `src/features/role-based-access-control/internal/contracts/role-based-access-control.types.go` | Action, Reason, Decision, SubjectID, ID, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.audit.adapter.go` | jiraEndpoint, event, pagerDutyEndpoint, ticketID, HTTPBreakGlassTicketAdapter, ... |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.redis.repository.adapter.go` | ctx, subjectID, PublishInvalidation, closure@151 |
| `src/features/role-based-access-control/internal/infrastructure/adapters/role-based-access-control.sidecar.adapter.go` | err, err, base, ctx, HealthCheck, ... |
| `src/features/role-based-access-control/internal/infrastructure/lifecycle/role-based-access-control.audit-relay.lifecycle.go` | err, relayBatch, ev, ctx, err, ... |
| `src/features/role-based-access-control/internal/infrastructure/ports/role-based-access-control.repository.port.go` | BreakGlassTicketVerifierPort |
| `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go` | closure@40, Reserve, ctx, req |
| `src/infra/clients/backup/backup_generator.go` | cfg, err, APIVersion, conflictPolicy, Spec, ... |
| `src/infra/clients/backup/backup_test.go` | cfg, yamlOut, t, TestGenerateRestorePlanYAML_Success, err |
| `src/infra/clients/backup/types.go` | RestorePlanConfig, Name, SourceBackupPlan, TargetCluster, Namespace, ... |
| `src/infra/config/config.go` | AdminPort, TimeoutSeconds, ServerConfig, RedisConfig, AuthConfig, ... |
| `src/infra/config/config_test.go` | cfg, err, TestValidateConfigPortCollision, cfg, TestValidateConfigShortSecret, ... |

## Entry Points

- `src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go::PostgresProvisioningReservationAdapter.Reserve`

## Connected Communities

- **clients/certificates +40 dirs** (23 cross-edges)
- **app/bridges +42 dirs** (10 cross-edges)
- **role-based-access-control/tests +48 dirs** (9 cross-edges)
- **clients/cloudresource +24 dirs** (7 cross-edges)
- **. +12 dirs** (6 cross-edges)
- **rest/v1 +5 dirs · writeRegistryErr** (4 cross-edges)
- **internal/contracts +9 dirs** (3 cross-edges)
- **infrastructure/adapters +9 dirs** (3 cross-edges)
- **clients/kms +16 dirs** (3 cross-edges)
- **gitops-reconciliation/tests +27 dirs** (3 cross-edges)
- **infrastructure/adapters +41 dirs** (2 cross-edges)
- **infrastructure/adapters +16 dirs** (2 cross-edges)
- **app/bridges +30 dirs** (2 cross-edges)
- **. +9 dirs** (2 cross-edges)
- **infrastructure/adapters +13 dirs** (2 cross-edges)
- **domain/rules +26 dirs** (1 cross-edges)
- **clients/backup +1 dirs** (1 cross-edges)
- **cmd/idp +6 dirs** (1 cross-edges)
- **. +5 dirs · Read** (1 cross-edges)
- **features/deployment-strategies +17 dirs** (1 cross-edges)
- **features/cost-allocation · compliantInput** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-497")
explore(operation:"context", task:"understand infrastructure/adapters +15 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/features/self-service-provisioning/internal/infrastructure/adapters/self-service-provisioning.postgres.reservation.adapter.go::PostgresProvisioningReservationAdapter.Reserve"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
