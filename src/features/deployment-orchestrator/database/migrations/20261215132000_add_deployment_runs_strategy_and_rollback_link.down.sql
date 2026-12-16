-- migration:      20261215132000
-- description:    drop strategy_id, rolled_back_from_run_id and rollback_reason from deployment_runs
-- author:         platform-core
-- date:           2026-12-15T13:20:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS deployment_orchestrator.idx_do_runs_ready_service_env;
DROP INDEX IF EXISTS deployment_orchestrator.idx_do_runs_tenant_rolled_back_from;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_rb_reason_len_ck;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_rb_from_fmt_ck;
ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_strategy_id_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    DROP COLUMN IF EXISTS rollback_reason,
    DROP COLUMN IF EXISTS rolled_back_from_run_id,
    DROP COLUMN IF EXISTS strategy_id;
