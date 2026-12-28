SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS deployment_strategies.idx_ds_exec_plan_fk;
