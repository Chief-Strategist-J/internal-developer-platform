/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT POSTGRES SQL QUERIES

 1. Role:
    - Centralizes all parameterized SQL statements for the slo_management schema (SQL-0).
 2. Invariants:
    - Every query is tenant-scoped and uses optimistic version checks on mutable updates.
    - slo_evaluations and slo_monthly_scorecards are strictly INSERT-only.
    - Zero comments below package declaration.
*/
package queries

const (
	FlowSetCurrentTenant = `SELECT set_config('app.current_tenant_id', $1, true)`

	FlowUpsertTenantRef = `
INSERT INTO slo_management.tenant_ref (tenant_id, status, version, created_at, updated_at)
VALUES ($1, $2, 1, $3, $3)
ON CONFLICT (tenant_id) DO UPDATE
SET status = EXCLUDED.status`

	FlowEnsureTenantRef = `
INSERT INTO slo_management.tenant_ref (tenant_id, status) VALUES ($1, 'ACTIVE')
ON CONFLICT (tenant_id) DO NOTHING`

	FlowInsertSLODefinition = `
INSERT INTO slo_management.slo_definitions (
    tenant_id, id, public_id, service_name, namespace, owner_group, name,
    sli_kind, target_ppm, window_days, good_events_query, total_events_query,
    latency_threshold_ms, min_traffic_floor, min_absolute_error_count,
    freeze_mode, crd_family, status, spec_json, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)`

	FlowSelectSLODefinitionByID = `
SELECT tenant_id, id, public_id, service_name, namespace, owner_group, name,
       sli_kind, target_ppm, window_days, good_events_query, total_events_query,
       latency_threshold_ms, min_traffic_floor, min_absolute_error_count,
       freeze_mode, crd_family, status, version, created_at, updated_at, COALESCE(spec_json->>'description', '')
FROM slo_management.slo_definitions
WHERE tenant_id = $1 AND (id = $2 OR public_id = $2)`

	FlowSelectSLODefinitionByService = `
SELECT tenant_id, id, public_id, service_name, namespace, owner_group, name,
       sli_kind, target_ppm, window_days, good_events_query, total_events_query,
       latency_threshold_ms, min_traffic_floor, min_absolute_error_count,
       freeze_mode, crd_family, status, version, created_at, updated_at, COALESCE(spec_json->>'description', '')
FROM slo_management.slo_definitions
WHERE tenant_id = $1 AND service_name = $2 AND status <> 'RETIRED'
ORDER BY created_at DESC
LIMIT 1`

	FlowListSLODefinitions = `
SELECT tenant_id, id, public_id, service_name, namespace, owner_group, name,
       sli_kind, target_ppm, window_days, good_events_query, total_events_query,
       latency_threshold_ms, min_traffic_floor, min_absolute_error_count,
       freeze_mode, crd_family, status, version, created_at, updated_at, COALESCE(spec_json->>'description', '')
FROM slo_management.slo_definitions
WHERE tenant_id = $1 AND ($2 = '' OR service_name = $2) AND ($3 = '' OR status = $3) AND ($4 = '' OR id > $4)
ORDER BY id ASC
LIMIT $5`

	FlowUpdateSLOSpec = `
UPDATE slo_management.slo_definitions
SET target_ppm = $1, window_days = $2, spec_json = jsonb_set(spec_json, '{description}', to_jsonb($3::text)), version = version + 1, updated_at = $4
WHERE tenant_id = $5 AND id = $6 AND version = $7`

	FlowUpdateSLOStatus = `
UPDATE slo_management.slo_definitions
SET status = $1, version = version + 1, updated_at = $2
WHERE tenant_id = $3 AND id = $4 AND version = $5`

	FlowInsertEvaluation = `
INSERT INTO slo_management.slo_evaluations (
    tenant_id, id, public_id, slo_id, service_name, total_requests, consumed_errors,
    allowable_errors, sli_ppm, remaining_budget_ppm, long_1h_burn_milli, short_5m_burn_milli,
    long_6h_burn_milli, short_30m_burn_milli, slow_long_burn_milli, slow_short_burn_milli,
    low_volume_deferred, budget_state, burn_classification, evaluated_at, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`

	FlowSelectLatestEvaluationBySLO = `
SELECT tenant_id, id, public_id, slo_id, service_name, total_requests, consumed_errors,
       allowable_errors, sli_ppm, remaining_budget_ppm, long_1h_burn_milli, short_5m_burn_milli,
       long_6h_burn_milli, short_30m_burn_milli, slow_long_burn_milli, slow_short_burn_milli,
       low_volume_deferred, budget_state, burn_classification, evaluated_at, created_at
FROM slo_management.slo_evaluations
WHERE tenant_id = $1 AND slo_id = $2
ORDER BY evaluated_at DESC, created_at DESC
LIMIT 1`

	FlowSelectEvaluationBefore = `
SELECT tenant_id, id, public_id, slo_id, service_name, total_requests, consumed_errors,
       allowable_errors, sli_ppm, remaining_budget_ppm, long_1h_burn_milli, short_5m_burn_milli,
       long_6h_burn_milli, short_30m_burn_milli, slow_long_burn_milli, slow_short_burn_milli,
       low_volume_deferred, budget_state, burn_classification, evaluated_at, created_at
FROM slo_management.slo_evaluations
WHERE tenant_id = $1 AND slo_id = $2 AND evaluated_at < $3
ORDER BY evaluated_at DESC, created_at DESC
LIMIT 1`

	FlowSelectScorecardByMonth = `
SELECT tenant_id, id, public_id, period_month, service_count, met_count,
       breached_count, entries_json, generated_at, created_at
FROM slo_management.slo_monthly_scorecards
WHERE tenant_id = $1 AND period_month = $2
LIMIT 1`

	FlowInsertAlertDispatch = `
INSERT INTO slo_management.slo_alert_dispatches (
    tenant_id, id, public_id, slo_id, evaluation_id, idempotency_key,
    channel, severity, burn_rate_milli, sla_minutes, status, external_ref,
    last_error, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING`

	FlowSelectAlertDispatchByIdemp = `
SELECT tenant_id, id, public_id, slo_id, evaluation_id, idempotency_key,
       channel, severity, burn_rate_milli, sla_minutes, status, external_ref,
       last_error, version, created_at, updated_at
FROM slo_management.slo_alert_dispatches
WHERE tenant_id = $1 AND idempotency_key = $2`

	FlowUpdateAlertDispatch = `
UPDATE slo_management.slo_alert_dispatches
SET status = $1, external_ref = $2, last_error = $3, version = version + 1, updated_at = $4
WHERE tenant_id = $5 AND id = $6 AND version = $7`

	FlowInsertFreeze = `
INSERT INTO slo_management.error_budget_freezes (
    tenant_id, id, public_id, slo_id, service_name, freeze_mode,
    remaining_budget_ppm, status, reason, activated_at, recovered_at,
    version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`

	FlowSelectActiveFreezeBySLO = `
SELECT tenant_id, id, public_id, slo_id, service_name, freeze_mode,
       remaining_budget_ppm, status, reason, activated_at, recovered_at,
       version, created_at, updated_at
FROM slo_management.error_budget_freezes
WHERE tenant_id = $1 AND slo_id = $2 AND status = 'ACTIVE'
LIMIT 1`

	FlowRecoverFreeze = `
UPDATE slo_management.error_budget_freezes
SET status = 'RECOVERED', recovered_at = $1, version = version + 1, updated_at = $1
WHERE tenant_id = $2 AND id = $3 AND status = 'ACTIVE' AND version = $4`

	FlowInsertOverride = `
INSERT INTO slo_management.budget_overrides (
    tenant_id, id, public_id, slo_id, service_name, override_token_hash,
    approved_by, approver_role, justification, deployment_id, expires_at,
    consumed_at, status, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`

	FlowSelectOverrideByID = `
SELECT tenant_id, id, public_id, slo_id, service_name, override_token_hash,
       approved_by, approver_role, justification, deployment_id, expires_at,
       consumed_at, status, version, created_at, updated_at
FROM slo_management.budget_overrides
WHERE tenant_id = $1 AND id = $2`

	FlowSelectOverrideByHash = `
SELECT tenant_id, id, public_id, slo_id, service_name, override_token_hash,
       approved_by, approver_role, justification, deployment_id, expires_at,
       consumed_at, status, version, created_at, updated_at
FROM slo_management.budget_overrides
WHERE tenant_id = $1 AND override_token_hash = $2`

	FlowConsumeOverride = `
UPDATE slo_management.budget_overrides
SET status = 'CONSUMED', deployment_id = $3, consumed_at = $4, version = version + 1, updated_at = $4
WHERE tenant_id = $1 AND id = $2 AND status = 'ACTIVE' AND expires_at > $4 AND version = $5`

	FlowUpdateOverrideStatus = `
UPDATE slo_management.budget_overrides
SET status = $1, version = version + 1, updated_at = $2
WHERE tenant_id = $3 AND id = $4 AND version = $5`

	FlowInsertMonthlyScorecard = `
INSERT INTO slo_management.slo_monthly_scorecards (
    tenant_id, id, public_id, period_month, service_count, met_count,
    breached_count, entries_json, generated_at, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

	FlowListMonthlyScorecards = `
SELECT tenant_id, id, public_id, period_month, service_count, met_count,
       breached_count, entries_json, generated_at, created_at
FROM slo_management.slo_monthly_scorecards
WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
ORDER BY id ASC
LIMIT $3`

	FlowInsertOutboxEvent = `
INSERT INTO slo_management.slo_outbox_events (
    tenant_id, id, aggregate_type, aggregate_id, aggregate_version,
    event_type, schema_version, payload_json, occurred_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
)
