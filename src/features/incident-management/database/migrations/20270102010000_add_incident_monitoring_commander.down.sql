UPDATE incident_management.incidents SET state = 'acknowledged' WHERE state = 'monitoring';
ALTER TABLE incident_management.incidents DROP CONSTRAINT IF EXISTS incidents_state_ck;
ALTER TABLE incident_management.incidents ADD CONSTRAINT incidents_state_ck
    CHECK (state IN ('declared', 'on_call_paged', 'acknowledged', 'resolved'));
ALTER TABLE incident_management.incidents DROP COLUMN IF EXISTS commander_user_id;
CREATE OR REPLACE FUNCTION incident_management.incidents_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.state = 'resolved' OR (OLD.state = 'acknowledged' AND NEW.state NOT IN ('acknowledged', 'resolved'))
       OR NEW.fingerprint <> OLD.fingerprint OR NEW.tenant_id <> OLD.tenant_id THEN
        RAISE EXCEPTION 'incident_management: incident update is rejected' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;
