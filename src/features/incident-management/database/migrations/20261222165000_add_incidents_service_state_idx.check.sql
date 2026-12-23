SELECT 'idx_incidents_tenant_service_state_id missing' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_indexes
    WHERE schemaname = 'incident_management'
      AND tablename = 'incidents'
      AND indexname = 'idx_incidents_tenant_service_state_id'
);
