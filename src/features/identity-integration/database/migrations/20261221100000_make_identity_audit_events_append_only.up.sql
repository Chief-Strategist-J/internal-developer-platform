-- description:    enforce append-only immutability (DC-65) on identity_integration.identity_audit_events

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE OR REPLACE FUNCTION identity_integration.prevent_audit_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
    RAISE EXCEPTION 'identity_audit_events is append-only (DC-65)' USING ERRCODE = '42501';
END;
$$;

DROP TRIGGER IF EXISTS trg_identity_audit_append_only ON identity_integration.identity_audit_events;
CREATE TRIGGER trg_identity_audit_append_only
    BEFORE UPDATE OR DELETE ON identity_integration.identity_audit_events
    FOR EACH ROW EXECUTE FUNCTION identity_integration.prevent_audit_mutation();

REVOKE UPDATE, DELETE ON identity_integration.identity_audit_events FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_identity_integration') THEN
        REVOKE UPDATE, DELETE ON identity_integration.identity_audit_events FROM svc_identity_integration;
    END IF;
END $$;
