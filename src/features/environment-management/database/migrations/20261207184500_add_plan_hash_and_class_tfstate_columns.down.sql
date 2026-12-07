SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE environment_management.operation_ledger
    DROP COLUMN IF EXISTS plan_hash;

ALTER TABLE environment_management.env_classes
    DROP COLUMN IF EXISTS tf_state_kms_key_by_region,
    DROP COLUMN IF EXISTS tf_state_bucket;
