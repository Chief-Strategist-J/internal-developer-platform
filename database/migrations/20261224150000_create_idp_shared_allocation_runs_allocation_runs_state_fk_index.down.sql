SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS cost_allocation.idx_allocation_runs_state_fk;
