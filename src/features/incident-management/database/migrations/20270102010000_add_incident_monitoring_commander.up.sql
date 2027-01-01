-- migration:      20270102010000
-- description:    allow the monitoring incident state and record the incident commander (BR-INC-02, BR-INC-04)
-- author:         platform-core
-- date:           2027-01-02T01:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (nullable column, NOT VALID check validated separately)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN | CHECK | TRIGGER

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE incident_management.incidents ADD COLUMN IF NOT EXISTS commander_user_id VARCHAR(128);

ALTER TABLE incident_management.incidents DROP CONSTRAINT IF EXISTS incidents_state_ck;
ALTER TABLE incident_management.incidents ADD CONSTRAINT incidents_state_ck
    CHECK (state IN ('declared', 'on_call_paged', 'acknowledged', 'monitoring', 'resolved')) NOT VALID;
ALTER TABLE incident_management.incidents VALIDATE CONSTRAINT incidents_state_ck;

CREATE OR REPLACE FUNCTION incident_management.incidents_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.state = 'resolved'
       OR (OLD.state IN ('acknowledged', 'monitoring') AND NEW.state NOT IN ('acknowledged', 'monitoring', 'resolved'))
       OR (NEW.state = 'monitoring' AND OLD.state NOT IN ('acknowledged', 'monitoring'))
       OR NEW.fingerprint <> OLD.fingerprint OR NEW.tenant_id <> OLD.tenant_id THEN
        RAISE EXCEPTION 'incident_management: incident update is rejected' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;
