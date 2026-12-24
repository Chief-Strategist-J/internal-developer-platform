SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS disaster_recovery.idx_dr_plans_topology_fk;
