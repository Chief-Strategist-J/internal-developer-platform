SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS secrets_management.idx_lease_retrievals_lease_fk;
