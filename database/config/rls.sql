-- Row-level security for the RBAC tenant tables (DC-72, DC-73, DC-74). Applied after the RBAC migrations and
-- database/migrations/20261212140000 (idp_shared helpers). ENABLE + FORCE, policy TO the feature's app role, and a
-- tenant expression that raises when app.tenant_id is unset (no missing_ok, no silent empty result).
-- rbac tenant_id columns are text, so the text helper is used; switch to idp_shared.current_tenant_id() once the column is uuid.

SELECT idp_shared.apply_tenant_isolation('role_based_access_control.rbac_user_bindings', ARRAY['svc_rbac']::name[], 'tenant_id', false);
SELECT idp_shared.apply_tenant_isolation('role_based_access_control.access_grants', ARRAY['svc_rbac']::name[], 'tenant_id', false);
SELECT idp_shared.apply_tenant_isolation('role_based_access_control.rbac_audit_outbox', ARRAY['svc_rbac']::name[], 'tenant_id', false);
