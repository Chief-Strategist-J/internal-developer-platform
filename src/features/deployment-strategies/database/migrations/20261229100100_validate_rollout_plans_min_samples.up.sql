-- migration:      20261229100100
-- description:    validate the min_samples check
-- author:         platform-core
-- date:           2026-12-29T10:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (does not block writes)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 5min

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE deployment_strategies.rollout_plans VALIDATE CONSTRAINT ds_plans_min_samples_ck;
