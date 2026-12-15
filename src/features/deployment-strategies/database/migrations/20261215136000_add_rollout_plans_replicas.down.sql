-- migration:      20261215136000
-- description:    drop replicas from rollout_plans
-- author:         platform-core
-- date:           2026-12-15T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_plans DROP CONSTRAINT IF EXISTS ds_plans_replicas_ck;
ALTER TABLE deployment_strategies.rollout_plans DROP COLUMN IF EXISTS replicas;
