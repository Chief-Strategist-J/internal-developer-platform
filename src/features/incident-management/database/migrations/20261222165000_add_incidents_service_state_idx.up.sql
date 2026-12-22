SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX IF NOT EXISTS idx_incidents_tenant_service_state_id
    ON incident_management.incidents (tenant_id, service, state, id);
