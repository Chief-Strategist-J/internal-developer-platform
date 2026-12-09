-- migration:      20261209140000 (down)
-- reversible:     NO (forward-only)
-- Security hardening (strict tenant RLS, FORCE RLS, platform-scope GUC) is intentionally never relaxed.
-- Only the non-empty tenant checks may be dropped.
SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE environment_management.environments DROP CONSTRAINT IF EXISTS em_environments_tenant_ref_ck;
ALTER TABLE environment_management.ephemeral_previews DROP CONSTRAINT IF EXISTS em_previews_tenant_ref_ck;
ALTER TABLE environment_management.promotions DROP CONSTRAINT IF EXISTS em_promotions_tenant_ref_ck;
ALTER TABLE environment_management.operation_ledger DROP CONSTRAINT IF EXISTS em_op_ledger_tenant_ref_ck;
ALTER TABLE environment_management.outbox DROP CONSTRAINT IF EXISTS em_outbox_tenant_ref_ck;
ALTER TABLE environment_management.cross_env_flows DROP CONSTRAINT IF EXISTS em_flows_tenant_ref_ck;
ALTER TABLE environment_management.access_requests DROP CONSTRAINT IF EXISTS em_access_requests_tenant_ref_ck;
