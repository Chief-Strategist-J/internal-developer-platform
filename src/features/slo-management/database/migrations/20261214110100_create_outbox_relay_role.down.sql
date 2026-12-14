SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS slo_outbox_events_relay_select ON slo_management.slo_outbox_events;
REVOKE SELECT ON slo_management.slo_outbox_events FROM cdc_slo_management;
REVOKE USAGE ON SCHEMA slo_management FROM cdc_slo_management;
