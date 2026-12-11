-- migration:      20261211141000
-- description:    allow the outcome reaper a read-only cross-tenant scan of unfinished runs
-- author:         platform-core
-- date:           2026-12-11T14:10:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE POLICY only; no table rewrite)
-- replica_impact: NONE (policy DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (additive SELECT-only policies; tenant isolation policies unchanged)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS do_runs_reaper_scan ON deployment_orchestrator.deployment_runs;
CREATE POLICY do_runs_reaper_scan ON deployment_orchestrator.deployment_runs
    FOR SELECT
    USING (current_setting('app.reaper_scan', true) = 'on');

DROP POLICY IF EXISTS do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome;
CREATE POLICY do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome
    FOR SELECT
    USING (current_setting('app.reaper_scan', true) = 'on');
