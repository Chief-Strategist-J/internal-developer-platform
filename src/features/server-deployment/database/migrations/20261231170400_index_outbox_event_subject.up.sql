-- migration:      20261231170400
-- description:    index audit events by their job or plan
-- author:         platform-core
-- date:           2026-12-31T17:04:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_outbox_events_subject ON server_deployment.outbox_events (tenant_id, (payload_json->>'subjectId'), occurred_at DESC, id DESC);
