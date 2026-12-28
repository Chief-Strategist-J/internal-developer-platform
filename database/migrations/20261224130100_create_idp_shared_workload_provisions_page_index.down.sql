SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS kubernetes_workload_provisioning.idx_workload_provisions_page;
