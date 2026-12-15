-- migration:      20261215131000
-- description:    drop deploy_run_id from rollout_executions
-- author:         platform-core
-- date:           2026-12-15T13:10:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS deployment_strategies.idx_ds_exec_tenant_deploy_run;
ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_deploy_run_fmt_ck;
ALTER TABLE deployment_strategies.rollout_executions DROP COLUMN IF EXISTS deploy_run_id;
