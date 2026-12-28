SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS infrastructure_as_code.idx_iac_prog_run_ws_fk;
