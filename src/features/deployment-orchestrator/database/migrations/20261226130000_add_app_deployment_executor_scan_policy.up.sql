-- migration:      20261226130000
-- description:    allow the app deployment executor a read-only cross-tenant scan of application deployments
-- author:         platform-core
-- date:           2026-12-26T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE POLICY only; no table rewrite)
-- replica_impact: NONE (policy DDL only)
-- compatibility:  n_minus_1
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS do_app_deployments_executor_scan ON deployment_orchestrator.application_deployments;
CREATE POLICY do_app_deployments_executor_scan ON deployment_orchestrator.application_deployments
    FOR SELECT
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
