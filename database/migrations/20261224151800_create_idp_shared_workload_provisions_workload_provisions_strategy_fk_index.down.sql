SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS kubernetes_workload_provisioning.idx_fk_workload_provisions_strategy_fk;
