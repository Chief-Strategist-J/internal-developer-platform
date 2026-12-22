SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX IF EXISTS incident_management.idx_incidents_tenant_service_state_id;
