-- migration:      20261215136000
-- description:    add replicas to rollout_plans; 0 means the catalog default applies
-- author:         platform-core
-- date:           2026-12-15T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (column with constant default; no table rewrite)
-- replica_impact: NONE (catalog-only DDL)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe; old writers omit the column)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_strategies.rollout_plans
    ADD COLUMN IF NOT EXISTS replicas INTEGER NOT NULL DEFAULT 0;

ALTER TABLE deployment_strategies.rollout_plans DROP CONSTRAINT IF EXISTS ds_plans_replicas_ck;
ALTER TABLE deployment_strategies.rollout_plans
    ADD CONSTRAINT ds_plans_replicas_ck CHECK (replicas >= 0 AND replicas <= 1000) NOT VALID;
