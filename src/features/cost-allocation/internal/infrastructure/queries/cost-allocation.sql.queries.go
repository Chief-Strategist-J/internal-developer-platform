/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION SQL QUERIES (V.3 role 12, D-07)

1. Purpose:
   - Named, parameterized SQL constants FLOW_{VERB}_{ENTITY}_{CRITERIA}; no query strings live in services or adapters.
2. Invariants:
   - Every value is bound as a parameter, never concatenated. Every table is schema-qualified.
   - Zero inline comments below this header.
*/

package queries

const FlowInsertAllocationRunNew = `
INSERT INTO cost_allocation.allocation_runs
    (id, public_id, invoice_month, currency, source, state, rule_version, inputs_hash, result_hash,
     allocated_minor, invoice_minor, difference_minor, input_snapshot, result)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14::jsonb)`

const FlowInsertStatementLineNew = `
INSERT INTO cost_allocation.statement_lines
    (run_id, line_no, tenant_id, kind, service_id, cost_center, invoice_month, usage_month, cost_type,
     net_minor, currency, source_line_ids)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)`

const FlowSelectAllocationRunByID = `
SELECT input_snapshot, result FROM cost_allocation.allocation_runs WHERE id = $1`

const FlowUpdateAllocationRunStateCompareAndSet = `
UPDATE cost_allocation.allocation_runs
SET state = $3::text, result = jsonb_set(result, '{state}', to_jsonb($3::text))
WHERE id = $1 AND state = $2
RETURNING input_snapshot, result`

const FlowSelectPublishedStatementLinesByTenant = `
SELECT l.kind, l.tenant_id, l.service_id, l.cost_center, l.invoice_month, l.usage_month, l.cost_type, l.net_minor,
       l.currency, l.source_line_ids
FROM cost_allocation.statement_lines l
JOIN cost_allocation.allocation_runs r ON r.id = l.run_id
WHERE l.tenant_id = $1 AND r.state = 'PUBLISHED'
ORDER BY l.invoice_month DESC, l.run_id, l.line_no
LIMIT 100`

const FlowSelectAllocationRunExistsByID = `
SELECT 1 FROM cost_allocation.allocation_runs WHERE id = $1`

const FlowSetStatementScopePlatform = `SELECT set_config('app.statement_scope', 'platform', true)`

const FlowSetCurrentTenantCost = `SELECT set_config('app.current_tenant_id', $1, true)`

const FlowSelectTenantBillingAccount = `
SELECT billing_account_id FROM cost_allocation.tenant_billing_accounts WHERE tenant_id = $1 AND status = 'ACTIVE'`

const FlowUpsertTenantBillingAccount = `
INSERT INTO cost_allocation.tenant_billing_accounts (tenant_id, id, billing_account_id, currency, status)
VALUES ($1, $2, $3, 'USD', 'ACTIVE')
ON CONFLICT (tenant_id) DO UPDATE SET
    billing_account_id = EXCLUDED.billing_account_id,
    updated_at = NOW(),
    version = cost_allocation.tenant_billing_accounts.version + 1`
