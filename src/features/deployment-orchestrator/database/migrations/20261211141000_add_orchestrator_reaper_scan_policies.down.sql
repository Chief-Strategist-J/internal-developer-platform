-- migration:      20261211141000
-- description:    drop outcome reaper cross-tenant scan policies
-- author:         platform-core
-- date:           2026-12-11T14:10:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome;
DROP POLICY IF EXISTS do_runs_reaper_scan ON deployment_orchestrator.deployment_runs;
