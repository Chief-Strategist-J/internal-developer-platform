-- migration:      20261231160000
-- description:    allow CANCELLED discovery jobs and index server activity
-- author:         platform-core
-- date:           2026-12-31T16:00:00Z
-- reversible:     YES
-- lock_impact:    MEDIUM
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         CHECK NOT VALID + VALIDATE | INDEX

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.discovery_jobs DROP CONSTRAINT IF EXISTS discovery_jobs_status_ck;
ALTER TABLE server_deployment.discovery_jobs ADD CONSTRAINT discovery_jobs_status_ck CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED')) NOT VALID;
ALTER TABLE server_deployment.discovery_jobs VALIDATE CONSTRAINT discovery_jobs_status_ck;
CREATE INDEX IF NOT EXISTS idx_outbox_events_aggregate ON server_deployment.outbox_events (tenant_id, aggregate_type, aggregate_id, occurred_at DESC, id DESC);
