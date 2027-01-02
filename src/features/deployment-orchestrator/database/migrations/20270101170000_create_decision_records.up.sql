-- migration:      20270101170000
-- description:    create change approval decision records and their voters
-- author:         platform-core
-- date:           2027-01-01T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_orchestrator.decision_records (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL,
    version_no         INTEGER      NOT NULL,
    supersedes_id      VARCHAR(128) NULL,
    title              TEXT         NOT NULL,
    change_class       TEXT         NOT NULL,
    subject_ref        TEXT         NOT NULL DEFAULT '',
    quorum             INTEGER      NOT NULL,
    deadline           TIMESTAMPTZ  NOT NULL,
    status             VARCHAR(16)  NOT NULL DEFAULT 'OPEN',
    rationale          TEXT         NOT NULL DEFAULT '',
    follow_up_owner_id VARCHAR(255) NOT NULL DEFAULT '',
    adopted_by         VARCHAR(255) NOT NULL DEFAULT '',
    adopted_at         TIMESTAMPTZ  NULL,
    created_by         VARCHAR(255) NOT NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT do_decisions_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_decisions_supersedes_fk FOREIGN KEY (tenant_id, supersedes_id) REFERENCES deployment_orchestrator.decision_records (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_decisions_supersedes_uk UNIQUE (tenant_id, supersedes_id),
    CONSTRAINT do_decisions_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_decisions_text_ck CHECK (char_length(title) BETWEEN 1 AND 2000 AND char_length(change_class) BETWEEN 1 AND 2000 AND char_length(subject_ref) <= 2000 AND char_length(rationale) <= 2000),
    CONSTRAINT do_decisions_quorum_ck CHECK (quorum > 0),
    CONSTRAINT do_decisions_status_ck CHECK (status IN ('OPEN', 'ADOPTED')),
    CONSTRAINT do_decisions_adopted_ck CHECK (status = 'OPEN' OR (rationale <> '' AND follow_up_owner_id <> '' AND adopted_by <> '' AND adopted_at IS NOT NULL)),
    CONSTRAINT do_decisions_version_ck CHECK (version > 0 AND version_no > 0)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.decision_voters (
    tenant_id  VARCHAR(128) NOT NULL,
    record_id  VARCHAR(128) NOT NULL,
    voter_id   VARCHAR(255) NOT NULL,
    voter_name TEXT         NOT NULL,
    position   INTEGER      NOT NULL,
    choice     VARCHAR(8)   NULL,
    comment    TEXT         NOT NULL DEFAULT '',
    cast_at    TIMESTAMPTZ  NULL,
    CONSTRAINT do_decision_voters_pk PRIMARY KEY (tenant_id, record_id, voter_id),
    CONSTRAINT do_decision_voters_record_fk FOREIGN KEY (tenant_id, record_id) REFERENCES deployment_orchestrator.decision_records (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_decision_voters_choice_ck CHECK (choice IS NULL OR choice IN ('YES', 'NO', 'ABSTAIN')),
    CONSTRAINT do_decision_voters_dissent_ck CHECK (choice IS DISTINCT FROM 'NO' OR comment <> ''),
    CONSTRAINT do_decision_voters_comment_ck CHECK (char_length(comment) <= 2000)
);

CREATE OR REPLACE FUNCTION deployment_orchestrator.guard_decision_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'ADOPTED' THEN
        RAISE EXCEPTION 'an adopted decision record is immutable' USING ERRCODE = 'check_violation';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    NEW.updated_at = NOW();
    RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION deployment_orchestrator.guard_decision_voter() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM deployment_orchestrator.decision_records
               WHERE tenant_id = COALESCE(NEW.tenant_id, OLD.tenant_id) AND id = COALESCE(NEW.record_id, OLD.record_id) AND status = 'ADOPTED') THEN
        RAISE EXCEPTION 'the votes of an adopted decision record are immutable' USING ERRCODE = 'check_violation';
    END IF;
    RETURN COALESCE(NEW, OLD);
END $$;

DROP TRIGGER IF EXISTS do_decisions_immutable ON deployment_orchestrator.decision_records;
CREATE TRIGGER do_decisions_immutable BEFORE UPDATE OR DELETE ON deployment_orchestrator.decision_records
    FOR EACH ROW EXECUTE FUNCTION deployment_orchestrator.guard_decision_record();
DROP TRIGGER IF EXISTS do_decision_voters_immutable ON deployment_orchestrator.decision_voters;
CREATE TRIGGER do_decision_voters_immutable BEFORE INSERT OR UPDATE OR DELETE ON deployment_orchestrator.decision_voters
    FOR EACH ROW EXECUTE FUNCTION deployment_orchestrator.guard_decision_voter();

ALTER TABLE deployment_orchestrator.decision_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.decision_records FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.decision_voters ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.decision_voters FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS do_decisions_tenant_isolation ON deployment_orchestrator.decision_records;
CREATE POLICY do_decisions_tenant_isolation ON deployment_orchestrator.decision_records
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
DROP POLICY IF EXISTS do_decision_voters_tenant_isolation ON deployment_orchestrator.decision_voters;
CREATE POLICY do_decision_voters_tenant_isolation ON deployment_orchestrator.decision_voters
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_orchestrator') THEN
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.decision_records TO svc_deployment_orchestrator;
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.decision_voters TO svc_deployment_orchestrator;
    END IF;
END $$;
