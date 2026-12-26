SELECT 'outbox attempts column missing on ' || want.s || '.' || want.t AS violation
FROM (VALUES ('cost_allocation', 'outbox'), ('environment_management', 'outbox'), ('identity_integration', 'identity_outbox'), ('image_security', 'outbox'), ('incident_management', 'outbox'), ('kubernetes_workload_provisioning', 'cluster_outbox_events'), ('policy_as_code', 'outbox'), ('self_service_provisioning', 'outbox'), ('service_catalog', 'outbox'), ('service_templates', 'template_outbox_events'), ('slo_management', 'slo_outbox_events'), ('deployment_orchestrator', 'outbox')) AS want(s, t)
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns c
    WHERE c.table_schema = want.s AND c.table_name = want.t AND c.column_name = 'attempts'
);
