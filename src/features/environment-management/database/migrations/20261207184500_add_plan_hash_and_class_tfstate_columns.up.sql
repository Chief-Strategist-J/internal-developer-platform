-- migration:      20261207184500
-- description:    add plan_hash to operation_ledger and tf_state_bucket, tf_state_kms_key_by_region to env_classes
-- author:         platform-core
-- date:           2026-12-07T18:45:00Z
-- reversible:     YES
-- lock_impact:    LOW (metadata-only ADD COLUMN IF NOT EXISTS with defaults)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         ALTER

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE environment_management.env_classes
    ADD COLUMN IF NOT EXISTS tf_state_bucket VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tf_state_kms_key_by_region JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE environment_management.operation_ledger
    ADD COLUMN IF NOT EXISTS plan_hash VARCHAR(128) NOT NULL DEFAULT '';
