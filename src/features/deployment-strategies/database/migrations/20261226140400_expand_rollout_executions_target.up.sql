-- migration:      20261226140400
-- description:    add network columns to rollout_executions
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

ALTER TABLE deployment_strategies.rollout_executions
    ADD COLUMN IF NOT EXISTS app_public_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS environment VARCHAR(31),
    ADD COLUMN IF NOT EXISTS namespace VARCHAR(63),
    ADD COLUMN IF NOT EXISTS cluster_public_id VARCHAR(128);

ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_app_fmt_ck;
ALTER TABLE deployment_strategies.rollout_executions
    ADD CONSTRAINT ds_exec_app_fmt_ck CHECK (app_public_id IS NULL OR app_public_id ~ '^app_[0-9a-f]{26}$') NOT VALID;
ALTER TABLE deployment_strategies.rollout_executions DROP CONSTRAINT IF EXISTS ds_exec_environment_ck;
ALTER TABLE deployment_strategies.rollout_executions
    ADD CONSTRAINT ds_exec_environment_ck CHECK (environment IS NULL OR environment ~ '^[a-z][a-z0-9-]{1,30}$') NOT VALID;
