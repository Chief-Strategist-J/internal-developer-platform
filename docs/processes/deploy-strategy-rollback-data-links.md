# Deploy, strategy and rollback links (data only)

Features never import each other. Links are soft id references validated at write time through bridges in `src/app/bridges/orchestrator__deployrun.bridge.go`, wired in `src/app/compose.go` with lazy providers (strategies and rollback are built before the orchestrator).

## Keys
| Column | Table | Meaning |
|---|---|---|
| `deploy_run_id` | `deployment_strategies.rollout_executions` | run this rollout executes (derives workload and target image) |
| `deploy_run_id`, `image_digest` | `automated_rollback.rollback_events` | run being rolled back; digest of the target run |
| `strategy_id` | `deployment_orchestrator.deployment_runs` | strategies plan the run used; `strategy` text is derived from the plan kind |
| `rolled_back_from_run_id`, `rollback_reason` | `deployment_orchestrator.deployment_runs` | set on a rollback run |

## Ports and bridges
- strategies `DeployRunLookupPort` <- `StrategiesDeployRunBridge` <- orchestrator `DeployRunProvider`
- rollback `DeployHistoryPort` <- `RollbackDeployHistoryBridge` <- orchestrator `DeployRunProvider` (previous READY run, same tenant, service, environment)
- orchestrator `StrategyPlanPort` <- `OrchestratorStrategyPlanBridge` <- strategies `PlanLookupProvider`

## Endpoints
- `GET /api/v1/automated-rollback/rollbacks/targets?deployRunId=`
- `POST /api/v1/deployments/{id}/rollback` body `{"reason": "..."}`; 201 new run, 200 existing (idempotent), 422 no previous good run (DO-RB-01)
- trigger/preflight (rollback) and start rollout (strategies) accept `deployRunId`; typed values that disagree give 422 (RB-14, DS-02); unknown or cross-tenant run gives 422 (RB-13, DS-01)

## Migrations (sort after 20261215110100)
20261215130000/130100 rollback; 131000/131100 strategies; 132000/132100 orchestrator; 133000 strategy_catalog; 134000 rollback_reasons.

## Seeds
Reference rows are loaded by data migrations 20261215135000_seed_strategy_catalog and 20261215135100_seed_rollback_reasons (idempotent upserts by natural key, down deletes only the seeded keys). There is no separate seed script.
