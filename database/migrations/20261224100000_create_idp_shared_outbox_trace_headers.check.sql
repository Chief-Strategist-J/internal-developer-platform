SELECT 'outbox trace default missing on ' || want.s || '.' || want.t AS violation
FROM (VALUES ('cost_allocation', 'outbox'), ('service_templates', 'template_outbox_events'), ('incident_management', 'outbox'), ('image_security', 'outbox'), ('self_service_provisioning', 'outbox'), ('slo_management', 'slo_outbox_events'), ('deployment_orchestrator', 'outbox'), ('gitops_reconciliation', 'gitops_outbox_events'), ('role_based_access_control', 'rbac_audit_outbox')) AS want(s, t)
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns c
    WHERE c.table_schema = want.s AND c.table_name = want.t AND c.column_name = 'headers'
      AND c.column_default LIKE '%app.traceparent%'
);
