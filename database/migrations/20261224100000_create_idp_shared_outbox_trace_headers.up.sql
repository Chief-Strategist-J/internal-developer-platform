-- migration:      20261224100000
-- description:    store the originating trace with each outbox event
-- author:         platform-core
-- date:           2026-12-24T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD NULLABLE COLUMN, THEN SET DEFAULT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE cost_allocation.outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE cost_allocation.outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE service_templates.template_outbox_events ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE service_templates.template_outbox_events ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE incident_management.outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE incident_management.outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE image_security.outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE image_security.outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE self_service_provisioning.outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE self_service_provisioning.outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE slo_management.slo_outbox_events ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE slo_management.slo_outbox_events ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE deployment_orchestrator.outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE deployment_orchestrator.outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE gitops_reconciliation.gitops_outbox_events ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE gitops_reconciliation.gitops_outbox_events ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
ALTER TABLE role_based_access_control.rbac_audit_outbox ADD COLUMN IF NOT EXISTS headers jsonb;
ALTER TABLE role_based_access_control.rbac_audit_outbox ALTER COLUMN headers SET DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', nullif(current_setting('app.traceparent', true), '')));
