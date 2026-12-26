-- migration:      20261226130000
-- description:    drop the app deployment executor cross-tenant scan policy
-- author:         platform-core
-- date:           2026-12-26T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS do_app_deployments_executor_scan ON deployment_orchestrator.application_deployments;
