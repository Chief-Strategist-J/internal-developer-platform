SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_slo_processed_event ON slo_management.processed_events (tenant_id, event_id);
