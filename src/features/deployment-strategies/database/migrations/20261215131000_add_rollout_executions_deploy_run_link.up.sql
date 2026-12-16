-- migration:      20261215131000
-- description:    add deploy_run_id (soft reference to deployment_orchestrator run) to rollout_executions
-- author:         platform-core
-- date:           2026-12-15T13:10:00Z
-- reversible:     YES
-- lock_impact:    LOW (nullable column; no table rewrite)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers omit the column)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 120s
-- recipe:         COLUMN | CHECK | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '120s';

ALTER TABLE deployment_strategies.rollout_executions
    ADD COLUMN IF NOT EXISTS deploy_run_id VARCHAR(128);

ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_deploy_run_fmt_ck;
ALTER TABLE deployment_strategies.rollout_executions
    ADD CONSTRAINT ds_exec_deploy_run_fmt_ck CHECK (deploy_run_id IS NULL OR deploy_run_id ~ '^drun_[0-9a-f]{26}$') NOT VALID;

CREATE INDEX IF NOT EXISTS idx_ds_exec_tenant_deploy_run
    ON deployment_strategies.rollout_executions (tenant_id, deploy_run_id)
    WHERE deploy_run_id IS NOT NULL;
