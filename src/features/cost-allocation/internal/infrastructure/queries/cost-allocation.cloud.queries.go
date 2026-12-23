/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST & BUDGET SQL QUERIES (D-07, DC-72)

 1. Role:
    - Named parameterized SQL constants for cloud_cost_records and cloud_budgets under schema cost_allocation.
 2. Invariants:
    - Zero inline SQL strings in services or adapters; zero inline comments below header.
*/
package queries

const FlowSelectCloudCostRecordsByWindow = `
SELECT id, tenant_id, usage_date::text, provider, account_id, connection_id,
       project_id, project_name, resource_id, provider_resource_id, resource_type,
       service_name, cost_minor, currency, export_source, last_billing_export_at
FROM cost_allocation.cloud_cost_records
WHERE tenant_id = $1
  AND usage_date >= $2::date
  AND usage_date <= $3::date
  AND ($4 = '' OR provider = $4)
ORDER BY usage_date ASC, provider ASC, id ASC`

const FlowSelectCloudBudgets = `
SELECT tenant_id, id, name, scope_type, scope_id, amount_minor, currency, period,
       thresholds, notification_channels, status, current_spend_minor,
       COALESCE(last_evaluated_at, created_at), version, created_at, updated_at
FROM cost_allocation.cloud_budgets
WHERE tenant_id = $1 AND ($2 = '' OR status = $2)
ORDER BY created_at DESC, id ASC`

const FlowSelectCloudBudgetByID = `
SELECT tenant_id, id, name, scope_type, scope_id, amount_minor, currency, period,
       thresholds, notification_channels, status, current_spend_minor,
       COALESCE(last_evaluated_at, created_at), version, created_at, updated_at
FROM cost_allocation.cloud_budgets
WHERE tenant_id = $1 AND id = $2`

const FlowInsertCloudBudget = `
INSERT INTO cost_allocation.cloud_budgets
    (tenant_id, id, name, scope_type, scope_id, amount_minor, currency, period,
     thresholds, notification_channels, status, current_spend_minor, last_evaluated_at, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11, $12, $13, 1)
RETURNING version, created_at, updated_at`

const FlowUpdateCloudBudgetCAS = `
UPDATE cost_allocation.cloud_budgets
SET name = $4, amount_minor = $5, currency = $6, thresholds = $7::jsonb,
    notification_channels = $8::jsonb, status = $9, current_spend_minor = $10,
    last_evaluated_at = $11, version = version + 1, updated_at = NOW()
WHERE tenant_id = $1 AND id = $2 AND version = $3
RETURNING version, created_at, updated_at`

const FlowDeleteCloudBudgetCAS = `
DELETE FROM cost_allocation.cloud_budgets
WHERE tenant_id = $1 AND id = $2 AND version = $3`

const FlowExistsCloudBudget = `
SELECT 1 FROM cost_allocation.cloud_budgets WHERE tenant_id = $1 AND id = $2`
