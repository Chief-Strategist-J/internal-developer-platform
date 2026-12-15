-- migration:      20261215132000
-- description:    add strategy_id (soft reference to a deployment-strategies plan), rolled_back_from_run_id and rollback_reason to deployment_runs, plus the previous-good-run lookup index
-- author:         platform-core
-- date:           2026-12-15T13:20:00Z
-- reversible:     YES
-- lock_impact:    LOW (nullable columns and constant default; no table rewrite)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers omit the columns)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 120s
-- recipe:         COLUMN | CHECK | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '120s';

ALTER TABLE deployment_orchestrator.deployment_runs
    ADD COLUMN IF NOT EXISTS strategy_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS rolled_back_from_run_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS rollback_reason TEXT NOT NULL DEFAULT '';

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_strategy_id_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_strategy_id_ck CHECK (strategy_id IS NULL OR (strategy_id <> '' AND strategy_id = btrim(strategy_id))) NOT VALID;

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_rb_from_fmt_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_rb_from_fmt_ck CHECK (rolled_back_from_run_id IS NULL OR rolled_back_from_run_id ~ '^drun_[0-9a-f]{26}$') NOT VALID;

ALTER TABLE deployment_orchestrator.deployment_runs DROP CONSTRAINT IF EXISTS do_runs_rb_reason_len_ck;
ALTER TABLE deployment_orchestrator.deployment_runs
    ADD CONSTRAINT do_runs_rb_reason_len_ck CHECK (char_length(rollback_reason) <= 512) NOT VALID;

CREATE INDEX IF NOT EXISTS idx_do_runs_tenant_rolled_back_from
    ON deployment_orchestrator.deployment_runs (tenant_id, rolled_back_from_run_id)
    WHERE rolled_back_from_run_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_do_runs_ready_service_env
    ON deployment_orchestrator.deployment_runs (tenant_id, service_name, environment, created_at DESC, id DESC)
    WHERE status = 'READY';
