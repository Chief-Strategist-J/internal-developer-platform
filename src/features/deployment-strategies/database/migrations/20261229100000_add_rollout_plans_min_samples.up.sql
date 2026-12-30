-- migration:      20261229100000
-- description:    add min_samples to rollout_plans; 0 means derived from the failure threshold
-- author:         platform-core
-- date:           2026-12-29T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (column with constant default)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_plans
    ADD COLUMN IF NOT EXISTS min_samples INTEGER NOT NULL DEFAULT 0;

ALTER TABLE deployment_strategies.rollout_plans DROP CONSTRAINT IF EXISTS ds_plans_min_samples_ck;
ALTER TABLE deployment_strategies.rollout_plans
    ADD CONSTRAINT ds_plans_min_samples_ck CHECK (min_samples >= 0) NOT VALID;
