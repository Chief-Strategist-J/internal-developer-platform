SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS deployment_orchestrator.idx_do_process_outcome_run_fk;
