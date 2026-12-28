-- migration:      20261226150230
-- description:    create the network change transition table and trigger
-- author:         platform-core
-- date:           2026-12-26T15:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.network_change_transitions (
    from_state VARCHAR(24) NOT NULL,
    to_state VARCHAR(24) NOT NULL,
    CONSTRAINT network_change_transitions_pk PRIMARY KEY (from_state, to_state)
);

INSERT INTO routing.network_change_transitions (from_state, to_state) VALUES
    ('VALIDATING', 'INVALID'),
    ('VALIDATING', 'PLANNED'),
    ('PLANNED', 'AWAITING_APPROVAL'),
    ('PLANNED', 'APPROVED'),
    ('AWAITING_APPROVAL', 'APPROVED'),
    ('AWAITING_APPROVAL', 'EXPIRED'),
    ('APPROVED', 'COMMITTING'),
    ('COMMITTING', 'AWAITING_SYNC'),
    ('AWAITING_SYNC', 'VERIFYING'),
    ('VERIFYING', 'SUCCEEDED'),
    ('COMMITTING', 'FAILED'),
    ('COMMITTING', 'PENDING_CONFIRMATION'),
    ('AWAITING_SYNC', 'FAILED'),
    ('AWAITING_SYNC', 'PENDING_CONFIRMATION'),
    ('VERIFYING', 'FAILED'),
    ('VERIFYING', 'PENDING_CONFIRMATION'),
    ('SUCCEEDED', 'ROLLED_BACK'),
    ('FAILED', 'ROLLED_BACK')
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION routing.enforce_change_transition()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF NEW.state IS DISTINCT FROM OLD.state AND NOT EXISTS (
        SELECT 1 FROM routing.network_change_transitions WHERE from_state = OLD.state AND to_state = NEW.state
    ) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'illegal network change transition';
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS network_changes_transition_trg ON routing.network_changes;
CREATE TRIGGER network_changes_transition_trg
    BEFORE UPDATE ON routing.network_changes
    FOR EACH ROW EXECUTE FUNCTION routing.enforce_change_transition();

REVOKE ALL ON routing.network_change_transitions FROM PUBLIC;
GRANT SELECT ON routing.network_change_transitions TO svc_routing;
