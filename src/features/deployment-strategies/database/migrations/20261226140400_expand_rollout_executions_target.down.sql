-- migration:      20261226140400
-- description:    revert: add network columns to rollout_executions
-- author:         platform-core
-- date:           2026-12-26T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_app_fmt_ck;
ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_environment_ck;
ALTER TABLE deployment_strategies.rollout_executions
    DROP COLUMN IF EXISTS app_public_id,
    DROP COLUMN IF EXISTS environment,
    DROP COLUMN IF EXISTS namespace,
    DROP COLUMN IF EXISTS cluster_public_id;
