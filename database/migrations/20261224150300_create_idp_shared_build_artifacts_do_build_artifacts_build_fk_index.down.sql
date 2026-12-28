SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS deployment_orchestrator.idx_do_build_artifacts_build_fk;
