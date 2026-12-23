SELECT 'privileged delete/truncate remained on ' || t.tbl || ' for ' || r.rol AS violation
FROM (VALUES ('svc_slo_management'), ('svc_platform_worker')) AS r(rol)
CROSS JOIN (VALUES
    ('slo_management.tenant_ref'),
    ('slo_management.slo_definitions'),
    ('slo_management.slo_evaluations'),
    ('slo_management.slo_alert_dispatches'),
    ('slo_management.error_budget_freezes'),
    ('slo_management.budget_overrides'),
    ('slo_management.slo_monthly_scorecards'),
    ('slo_management.slo_outbox_events'),
    ('slo_management.processed_events')
) AS t(tbl)
WHERE has_table_privilege(r.rol, t.tbl, 'DELETE')
   OR has_table_privilege(r.rol, t.tbl, 'TRUNCATE')
UNION ALL
SELECT 'privileged delete/truncate remained on ' || t.tbl || ' for ' || r.rol AS violation
FROM (VALUES ('svc_service_templates'), ('svc_platform_worker')) AS r(rol)
CROSS JOIN (VALUES
    ('service_templates.tenant_ref'),
    ('service_templates.service_templates'),
    ('service_templates.template_instantiations'),
    ('service_templates.template_lineage'),
    ('service_templates.template_upgrade_prs'),
    ('service_templates.template_outbox_events')
) AS t(tbl)
WHERE has_table_privilege(r.rol, t.tbl, 'DELETE')
   OR has_table_privilege(r.rol, t.tbl, 'TRUNCATE')
UNION ALL
SELECT 'svc_slo_management still has UPDATE on slo_evaluations' AS violation
WHERE has_table_privilege('svc_slo_management', 'slo_management.slo_evaluations', 'UPDATE')
UNION ALL
SELECT 'platform.prune_expired_records missing pending_confirmation guard' AS violation
WHERE pg_get_functiondef('platform.prune_expired_records(integer)'::regprocedure) NOT ILIKE '%pending_confirmation%';
