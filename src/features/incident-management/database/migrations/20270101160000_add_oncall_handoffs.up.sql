-- migration:      20270101160000
-- description:    add on-call handoffs and their notes with tenant RLS (BR-INC-01..04)
-- author:         platform-core
-- date:           2027-01-01T16:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for new tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS incident_management.oncall_handoffs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    from_user_id VARCHAR(128) NOT NULL,
    to_user_id VARCHAR(128) NOT NULL,
    state VARCHAR(16) NOT NULL,
    version INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ,
    CONSTRAINT oncall_handoffs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT oncall_handoffs_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT oncall_handoffs_users_ck CHECK (from_user_id <> '' AND to_user_id <> '' AND from_user_id <> to_user_id),
    CONSTRAINT oncall_handoffs_state_ck CHECK (state IN ('submitted', 'accepted')),
    CONSTRAINT oncall_handoffs_version_ck CHECK (version >= 1),
    CONSTRAINT oncall_handoffs_accepted_ck CHECK ((state = 'accepted') = (accepted_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_oncall_handoffs_recent
    ON incident_management.oncall_handoffs (tenant_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS incident_management.oncall_handoff_notes (
    tenant_id VARCHAR(128) NOT NULL,
    handoff_id VARCHAR(128) NOT NULL,
    position INTEGER NOT NULL,
    incident_id VARCHAR(128),
    body TEXT NOT NULL,
    severity VARCHAR(8) NOT NULL,
    incident_state VARCHAR(16) NOT NULL,
    needs_confirmation BOOLEAN NOT NULL,
    due_at TIMESTAMPTZ,
    read_back_at TIMESTAMPTZ,
    owner_user_id VARCHAR(128) NOT NULL DEFAULT '',
    confirmed_at TIMESTAMPTZ,
    CONSTRAINT oncall_handoff_notes_pk PRIMARY KEY (tenant_id, handoff_id, position),
    CONSTRAINT oncall_handoff_notes_handoff_fk FOREIGN KEY (tenant_id, handoff_id)
        REFERENCES incident_management.oncall_handoffs (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT oncall_handoff_notes_incident_fk FOREIGN KEY (tenant_id, incident_id)
        REFERENCES incident_management.incidents (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT oncall_handoff_notes_position_ck CHECK (position >= 1 AND body <> ''),
    CONSTRAINT oncall_handoff_notes_confirm_ck CHECK (confirmed_at IS NULL OR (needs_confirmation AND owner_user_id <> ''))
);

CREATE INDEX IF NOT EXISTS idx_oncall_handoff_notes_incident
    ON incident_management.oncall_handoff_notes (tenant_id, incident_id)
    WHERE incident_id IS NOT NULL;

CREATE OR REPLACE FUNCTION incident_management.oncall_handoffs_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.state = 'accepted' THEN
        RAISE EXCEPTION 'incident_management: an accepted handoff is final' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS oncall_handoffs_guard_update ON incident_management.oncall_handoffs;
CREATE TRIGGER oncall_handoffs_guard_update
    BEFORE UPDATE ON incident_management.oncall_handoffs
    FOR EACH ROW EXECUTE FUNCTION incident_management.oncall_handoffs_guard_update();

ALTER TABLE incident_management.oncall_handoffs ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_handoffs FORCE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_handoff_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_handoff_notes FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS oncall_handoffs_tenant ON incident_management.oncall_handoffs;
CREATE POLICY oncall_handoffs_tenant ON incident_management.oncall_handoffs
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS oncall_handoff_notes_tenant ON incident_management.oncall_handoff_notes;
CREATE POLICY oncall_handoff_notes_tenant ON incident_management.oncall_handoff_notes
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON incident_management.oncall_handoffs, incident_management.oncall_handoff_notes FROM PUBLIC;
GRANT SELECT, INSERT ON incident_management.oncall_handoffs, incident_management.oncall_handoff_notes TO svc_incident_management;
GRANT UPDATE (state, version, accepted_at) ON incident_management.oncall_handoffs TO svc_incident_management;
GRANT UPDATE (read_back_at, owner_user_id, confirmed_at) ON incident_management.oncall_handoff_notes TO svc_incident_management;
