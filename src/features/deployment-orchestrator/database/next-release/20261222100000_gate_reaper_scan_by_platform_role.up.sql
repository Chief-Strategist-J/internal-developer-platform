-- migration:      20261222100000
-- description:    allow the cross-tenant reaper scan only to svc_platform_worker
-- author:         platform-core
-- date:           2026-12-22T00:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (policy DDL only)
-- replica_impact: NONE (policy DDL only)
-- compatibility:  n_minus_1
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS do_runs_reaper_scan ON deployment_orchestrator.deployment_runs;
CREATE POLICY do_runs_reaper_scan ON deployment_orchestrator.deployment_runs
    FOR SELECT TO svc_platform_worker
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));

DROP POLICY IF EXISTS do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome;
CREATE POLICY do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome
    FOR SELECT TO svc_platform_worker
    USING (current_setting('app.reaper_scan', true) = 'on' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
