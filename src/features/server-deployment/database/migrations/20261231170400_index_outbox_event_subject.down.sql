-- migration:      20261231170400
-- reversible:     YES

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS server_deployment.idx_outbox_events_subject;
