-- migration:      20261231160000
-- description:    drop the activity index and the CANCELLED discovery status
-- reversible:     YES
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS server_deployment.idx_outbox_events_aggregate;
UPDATE server_deployment.discovery_jobs SET status = 'FAILED' WHERE status = 'CANCELLED';
ALTER TABLE server_deployment.discovery_jobs DROP CONSTRAINT IF EXISTS discovery_jobs_status_ck;
ALTER TABLE server_deployment.discovery_jobs ADD CONSTRAINT discovery_jobs_status_ck CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED'));
