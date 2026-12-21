DROP TRIGGER IF EXISTS trg_identity_audit_append_only ON identity_integration.identity_audit_events;
DROP FUNCTION IF EXISTS identity_integration.prevent_audit_mutation();
