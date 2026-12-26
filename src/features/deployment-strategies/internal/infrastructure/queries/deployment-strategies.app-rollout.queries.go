/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT QUERIES

  - Keyset pages over (time, id); events are written in the same transaction as the change they record.
*/
package queries

const appRolloutColumns = `
SELECT id, app_public_id, plan_id, COALESCE(environment, ''), COALESCE(cluster_public_id, ''), COALESCE(namespace, ''),
       workload_id, target_image, status, current_step_index, current_weight_pct, error_message, version, created_at, updated_at
FROM deployment_strategies.rollout_executions`

const QueryGetAppRollout = appRolloutColumns + `
WHERE tenant_id = $1 AND app_public_id = $2 AND id = $3;`

const QueryListAppRollouts = appRolloutColumns + `
WHERE tenant_id = $1 AND app_public_id = $2
  AND ($3 = '' OR (created_at, id) > (SELECT c.created_at, c.id FROM deployment_strategies.rollout_executions c WHERE c.tenant_id = $1 AND c.id = $3))
ORDER BY created_at ASC, id ASC
LIMIT $4;`

const (
	QueryListRolloutMetrics = `
SELECT public_id, metric_name, measured_value, threshold_value, verdict, created_at
FROM deployment_strategies.rollout_analysis_runs
WHERE tenant_id = $1 AND execution_id = $2
  AND ($3 = '' OR (created_at, public_id) > (SELECT c.created_at, c.public_id FROM deployment_strategies.rollout_analysis_runs c WHERE c.tenant_id = $1 AND c.public_id = $3))
ORDER BY created_at ASC, public_id ASC
LIMIT $4;`

	QueryListRolloutEvents = `
SELECT public_id, event_type, COALESCE(from_status, ''), to_status, weight_pct, detail, actor_id, occurred_at
FROM deployment_strategies.rollout_events
WHERE tenant_id = $1 AND execution_id = $2
  AND ($3 = '' OR (occurred_at, public_id) > (SELECT c.occurred_at, c.public_id FROM deployment_strategies.rollout_events c WHERE c.tenant_id = $1 AND c.public_id = $3))
ORDER BY occurred_at ASC, public_id ASC
LIMIT $4;`

	QueryRolloutHostOwned = `
SELECT EXISTS (SELECT 1 FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1 AND namespace = $2 AND workload_id = $3 AND status NOT IN ('COMPLETED', 'ABORTED'));`

	QueryInsertStartedEvent = `
INSERT INTO deployment_strategies.rollout_events (tenant_id, id, public_id, execution_id, event_type, to_status, weight_pct, actor_id)
VALUES ($1, $2, $3, $4, 'STARTED', $5, $6, $7);`

	QueryInsertChangeEvent = `
INSERT INTO deployment_strategies.rollout_events (tenant_id, id, public_id, execution_id, event_type, from_status, to_status, weight_pct, detail, actor_id)
SELECT tenant_id, $3, $4, id, CASE WHEN status = $5 THEN 'TRAFFIC_CHANGED' ELSE 'STATUS_CHANGED' END, status, $5, $6, left($7, 1024), $8
FROM deployment_strategies.rollout_executions
WHERE tenant_id = $1 AND id = $2 AND version = $9;`
)
