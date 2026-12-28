SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS policy_as_code.idx_policy_exceptions_status_fk;
