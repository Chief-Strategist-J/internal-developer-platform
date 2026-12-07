# Cost Allocation: Failure Modes & Recovery Catalog

> Covers `cost_allocation.tenant_billing_accounts` durability (`20261207152500`) and fail-closed cross-feature `EnvCostBridge` failure cases (`2026-12-07`, Issue `#138`).

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **CA-BILL-01** | `EnvCostBridge` provider nil or kill-switched | App wiring omitted `CostBridgeProvider` or `SetDisabled(true)` engaged | `ResolveTenantBillingAccount` fails closed immediately; adopted environments quarantine as `ADOPTION_BLOCKED`. | Re-enable bridge / verify `CostAllocationModule.BridgeProvider()` wiring in composition root; re-audit via `:re-audit`. | P1 |
| **CA-BILL-02** | Missing or `SUSPENDED` tenant billing record | Tenant never onboarded into `cost_allocation.tenant_billing_accounts` or account suspended | Project adoption blocked (`tenant_billing_account_missing` or `billing:account_mismatch`). | Upsert active record for `tenant_id` in `cost_allocation.tenant_billing_accounts`, then call `:re-audit`. | P1 |
| **CA-BILL-03** | Cross-feature hop deadline exceeded (`> 2s`) | Postgres pool contention or caller deadline exhausted (`I-04`) | Hop cancels deterministically at `min(callerDeadline, 2s)`; OTel span records error once without duplicate logs. | Inspect DB latency on `ca_billing_tenant_isolation`; verify `app.current_tenant_id` / `app.statement_scope` RLS index usage. | P2 |
| **CA-BILL-04** | Unauthorized cross-tenant billing write | Session lacks `app.statement_scope = 'platform'` or attempts cross-tenant read | PostgreSQL `FORCE ROW LEVEL SECURITY` policy rejects read/write at storage boundary (`DC-72`). | Use sanctioned platform-scoped billing admin workflow; never bypass RLS session variables. | P1 |
