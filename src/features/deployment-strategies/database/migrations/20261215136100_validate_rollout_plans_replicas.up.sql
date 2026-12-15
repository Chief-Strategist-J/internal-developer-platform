-- migration:      20261215136100
-- description:    validate the NOT VALID replicas check added by 20261215136000
-- author:         platform-core
-- date:           2026-12-15T14:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (VALIDATE CONSTRAINT takes SHARE UPDATE EXCLUSIVE and does not block writes)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 5min
-- recipe:         CHECK

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE deployment_strategies.rollout_plans VALIDATE CONSTRAINT ds_plans_replicas_ck;
