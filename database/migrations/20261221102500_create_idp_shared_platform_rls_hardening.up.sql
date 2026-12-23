SET lock_timeout = '3s';
SET statement_timeout = '10s';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_platform_worker') THEN
        CREATE ROLE svc_platform_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_service_templates') THEN
        CREATE ROLE svc_service_templates NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_slo_management') THEN
        CREATE ROLE svc_slo_management NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END $$;

GRANT USAGE ON SCHEMA gitops_reconciliation TO svc_gitops_reconciliation, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA gitops_reconciliation TO svc_gitops_reconciliation, svc_platform_worker;

GRANT USAGE ON SCHEMA kubernetes_workload_provisioning TO svc_workload_provisioning, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA kubernetes_workload_provisioning TO svc_workload_provisioning, svc_platform_worker;

GRANT USAGE ON SCHEMA policy_as_code TO svc_policy_as_code, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA policy_as_code TO svc_policy_as_code, svc_platform_worker;

GRANT USAGE ON SCHEMA platform_regime TO svc_platform_regime, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA platform_regime TO svc_platform_regime, svc_platform_worker;

GRANT USAGE ON SCHEMA service_catalog TO svc_service_catalog, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA service_catalog TO svc_service_catalog, svc_platform_worker;

GRANT USAGE ON SCHEMA role_based_access_control TO svc_rbac, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA role_based_access_control TO svc_rbac, svc_platform_worker;

GRANT USAGE ON SCHEMA self_service_provisioning TO svc_self_service_provisioning, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA self_service_provisioning TO svc_self_service_provisioning, svc_platform_worker;

GRANT USAGE ON SCHEMA identity_integration TO svc_identity_integration, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA identity_integration TO svc_identity_integration, svc_platform_worker;

GRANT USAGE ON SCHEMA deployment_orchestrator TO svc_deployment_orchestrator, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA deployment_orchestrator TO svc_deployment_orchestrator, svc_platform_worker;

GRANT USAGE ON SCHEMA deployment_strategies TO svc_deployment_strategies, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA deployment_strategies TO svc_deployment_strategies, svc_platform_worker;

GRANT USAGE ON SCHEMA service_templates TO svc_service_templates, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA service_templates TO svc_service_templates, svc_platform_worker;

GRANT USAGE ON SCHEMA slo_management TO svc_slo_management, svc_platform_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA slo_management TO svc_slo_management, svc_platform_worker;

ALTER TABLE role_based_access_control.rbac_user_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.rbac_user_bindings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rbac_user_bindings_tenant_isolation ON role_based_access_control.rbac_user_bindings;
CREATE POLICY rbac_user_bindings_tenant_isolation ON role_based_access_control.rbac_user_bindings
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE role_based_access_control.access_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.access_grants FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS access_grants_tenant_isolation ON role_based_access_control.access_grants;
CREATE POLICY access_grants_tenant_isolation ON role_based_access_control.access_grants
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE role_based_access_control.rbac_audit_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.rbac_audit_outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rbac_audit_outbox_tenant_isolation ON role_based_access_control.rbac_audit_outbox;
CREATE POLICY rbac_audit_outbox_tenant_isolation ON role_based_access_control.rbac_audit_outbox
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE self_service_provisioning.outbox ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128) NOT NULL DEFAULT '';
DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'provisioning_intents', 'provisioning_reservations', 'provisioning_approvals',
        'retention_decisions', 'dns_cooldowns', 'saga_locks', 'tenant_capacity_ceilings', 'outbox'
    ] LOOP
        EXECUTE format('ALTER TABLE self_service_provisioning.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE self_service_provisioning.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON self_service_provisioning.%I', 'ssp_' || t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON self_service_provisioning.%I
               USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                      OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))$p$,
            'ssp_' || t || '_tenant_isolation', t
        );
    END LOOP;
    DROP POLICY IF EXISTS ssp_res_tenant_isolation ON self_service_provisioning.provisioning_reservations;
    DROP POLICY IF EXISTS ssp_app_tenant_isolation ON self_service_provisioning.provisioning_approvals;
    DROP POLICY IF EXISTS ssp_retention_tenant_isolation ON self_service_provisioning.retention_decisions;
END $$;

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['gitops_reconciliations', 'gitops_secret_mechanisms', 'gitops_outbox_events'] LOOP
        EXECUTE format('ALTER TABLE gitops_reconciliation.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE gitops_reconciliation.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON gitops_reconciliation.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON gitops_reconciliation.%I
               USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                      OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))$p$,
            t || '_tenant_isolation', t
        );
    END LOOP;
END $$;

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['workload_provisions', 'incident_timeline_events'] LOOP
        EXECUTE format('ALTER TABLE kubernetes_workload_provisioning.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE kubernetes_workload_provisioning.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON kubernetes_workload_provisioning.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON kubernetes_workload_provisioning.%I
               USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))$p$,
            t || '_tenant_isolation', t
        );
    END LOOP;
END $$;

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['policies', 'policy_exceptions', 'policy_violations'] LOOP
        EXECUTE format('ALTER TABLE policy_as_code.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE policy_as_code.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON policy_as_code.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON policy_as_code.%I
               USING (tenant_id::text = NULLIF(current_setting('app.current_tenant_id', true), ''))
               WITH CHECK (tenant_id::text = NULLIF(current_setting('app.current_tenant_id', true), ''))$p$,
            t || '_tenant_isolation', t
        );
    END LOOP;
END $$;

ALTER TABLE platform_regime.platform_regime_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_regime.platform_regime_policies FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS platform_regime_policies_tenant_isolation ON platform_regime.platform_regime_policies;
CREATE POLICY platform_regime_policies_tenant_isolation ON platform_regime.platform_regime_policies
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE service_catalog.service_descriptors ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_catalog.service_descriptors FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS service_descriptors_tenant_isolation ON service_catalog.service_descriptors;
CREATE POLICY service_descriptors_tenant_isolation ON service_catalog.service_descriptors
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE cost_allocation.allocation_runs ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE cost_allocation.allocation_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.allocation_runs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS allocation_runs_tenant_isolation ON cost_allocation.allocation_runs;
CREATE POLICY allocation_runs_tenant_isolation ON cost_allocation.allocation_runs
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    );

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['deployment_runs', 'deployment_run_transitions', 'step_results', 'process_outcome', 'outbox', 'build_settings'] LOOP
        EXECUTE format('ALTER TABLE deployment_orchestrator.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE deployment_orchestrator.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON deployment_orchestrator.%I', 'do_' || t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON deployment_orchestrator.%I
               USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))$p$,
            'do_' || t || '_tenant_isolation', t
        );
    END LOOP;
    DROP POLICY IF EXISTS deployment_runs_tenant_isolation ON deployment_orchestrator.deployment_runs;
    DROP POLICY IF EXISTS deployment_run_transitions_tenant_isolation ON deployment_orchestrator.deployment_run_transitions;
    DROP POLICY IF EXISTS step_results_tenant_isolation ON deployment_orchestrator.step_results;
    DROP POLICY IF EXISTS process_outcome_tenant_isolation ON deployment_orchestrator.process_outcome;
    DROP POLICY IF EXISTS outbox_tenant_isolation ON deployment_orchestrator.outbox;
    DROP POLICY IF EXISTS build_settings_tenant_isolation ON deployment_orchestrator.build_settings;
END $$;

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['image_scans', 'image_scan_transitions', 'security_waivers', 'runtime_digest_inventory'] LOOP
        EXECUTE format('ALTER TABLE image_security.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE image_security.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON image_security.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON image_security.%I
               USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))$p$,
            t || '_tenant_isolation', t
        );
    END LOOP;
END $$;

DO $$
DECLARE
    spec RECORD;
    guc  CONSTANT TEXT := 'NULLIF(current_setting(''app.current_tenant_id'', true), '''')';
    plat CONSTANT TEXT := '(current_setting(''app.statement_scope'', true) = ''platform'' AND pg_has_role(current_user, ''svc_platform_worker'', ''MEMBER''))';
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('automated_rollback', 'rollback_events', 'tenant_id', 'rb_events_tenant_isolation'),
        ('automated_rollback', 'service_freezes', 'tenant_id', 'rb_freezes_tenant_isolation'),
        ('automated_rollback', 'tenant_ref', 'tenant_id', 'rb_tenant_ref_isolation'),
        ('automated_rollback', 'outbox', 'tenant_id', 'rb_outbox_tenant_isolation'),
        ('automated_rollback', 'processed_events', 'tenant_id', 'rb_processed_events_tenant_isolation'),
        ('cost_allocation', 'statement_lines', 'tenant_id', 'statement_lines_tenant_isolation'),
        ('cost_allocation', 'tenant_billing_accounts', 'tenant_id', 'ca_billing_tenant_isolation'),
        ('environment_management', 'environments', 'tenant_ref', 'em_environments_tenant_isolation'),
        ('environment_management', 'ephemeral_previews', 'tenant_ref', 'em_previews_tenant_isolation'),
        ('environment_management', 'cross_env_flows', 'tenant_ref', 'em_flows_tenant_isolation'),
        ('environment_management', 'promotions', 'tenant_ref', 'em_promotions_tenant_isolation'),
        ('environment_management', 'access_requests', 'tenant_ref', 'em_access_tenant_isolation'),
        ('environment_management', 'operation_ledger', 'tenant_ref', 'em_op_ledger_tenant_isolation'),
        ('environment_management', 'outbox', 'tenant_ref', 'em_outbox_tenant_isolation'),
        ('environment_management', 'tenant_projects', 'tenant_id', 'em_projects_tenant_isolation'),
        ('environment_management', 'project_onboarding_transitions', 'tenant_id', 'em_trans_tenant_isolation'),
        ('environment_management', 'cidr_allocations', 'tenant_id', 'em_cidr_allocations_tenant_isolation')
    ) AS s(sch, tbl, col, pol)
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I.%I', spec.pol, spec.sch, spec.tbl);
        EXECUTE format(
            'CREATE POLICY %I ON %I.%I USING (%I = %s OR %s) WITH CHECK (%I = %s OR %s)',
            spec.pol, spec.sch, spec.tbl, spec.col, guc, plat, spec.col, guc, plat
        );
    END LOOP;
    DROP POLICY IF EXISTS em_processed_events_platform_only ON environment_management.processed_events;
    CREATE POLICY em_processed_events_platform_only ON environment_management.processed_events
        USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
        WITH CHECK (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
END $$;

DO $$
DECLARE
    t TEXT;
    guc  CONSTANT TEXT := 'NULLIF(current_setting(''app.current_tenant_id'', true), '''')';
    plat CONSTANT TEXT := '(current_setting(''app.statement_scope'', true) = ''platform'' AND pg_has_role(current_user, ''svc_platform_worker'', ''MEMBER''))';
BEGIN
    FOREACH t IN ARRAY ARRAY['dr_plans', 'dr_incidents', 'dr_failover_operations', 'dr_drill_runs',
                             'dr_drill_evidence', 'dr_restore_operations', 'dr_breakglass_grants', 'dr_failback_operations'] LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON disaster_recovery.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            'CREATE POLICY %I ON disaster_recovery.%I USING (tenant_id::text = %s OR %s) WITH CHECK (tenant_id::text = %s OR %s)',
            t || '_tenant_isolation', t, guc, plat, guc, plat
        );
    END LOOP;
END $$;

DROP POLICY IF EXISTS iac_runs_platform_scope ON infrastructure_as_code.runs;
CREATE POLICY iac_runs_platform_scope ON infrastructure_as_code.runs FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS iac_stacks_platform_scope ON infrastructure_as_code.stacks;
CREATE POLICY iac_stacks_platform_scope ON infrastructure_as_code.stacks FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS iac_resources_platform_scope ON infrastructure_as_code.resources;
CREATE POLICY iac_resources_platform_scope ON infrastructure_as_code.resources FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS iac_outbox_platform_scope ON infrastructure_as_code.outbox;
CREATE POLICY iac_outbox_platform_scope ON infrastructure_as_code.outbox
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_select ON kubernetes_workload_provisioning.cluster_metadata FOR SELECT
    USING (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '') OR owner_id = '~'
           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_insert ON kubernetes_workload_provisioning.cluster_metadata FOR INSERT
    WITH CHECK (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_update ON kubernetes_workload_provisioning.cluster_metadata FOR UPDATE
    USING (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '')
           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
    WITH CHECK (owner_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata;
CREATE POLICY cluster_metadata_delete ON kubernetes_workload_provisioning.cluster_metadata FOR DELETE
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS registered_clusters_select ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_select ON self_service_provisioning.registered_clusters FOR SELECT
    USING (project_id = NULLIF(current_setting('app.current_tenant_id', true), '')
           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS registered_clusters_insert ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_insert ON self_service_provisioning.registered_clusters FOR INSERT
    WITH CHECK (project_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS registered_clusters_update ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_update ON self_service_provisioning.registered_clusters FOR UPDATE
    USING (project_id = NULLIF(current_setting('app.current_tenant_id', true), '')
           OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
    WITH CHECK (project_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')));
DROP POLICY IF EXISTS registered_clusters_delete ON self_service_provisioning.registered_clusters;
CREATE POLICY registered_clusters_delete ON self_service_provisioning.registered_clusters FOR DELETE
    USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS p_id_outbox_tenant ON identity_integration.identity_outbox;
CREATE POLICY p_id_outbox_tenant ON identity_integration.identity_outbox
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DROP POLICY IF EXISTS st_outbox_tenant_isolation ON service_templates.template_outbox_events;
CREATE POLICY st_outbox_tenant_isolation ON service_templates.template_outbox_events
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
