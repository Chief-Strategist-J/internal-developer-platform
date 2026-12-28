SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS infrastructure_as_code.idx_iac_targets_env_fk;
