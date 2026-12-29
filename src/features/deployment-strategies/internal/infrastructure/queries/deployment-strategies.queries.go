/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED SQL QUERIES (V.3 role 05, Invariant C)

1. Purpose:
   - Centralizes all SQL statements for deployment_strategies schema.
   - Fully qualified table references; parameterized queries to eliminate injection.
2. Invariants:
   - Zero inline comments below this header.
*/

package queries

const (
	QueryInsertPlan = `
INSERT INTO deployment_strategies.rollout_plans (
    id, public_id, tenant_id, name, strategy_type, steps, failure_threshold, correlation_id, version, created_at, updated_at, replicas, min_samples
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW(), $10, $11);`

	QueryGetPlanByID = `
SELECT id, public_id, tenant_id, name, strategy_type, steps, failure_threshold, correlation_id, version, created_at, updated_at, replicas, min_samples
FROM deployment_strategies.rollout_plans
WHERE tenant_id = $1 AND id = $2;`

	QueryListPlansByTenant = `
SELECT id, public_id, tenant_id, name, strategy_type, steps, failure_threshold, correlation_id, version, created_at, updated_at, replicas, min_samples
FROM deployment_strategies.rollout_plans
WHERE tenant_id = $1
ORDER BY created_at ASC, id ASC
LIMIT 100;`

	QueryListPlansPageByTenant = `
SELECT id, public_id, tenant_id, name, strategy_type, steps, failure_threshold, correlation_id, version, created_at, updated_at, replicas, min_samples
FROM deployment_strategies.rollout_plans
WHERE tenant_id = $1 AND ($2 = '' OR (created_at, id) > (SELECT c.created_at, c.id FROM deployment_strategies.rollout_plans c WHERE c.tenant_id = $1 AND c.id = $2))
ORDER BY created_at ASC, id ASC
LIMIT $3;`

	QueryInsertExecution = `
INSERT INTO deployment_strategies.rollout_executions (
    id, public_id, tenant_id, plan_id, workload_id, target_image, status, current_step_index, current_weight_pct, error_message, correlation_id, version, created_at, updated_at, deploy_run_id, app_public_id, environment, namespace, cluster_public_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW(), $13,
    NULLIF($14, ''), NULLIF($15, ''), NULLIF($16, ''), NULLIF($17, ''));`

	QueryGetExecutionByID = `
SELECT id, public_id, tenant_id, plan_id, workload_id, target_image, status, current_step_index, current_weight_pct, error_message, correlation_id, version, created_at, updated_at, deploy_run_id,
    COALESCE(app_public_id, ''), COALESCE(environment, ''), COALESCE(namespace, ''), COALESCE(cluster_public_id, '')
FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1 AND id = $2;`

	QueryListExecutionsByTenant = `
SELECT id, public_id, tenant_id, plan_id, workload_id, target_image, status, current_step_index, current_weight_pct, error_message, correlation_id, version, created_at, updated_at, deploy_run_id,
    COALESCE(app_public_id, ''), COALESCE(environment, ''), COALESCE(namespace, ''), COALESCE(cluster_public_id, '')
FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1
ORDER BY created_at ASC, id ASC
LIMIT 100;`

	QueryListExecutionsPageByTenant = `
SELECT id, public_id, tenant_id, plan_id, workload_id, target_image, status, current_step_index, current_weight_pct, error_message, correlation_id, version, created_at, updated_at, deploy_run_id,
    COALESCE(app_public_id, ''), COALESCE(environment, ''), COALESCE(namespace, ''), COALESCE(cluster_public_id, '')
FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1 AND ($2 = '' OR (created_at, id) > (SELECT c.created_at, c.id FROM deployment_strategies.rollout_executions c WHERE c.tenant_id = $1 AND c.id = $2))
ORDER BY created_at ASC, id ASC
LIMIT $3;`

	QueryGetActiveExecutionForWorkload = `
SELECT id, public_id, tenant_id, plan_id, workload_id, target_image, status, current_step_index, current_weight_pct, error_message, correlation_id, version, created_at, updated_at, deploy_run_id,
    COALESCE(app_public_id, ''), COALESCE(environment, ''), COALESCE(namespace, ''), COALESCE(cluster_public_id, '')
FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1 AND workload_id = $2 AND status NOT IN ('COMPLETED', 'ABORTED')
LIMIT 1;`

	QueryUpdateExecutionStatus = `
UPDATE deployment_strategies.rollout_executions
SET status = $1,
    current_step_index = $2,
    current_weight_pct = $3,
    error_message = $4,
    version = version + 1,
    updated_at = NOW()
WHERE tenant_id = $5 AND id = $6 AND version = $7;`

	QueryInsertAnalysisRun = `
INSERT INTO deployment_strategies.rollout_analysis_runs (
    id, public_id, tenant_id, execution_id, metric_name, query, measured_value, threshold_value, verdict, correlation_id, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW());`
)
