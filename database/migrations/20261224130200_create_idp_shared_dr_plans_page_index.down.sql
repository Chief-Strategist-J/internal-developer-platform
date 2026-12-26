SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS disaster_recovery.idx_dr_plans_page;
