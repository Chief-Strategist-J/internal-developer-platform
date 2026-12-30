-- migration:      20261229100400
-- description:    harden RLS fail-closed tenant isolation, cross-tenant role gates, missing RLS tables, SECURITY DEFINER search_path, and ON DELETE RESTRICT FKs
-- author:         platform-core
-- date:           2026-12-29T10:04:00Z
-- reversible:     PARTIAL (ON DELETE RESTRICT is forward-only per DC-18)
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_id() RETURNS uuid
LANGUAGE plpgsql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_tenant text := COALESCE(NULLIF(current_setting('app.current_tenant_id', true), ''), current_setting('app.tenant_id'));
BEGIN
    IF v_tenant IS NULL OR btrim(v_tenant) = '' THEN
        RAISE EXCEPTION 'tenant context missing: app.current_tenant_id is empty' USING ERRCODE = '22023';
    END IF;
    RETURN v_tenant::uuid;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_text() RETURNS text
LANGUAGE plpgsql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_tenant text := COALESCE(NULLIF(current_setting('app.current_tenant_id', true), ''), current_setting('app.tenant_id'));
BEGIN
    IF v_tenant IS NULL OR btrim(v_tenant) = '' THEN
        RAISE EXCEPTION 'tenant context missing: app.current_tenant_id is empty' USING ERRCODE = '22023';
    END IF;
    RETURN v_tenant;
END;
$$;

CREATE OR REPLACE FUNCTION idp_shared.is_platform_worker() RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$
    SELECT pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')
       AND current_setting('app.statement_scope', true) = 'platform'
$$;

GRANT EXECUTE ON FUNCTION idp_shared.current_tenant_id() TO PUBLIC;
GRANT EXECUTE ON FUNCTION idp_shared.current_tenant_text() TO PUBLIC;
GRANT EXECUTE ON FUNCTION idp_shared.is_platform_worker() TO PUBLIC;

ALTER FUNCTION platform.prune_expired_records(INT) SET search_path = pg_catalog, platform, pg_temp;
ALTER FUNCTION platform.offboard_tenant(TEXT, INT) SET search_path = pg_catalog, platform, pg_temp;

GRANT USAGE ON SCHEMA platform TO svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON platform.idempotency_record TO svc_platform_worker;
GRANT USAGE ON SCHEMA disaster_recovery TO svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA disaster_recovery TO svc_platform_worker;
GRANT USAGE ON SCHEMA mesh TO svc_platform_worker;
GRANT SELECT ON mesh.platform_settings TO svc_platform_worker;
GRANT USAGE ON SCHEMA image_security TO svc_image_security, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE ON image_security.tenant_ref TO svc_image_security, svc_platform_worker;
GRANT USAGE ON SCHEMA identity_integration TO svc_identity_integration, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE ON identity_integration.tenant_ref TO svc_identity_integration, svc_platform_worker;

DO $$
DECLARE
    fk RECORD;
BEGIN
    FOR fk IN
        SELECT n.nspname AS sch, cls.relname AS tbl, c.conname
        FROM pg_constraint c
        JOIN pg_class cls ON cls.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = cls.relnamespace
        WHERE c.contype = 'f'
          AND c.confdeltype = 'c'
          AND (
              (n.nspname = 'role_based_access_control' AND cls.relname = 'rbac_user_bindings')
              OR (n.nspname = 'image_security' AND cls.relname = 'image_scan_transitions')
              OR (n.nspname = 'environment_management' AND cls.relname = 'project_onboarding_transitions')
          )
    LOOP
        EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT IF EXISTS %I', fk.sch, fk.tbl, fk.conname);
    END LOOP;
END $$;

ALTER TABLE role_based_access_control.rbac_user_bindings
    DROP CONSTRAINT IF EXISTS rbac_user_bindings_role_name_fk,
    ADD CONSTRAINT rbac_user_bindings_role_name_fk
        FOREIGN KEY (role_name) REFERENCES role_based_access_control.rbac_roles(name) ON DELETE RESTRICT NOT VALID;
ALTER TABLE role_based_access_control.rbac_user_bindings
    VALIDATE CONSTRAINT rbac_user_bindings_role_name_fk;

ALTER TABLE image_security.image_scan_transitions
    DROP CONSTRAINT IF EXISTS is_trans_scan_fk,
    ADD CONSTRAINT is_trans_scan_fk
        FOREIGN KEY (scan_id) REFERENCES image_security.image_scans(id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE image_security.image_scan_transitions
    VALIDATE CONSTRAINT is_trans_scan_fk;

ALTER TABLE environment_management.project_onboarding_transitions
    DROP CONSTRAINT IF EXISTS em_trans_project_fk,
    ADD CONSTRAINT em_trans_project_fk
        FOREIGN KEY (project_record_id) REFERENCES environment_management.tenant_projects(id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE environment_management.project_onboarding_transitions
    VALIDATE CONSTRAINT em_trans_project_fk;

ALTER TABLE service_catalog.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_catalog.outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS service_catalog_outbox_tenant_isolation ON service_catalog.outbox;
CREATE POLICY service_catalog_outbox_tenant_isolation ON service_catalog.outbox
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);

ALTER TABLE identity_integration.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_tenant_ref_tenant ON identity_integration.tenant_ref;
CREATE POLICY p_id_tenant_ref_tenant ON identity_integration.tenant_ref
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);

ALTER TABLE image_security.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_is_tenant_ref_tenant ON image_security.tenant_ref;
CREATE POLICY p_is_tenant_ref_tenant ON image_security.tenant_ref
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('deployment_strategies', 'outbox'),
        ('deployment_strategies', 'processed_events'),
        ('disaster_recovery', 'outbox'),
        ('disaster_recovery', 'processed_events'),
        ('gitops_reconciliation', 'outbox'),
        ('gitops_reconciliation', 'processed_events'),
        ('kubernetes_workload_provisioning', 'outbox'),
        ('kubernetes_workload_provisioning', 'processed_events'),
        ('platform_regime', 'outbox'),
        ('platform_regime', 'processed_events'),
        ('policy_as_code', 'processed_events'),
        ('role_based_access_control', 'outbox'),
        ('role_based_access_control', 'processed_events'),
        ('self_service_provisioning', 'processed_events'),
        ('service_catalog', 'processed_events')
    ) AS s(sch, tbl)
    LOOP
        EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', spec.sch, spec.tbl);
        EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', spec.sch, spec.tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I.%I', spec.tbl || '_platform_worker_only', spec.sch, spec.tbl);
        EXECUTE format(
            'CREATE POLICY %I ON %I.%I TO svc_platform_worker USING (idp_shared.is_platform_worker()) WITH CHECK (idp_shared.is_platform_worker())',
            spec.tbl || '_platform_worker_only', spec.sch, spec.tbl
        );
    END LOOP;
END $$;

DROP POLICY IF EXISTS do_runs_reaper_scan ON deployment_orchestrator.deployment_runs;
CREATE POLICY do_runs_reaper_scan ON deployment_orchestrator.deployment_runs
    FOR SELECT TO svc_platform_worker
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome;
CREATE POLICY do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome
    FOR SELECT TO svc_platform_worker
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS do_app_deployments_executor_scan ON deployment_orchestrator.application_deployments;
CREATE POLICY do_app_deployments_executor_scan ON deployment_orchestrator.application_deployments
    FOR SELECT TO svc_platform_worker
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DO $$
DECLARE
    spec RECORD;
    reaper_expr CONSTANT TEXT := '(pg_has_role(current_user, ''svc_platform_worker'', ''MEMBER'') AND current_setting(''app.reaper_scan'', true) = ''on'')';
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('deployment_runs', 'do_runs_tenant_isolation'),
        ('process_outcome', 'do_process_outcome_tenant_isolation'),
        ('application_deployments', 'application_deployments_tenant_isolation')
    ) AS s(tbl, pol)
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON deployment_orchestrator.%I', spec.pol, spec.tbl);
        EXECUTE format(
            'CREATE POLICY %I ON deployment_orchestrator.%I
             USING (CASE WHEN idp_shared.is_platform_worker() THEN true WHEN %s THEN false ELSE tenant_id = idp_shared.current_tenant_text() END)
             WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true WHEN %s THEN false ELSE tenant_id = idp_shared.current_tenant_text() END)',
            spec.pol, spec.tbl, reaper_expr, reaper_expr
        );
    END LOOP;
END $$;

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('automated_rollback', 'rollback_events', 'tenant_id', 'rb_events_tenant_isolation', 'PUBLIC', true),
        ('automated_rollback', 'service_freezes', 'tenant_id', 'rb_freezes_tenant_isolation', 'PUBLIC', true),
        ('automated_rollback', 'tenant_ref', 'tenant_id', 'rb_tenant_ref_isolation', 'PUBLIC', true),
        ('automated_rollback', 'outbox', 'tenant_id', 'rb_outbox_tenant_isolation', 'PUBLIC', true),
        ('automated_rollback', 'processed_events', 'tenant_id', 'rb_processed_events_tenant_isolation', 'PUBLIC', true),
        ('automated_rollback', 'rollback_settings', 'tenant_id', 'rb_settings_tenant_isolation', 'PUBLIC', false),
        ('automated_rollback', 'rollback_settings_history', 'tenant_id', 'rb_settings_hist_tenant_isolation', 'PUBLIC', false),
        ('automated_rollback', 'rollback_tenant_reasons', 'tenant_id', 'rb_treasons_tenant_isolation', 'PUBLIC', false),
        ('cost_allocation', 'allocation_runs', 'tenant_id', 'allocation_runs_tenant_isolation', 'PUBLIC', true),
        ('cost_allocation', 'cloud_budgets', 'tenant_id', 'tenant_isolation', 'PUBLIC', true),
        ('cost_allocation', 'cloud_cost_records', 'tenant_id', 'tenant_isolation', 'PUBLIC', true),
        ('cost_allocation', 'outbox', 'tenant_id', 'cost_allocation_outbox_tenant_isolation', 'PUBLIC', true),
        ('cost_allocation', 'statement_lines', 'tenant_id', 'statement_lines_tenant_isolation', 'PUBLIC', true),
        ('cost_allocation', 'tenant_billing_accounts', 'tenant_id', 'ca_billing_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'deployment_run_transitions', 'tenant_id', 'do_trans_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'step_results', 'tenant_id', 'do_step_results_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'outbox', 'tenant_id', 'do_outbox_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'build_settings', 'tenant_id', 'do_build_settings_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'applications', 'tenant_id', 'applications_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'app_environments', 'tenant_id', 'app_environments_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'app_storage_volumes', 'tenant_id', 'app_storage_volumes_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'builds', 'tenant_id', 'builds_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'build_artifacts', 'tenant_id', 'build_artifacts_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'execution_logs', 'tenant_id', 'execution_logs_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'deployment_events', 'tenant_id', 'deployment_events_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'compose_projects', 'tenant_id', 'compose_projects_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'async_operations', 'tenant_id', 'async_operations_tenant_isolation', 'PUBLIC', true),
        ('deployment_orchestrator', 'application_deployment_network', 'tenant_id', 'application_deployment_network_tenant_isolation', 'PUBLIC', true),
        ('deployment_strategies', 'rollout_plans', 'tenant_id', 'ds_plans_tenant_isolation', 'PUBLIC', false),
        ('deployment_strategies', 'rollout_executions', 'tenant_id', 'ds_exec_tenant_isolation', 'PUBLIC', false),
        ('deployment_strategies', 'rollout_analysis_runs', 'tenant_id', 'ds_analysis_tenant_isolation', 'PUBLIC', false),
        ('disaster_recovery', 'dr_plans', 'tenant_id', 'dr_plans_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_incidents', 'tenant_id', 'dr_incidents_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_failover_operations', 'tenant_id', 'dr_failover_operations_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_drill_runs', 'tenant_id', 'dr_drill_runs_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_drill_evidence', 'tenant_id', 'dr_drill_evidence_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_restore_operations', 'tenant_id', 'dr_restore_operations_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_breakglass_grants', 'tenant_id', 'dr_breakglass_grants_tenant_isolation', 'PUBLIC', true),
        ('disaster_recovery', 'dr_failback_operations', 'tenant_id', 'dr_failback_operations_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'environments', 'tenant_ref', 'em_environments_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'ephemeral_previews', 'tenant_ref', 'em_previews_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'cross_env_flows', 'tenant_ref', 'em_flows_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'promotions', 'tenant_ref', 'em_promotions_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'access_requests', 'tenant_ref', 'em_access_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'operation_ledger', 'tenant_ref', 'em_op_ledger_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'outbox', 'tenant_ref', 'em_outbox_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'tenant_projects', 'tenant_id', 'em_projects_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'project_onboarding_transitions', 'tenant_id', 'em_trans_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'cidr_allocations', 'tenant_id', 'em_cidr_allocations_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'app_env_states', 'tenant_id', 'app_env_states_tenant_isolation', 'PUBLIC', true),
        ('environment_management', 'app_env_variables', 'tenant_id', 'app_env_variables_tenant_isolation', 'PUBLIC', true),
        ('gitops_reconciliation', 'gitops_reconciliations', 'tenant_id', 'gitops_reconciliations_tenant_isolation', 'PUBLIC', true),
        ('gitops_reconciliation', 'gitops_secret_mechanisms', 'tenant_id', 'gitops_secret_mechanisms_tenant_isolation', 'PUBLIC', true),
        ('gitops_reconciliation', 'gitops_outbox_events', 'tenant_id', 'gitops_outbox_events_tenant_isolation', 'PUBLIC', true),
        ('gitops_reconciliation', 'webhook_inbox', 'tenant_id', 'gitops_webhook_inbox_tenant_isolation', 'PUBLIC', true),
        ('identity_integration', 'identity_audit_events', 'tenant_id', 'p_id_audit_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_ci_trusts', 'tenant_id', 'p_id_ci_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_group_mappings', 'tenant_id', 'p_id_mappings_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_issuers', 'tenant_id', 'p_id_issuers_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_oidc_states', 'tenant_id', 'p_id_ost_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_revocation_markers', 'tenant_id', 'p_id_revmk_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_sessions', 'tenant_id', 'p_id_sessions_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_users', 'tenant_id', 'p_id_users_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_workload_identities', 'tenant_id', 'p_id_wif_tenant', 'PUBLIC', false),
        ('identity_integration', 'identity_outbox', 'tenant_id', 'p_id_outbox_tenant', 'PUBLIC', true),
        ('image_security', 'digest_quarantines', 'tenant_id', 'p_is_quar_tenant', 'PUBLIC', false),
        ('image_security', 'vex_statements', 'tenant_id', 'p_is_vex_tenant', 'PUBLIC', false),
        ('image_security', 'image_scans', 'tenant_id', 'image_scans_tenant_isolation', 'PUBLIC', false),
        ('image_security', 'image_scan_transitions', 'tenant_id', 'image_scan_transitions_tenant_isolation', 'PUBLIC', false),
        ('image_security', 'security_waivers', 'tenant_id', 'security_waivers_tenant_isolation', 'PUBLIC', false),
        ('image_security', 'runtime_digest_inventory', 'tenant_id', 'runtime_digest_inventory_tenant_isolation', 'PUBLIC', false),
        ('image_security', 'images', 'tenant_id', 'images_tenant_isolation', 'PUBLIC', true),
        ('image_security', 'registries', 'tenant_id', 'registries_tenant_isolation', 'PUBLIC', true),
        ('image_security', 'outbox', 'tenant_id', 'image_security_outbox_tenant_isolation', 'PUBLIC', true),
        ('incident_management', 'incidents', 'tenant_id', 'incidents_tenant', 'svc_incident_management', false),
        ('incident_management', 'incident_timeline', 'tenant_id', 'incident_timeline_tenant', 'svc_incident_management', false),
        ('incident_management', 'webhook_inbox', 'tenant_id', 'webhook_inbox_tenant', 'svc_incident_management', false),
        ('infrastructure_as_code', 'connector_token_bindings', 'tenant_id', 'connector_token_bindings_tenant_isolation', 'PUBLIC', false),
        ('infrastructure_as_code', 'drift_findings', 'tenant_id', 'iac_drift_findings_tenant_isolation', 'PUBLIC', false),
        ('infrastructure_as_code', 'savings', 'tenant_id', 'iac_savings_tenant_isolation', 'PUBLIC', false),
        ('infrastructure_as_code', 'state_versions', 'tenant_id', 'iac_state_versions_tenant_isolation', 'PUBLIC', false),
        ('infrastructure_as_code', 'tenant_settings', 'tenant_id', 'iac_tenant_settings_tenant_isolation', 'PUBLIC', false),
        ('infrastructure_as_code', 'cloud_connections', 'tenant_id', 'cloud_connections_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'drift_reports', 'tenant_id', 'drift_reports_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'infrastructure_environments', 'tenant_id', 'infrastructure_environments_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'infrastructure_projects', 'tenant_id', 'infrastructure_projects_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'infrastructure_targets', 'tenant_id', 'infrastructure_targets_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'infrastructure_templates', 'tenant_id', 'infrastructure_templates_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'terraform_modules', 'tenant_id', 'terraform_modules_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'terraform_plans', 'tenant_id', 'terraform_plans_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'terraform_program_runs', 'tenant_id', 'terraform_program_runs_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'terraform_workspaces', 'tenant_id', 'terraform_workspaces_tenant_isolation', 'PUBLIC', true),
        ('infrastructure_as_code', 'workspace_variables', 'tenant_id', 'workspace_variables_tenant_isolation', 'PUBLIC', true),
        ('kubernetes_workload_provisioning', 'workload_provisions', 'tenant_id', 'workload_provisions_tenant_isolation', 'PUBLIC', false),
        ('kubernetes_workload_provisioning', 'incident_timeline_events', 'tenant_id', 'incident_timeline_events_tenant_isolation', 'PUBLIC', false),
        ('kubernetes_workload_provisioning', 'docker_hosts', 'tenant_id', 'docker_hosts_tenant_isolation', 'PUBLIC', false),
        ('kubernetes_workload_provisioning', 'docker_settings', 'tenant_id', 'docker_settings_tenant_isolation', 'PUBLIC', false),
        ('kubernetes_workload_provisioning', 'cluster_outbox_events', 'tenant_id', 'cluster_outbox_tenant_isolation', 'svc_workload_provisioning', false),
        ('platform', 'legal_holds', 'tenant_id', 'platform_legal_holds_tenant', 'PUBLIC', true),
        ('platform', 'tenant_offboarding_events', 'tenant_id', 'platform_offboarding_tenant', 'PUBLIC', true),
        ('platform_regime', 'platform_regime_policies', 'tenant_id', 'platform_regime_policies_tenant_isolation', 'PUBLIC', false),
        ('policy_as_code', 'policies', 'tenant_id', 'policies_tenant_isolation', 'PUBLIC', true),
        ('policy_as_code', 'policy_exceptions', 'tenant_id', 'policy_exceptions_tenant_isolation', 'PUBLIC', true),
        ('policy_as_code', 'policy_violations', 'tenant_id', 'policy_violations_tenant_isolation', 'PUBLIC', true),
        ('policy_as_code', 'terraform_plan_checks', 'tenant_id', 'terraform_plan_checks_tenant_isolation', 'PUBLIC', true),
        ('policy_as_code', 'outbox', 'tenant_id', 'outbox_tenant_isolation', 'PUBLIC', true),
        ('role_based_access_control', 'rbac_user_bindings', 'tenant_id', 'rbac_user_bindings_tenant_isolation', 'PUBLIC', false),
        ('role_based_access_control', 'access_grants', 'tenant_id', 'access_grants_tenant_isolation', 'PUBLIC', false),
        ('role_based_access_control', 'rbac_audit_outbox', 'tenant_id', 'rbac_audit_outbox_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'cloud_operations', 'tenant_id', 'tenant_isolation', 'PUBLIC', false),
        ('self_service_provisioning', 'cloud_resource_history', 'tenant_id', 'tenant_isolation', 'PUBLIC', false),
        ('self_service_provisioning', 'cloud_resources', 'tenant_id', 'tenant_isolation', 'PUBLIC', false),
        ('self_service_provisioning', 'cluster_infrastructure_links', 'tenant_id', 'tenant_isolation', 'PUBLIC', false),
        ('self_service_provisioning', 'gcp_connections', 'tenant_id', 'gcp_connections_tenant_isolation', 'PUBLIC', false),
        ('self_service_provisioning', 'outbox', 'tenant_id', 'ssp_outbox_tenant_isolation', 'svc_self_service_provisioning', true),
        ('self_service_provisioning', 'provisioning_approvals', 'tenant_id', 'ssp_approvals_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'provisioning_intents', 'tenant_id', 'ssp_intents_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'provisioning_reservations', 'tenant_id', 'ssp_reservations_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'dns_cooldowns', 'tenant_id', 'ssp_dns_cooldowns_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'retention_decisions', 'tenant_id', 'ssp_retention_decisions_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'saga_locks', 'tenant_id', 'ssp_saga_locks_tenant_isolation', 'PUBLIC', true),
        ('self_service_provisioning', 'tenant_capacity_ceilings', 'tenant_id', 'ssp_tenant_capacity_ceilings_tenant_isolation', 'PUBLIC', true),
        ('service_catalog', 'service_descriptors', 'tenant_id', 'service_descriptors_tenant_isolation', 'PUBLIC', false),
        ('service_catalog', 'app_domains', 'tenant_id', 'app_domains_tenant_isolation', 'PUBLIC', true),
        ('service_catalog', 'ssl_certificates', 'tenant_id', 'ssl_certificates_tenant_isolation', 'PUBLIC', true),
        ('service_catalog', 'async_operations', 'tenant_id', 'async_operations_tenant_isolation', 'PUBLIC', true),
        ('service_catalog', 'domain_dns_records', 'tenant_id', 'domain_dns_records_tenant_isolation', 'svc_service_catalog', true),
        ('service_catalog', 'dns_settings', 'tenant_id', 'dns_settings_tenant_isolation', 'svc_service_catalog', true),
        ('service_templates', 'service_templates', 'tenant_id', 'st_templates_tenant_isolation', 'PUBLIC', false),
        ('service_templates', 'template_instantiations', 'tenant_id', 'st_instantiations_tenant_isolation', 'PUBLIC', false),
        ('service_templates', 'template_lineage', 'tenant_id', 'st_lineage_tenant_isolation', 'PUBLIC', false),
        ('service_templates', 'template_upgrade_prs', 'tenant_id', 'st_upgrades_tenant_isolation', 'PUBLIC', false),
        ('service_templates', 'tenant_ref', 'tenant_id', 'st_tenant_ref_tenant_isolation', 'PUBLIC', false),
        ('service_templates', 'template_outbox_events', 'tenant_id', 'st_outbox_tenant_isolation', 'PUBLIC', true),
        ('slo_management', 'budget_overrides', 'tenant_id', 'slo_overrides_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'error_budget_freezes', 'tenant_id', 'slo_freezes_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'processed_events', 'tenant_id', 'slo_processed_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_alert_dispatches', 'tenant_id', 'slo_dispatches_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_definitions', 'tenant_id', 'slo_defs_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_evaluations', 'tenant_id', 'slo_evals_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_monthly_scorecards', 'tenant_id', 'slo_scorecards_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_tenant_ref', 'tenant_id', 'slo_tenant_ref_tenant_isolation', 'PUBLIC', false),
        ('slo_management', 'slo_outbox_events', 'tenant_id', 'slo_outbox_tenant_isolation', 'svc_slo_management', false)
    ) AS s(sch, tbl, col, pol, target_role, allow_plat)
    LOOP
        DECLARE
            real_tbl TEXT := CASE WHEN spec.tbl = 'slo_tenant_ref' THEN 'tenant_ref' ELSE spec.tbl END;
            is_uuid BOOLEAN;
            tenant_expr TEXT;
            using_expr TEXT;
            to_clause TEXT;
        BEGIN
            SELECT a.atttypid = 'uuid'::regtype INTO is_uuid
            FROM pg_attribute a
            JOIN pg_class c ON c.oid = a.attrelid
            JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = spec.sch AND c.relname = real_tbl AND a.attname = spec.col AND NOT a.attisdropped;

            tenant_expr := format('%I = %s', spec.col, CASE WHEN COALESCE(is_uuid, false) THEN 'idp_shared.current_tenant_id()' ELSE 'idp_shared.current_tenant_text()' END);
            IF spec.allow_plat THEN
                using_expr := format('CASE WHEN idp_shared.is_platform_worker() THEN true ELSE %s END', tenant_expr);
            ELSE
                using_expr := tenant_expr;
            END IF;
            to_clause := CASE WHEN spec.target_role = 'PUBLIC' THEN '' ELSE format('TO %I ', spec.target_role) END;

            EXECUTE format('DROP POLICY IF EXISTS %I ON %I.%I', spec.pol, spec.sch, real_tbl);
            EXECUTE format(
                'CREATE POLICY %I ON %I.%I %sUSING (%s) WITH CHECK (%s)',
                spec.pol, spec.sch, real_tbl, to_clause, using_expr, using_expr
            );
        END;
    END LOOP;
END $$;

DROP POLICY IF EXISTS em_processed_events_platform_only ON environment_management.processed_events;
CREATE POLICY em_processed_events_platform_only ON environment_management.processed_events
    USING (idp_shared.is_platform_worker())
    WITH CHECK (idp_shared.is_platform_worker());

DROP POLICY IF EXISTS incident_outbox_tenant_isolation ON incident_management.outbox;
CREATE POLICY incident_outbox_tenant_isolation ON incident_management.outbox
    USING (
        CASE
            WHEN idp_shared.is_platform_worker() THEN true
            WHEN pg_has_role(current_user, 'svc_incident_management_worker', 'MEMBER') THEN true
            ELSE tenant_id = idp_shared.current_tenant_text()
        END
    )
    WITH CHECK (
        CASE
            WHEN idp_shared.is_platform_worker() THEN true
            ELSE tenant_id = idp_shared.current_tenant_text()
        END
    );

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('runs', 'iac_runs_tenant_isolation', 'iac_runs_platform_scope'),
        ('stacks', 'iac_stacks_tenant_isolation', 'iac_stacks_platform_scope'),
        ('resources', 'iac_resources_tenant_isolation', 'iac_resources_platform_scope'),
        ('outbox', 'iac_outbox_tenant_isolation', 'iac_outbox_platform_scope')
    ) AS s(tbl, tpol, ppol)
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON infrastructure_as_code.%I', spec.tpol, spec.tbl);
        EXECUTE format(
            'CREATE POLICY %I ON infrastructure_as_code.%I
             USING (CASE WHEN idp_shared.is_platform_worker() THEN false ELSE tenant_id = idp_shared.current_tenant_text() END)
             WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN false ELSE tenant_id = idp_shared.current_tenant_text() END)',
            spec.tpol, spec.tbl
        );
        EXECUTE format('DROP POLICY IF EXISTS %I ON infrastructure_as_code.%I', spec.ppol, spec.tbl);
        IF spec.tbl = 'outbox' THEN
            EXECUTE format(
                'CREATE POLICY %I ON infrastructure_as_code.%I USING (idp_shared.is_platform_worker()) WITH CHECK (idp_shared.is_platform_worker())',
                spec.ppol, spec.tbl
            );
        ELSE
            EXECUTE format(
                'CREATE POLICY %I ON infrastructure_as_code.%I FOR SELECT USING (idp_shared.is_platform_worker())',
                spec.ppol, spec.tbl
            );
        END IF;
    END LOOP;
END $$;

DROP POLICY IF EXISTS cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata FOR SELECT
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE owner_id = '~' OR owner_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata FOR INSERT
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE owner_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata FOR UPDATE
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE owner_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE owner_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata FOR DELETE
    USING (idp_shared.is_platform_worker());

DROP POLICY IF EXISTS registered_clusters_select ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_select ON self_service_provisioning.registered_clusters FOR SELECT
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE project_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS registered_clusters_insert ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_insert ON self_service_provisioning.registered_clusters FOR INSERT
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE project_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS registered_clusters_update ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_update ON self_service_provisioning.registered_clusters FOR UPDATE
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE project_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE project_id = idp_shared.current_tenant_text() END);
DROP POLICY IF EXISTS registered_clusters_delete ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_delete ON self_service_provisioning.registered_clusters FOR DELETE
    USING (idp_shared.is_platform_worker());

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('platform_audit_trail', 'audit_chain_roots', 'audit_chain_roots_select_tenant', 'SELECT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'audit_chain_roots', 'audit_chain_roots_insert_tenant', 'INSERT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'audit_events', 'audit_events_select_isolation', 'SELECT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'audit_events', 'audit_events_insert_isolation', 'INSERT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'audit_outbox', 'audit_outbox_tenant_select', 'SELECT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'audit_outbox', 'audit_outbox_tenant_insert', 'INSERT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'processed_events', 'audit_processed_events_tenant_select', 'SELECT', 'svc_platform_audit_trail'),
        ('platform_audit_trail', 'processed_events', 'audit_processed_events_tenant_insert', 'INSERT', 'svc_platform_audit_trail'),
        ('secrets_management', 'tenant_keys', 'tenant_keys_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'tenant_keys', 'tenant_keys_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'secrets', 'secrets_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'secrets', 'secrets_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'secrets', 'secrets_update_isolation', 'UPDATE', 'svc_secrets_management'),
        ('secrets_management', 'secret_versions', 'secret_versions_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'secret_versions', 'secret_versions_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'secret_versions', 'secret_versions_update_isolation', 'UPDATE', 'svc_secrets_management'),
        ('secrets_management', 'secret_bindings', 'secret_bindings_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'secret_bindings', 'secret_bindings_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'secrets_outbox', 'secrets_outbox_tenant_select', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'secrets_outbox', 'secrets_outbox_tenant_insert', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'database_roles', 'database_roles_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'database_roles', 'database_roles_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'leases', 'leases_select_isolation', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'leases', 'leases_insert_isolation', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'leases', 'leases_update_isolation', 'UPDATE', 'svc_secrets_management'),
        ('secrets_management', 'lease_retrievals', 'lease_retrievals_isolation', 'ALL', 'svc_secrets_management'),
        ('secrets_management', 'orphan_lease_resolutions', 'orphan_lease_resolutions_select', 'SELECT', 'svc_secrets_management'),
        ('secrets_management', 'orphan_lease_resolutions', 'orphan_lease_resolutions_insert', 'INSERT', 'svc_secrets_management'),
        ('secrets_management', 'orphan_lease_resolutions', 'orphan_lease_resolutions_update', 'UPDATE', 'svc_secrets_management')
    ) AS s(sch, tbl, pol, cmd, target_role)
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I.%I', spec.pol, spec.sch, spec.tbl);
        IF spec.cmd = 'INSERT' THEN
            EXECUTE format(
                'CREATE POLICY %I ON %I.%I FOR INSERT TO %I WITH CHECK (tenant_id = idp_shared.current_tenant_text())',
                spec.pol, spec.sch, spec.tbl, spec.target_role
            );
        ELSIF spec.cmd = 'SELECT' THEN
            EXECUTE format(
                'CREATE POLICY %I ON %I.%I FOR SELECT TO %I USING (tenant_id = idp_shared.current_tenant_text())',
                spec.pol, spec.sch, spec.tbl, spec.target_role
            );
        ELSE
            EXECUTE format(
                'CREATE POLICY %I ON %I.%I FOR %s TO %I USING (tenant_id = idp_shared.current_tenant_text()) WITH CHECK (tenant_id = idp_shared.current_tenant_text())',
                spec.pol, spec.sch, spec.tbl, spec.cmd, spec.target_role
            );
        END IF;
    END LOOP;
END $$;

-- Policies that still read the tenant with missing_ok: fail closed instead.
ALTER POLICY is_scans_tenant_isolation ON image_security.image_scans
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY is_trans_tenant_isolation ON image_security.image_scan_transitions
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY is_waivers_tenant_isolation ON image_security.security_waivers
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY is_inv_tenant_isolation ON image_security.runtime_digest_inventory
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY ssp_provisioning_intents_tenant_isolation ON self_service_provisioning.provisioning_intents
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY ssp_provisioning_reservations_tenant_isolation ON self_service_provisioning.provisioning_reservations
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY ssp_provisioning_approvals_tenant_isolation ON self_service_provisioning.provisioning_approvals
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY do_deployment_runs_tenant_isolation ON deployment_orchestrator.deployment_runs
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY do_deployment_run_transitions_tenant_isolation ON deployment_orchestrator.deployment_run_transitions
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY image_scans_tenant_isolation ON image_security.image_scans
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY image_scan_transitions_tenant_isolation ON image_security.image_scan_transitions
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY security_waivers_tenant_isolation ON image_security.security_waivers
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
ALTER POLICY runtime_digest_inventory_tenant_isolation ON image_security.runtime_digest_inventory
    USING (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END)
    WITH CHECK (CASE WHEN idp_shared.is_platform_worker() THEN true ELSE tenant_id = idp_shared.current_tenant_text() END);
