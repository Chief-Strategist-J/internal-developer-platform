DROP POLICY IF EXISTS oncall_handoffs_worker ON incident_management.oncall_handoffs;
REVOKE SELECT ON incident_management.oncall_handoffs FROM svc_incident_management_worker;
DROP INDEX IF EXISTS incident_management.idx_oncall_handoffs_unescalated;
ALTER TABLE incident_management.oncall_handoffs DROP COLUMN IF EXISTS escalated_at;
ALTER TABLE incident_management.oncall_handoffs DROP COLUMN IF EXISTS escalation_tried_at;
DROP TABLE IF EXISTS incident_management.oncall_handoff_settings;
