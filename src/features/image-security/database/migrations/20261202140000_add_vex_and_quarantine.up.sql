-- migration:      20261202140000
-- description:    add digest-bound vex_statements and digest_quarantines tables per Data Contract v2.0 I-A.3
-- author:         platform-core
-- date:           2026-12-02T14:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         support D05 digest-level VEX and RB-I1/EC-44 digest quarantine enforcement
-- entity:         image_security
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | TRIGGER | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS image_security.vex_statements (
    tenant_id       VARCHAR(128) NOT NULL,
    id              VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id       VARCHAR(128) NOT NULL,
    image_digest    VARCHAR(128) NOT NULL,
    cve_id          VARCHAR(64)  NOT NULL,
    status          VARCHAR(32)  NOT NULL,
    justification   TEXT         NOT NULL,
    approved_by     VARCHAR(128) NOT NULL,
    expires_at      TIMESTAMPTZ  NOT NULL,
    correlation_id  UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by      TEXT         NOT NULL DEFAULT 'system',
    version         BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT vex_statements_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT vex_statements_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_vex_tenant_fk FOREIGN KEY (tenant_id) REFERENCES image_security.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_vex_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT is_vex_status_ck CHECK (status IN ('not_affected', 'affected', 'fixed', 'under_investigation')),
    CONSTRAINT is_vex_cve_nonempty_ck CHECK (cve_id <> '' AND cve_id = btrim(cve_id))
);

CREATE INDEX IF NOT EXISTS idx_is_vex_tenant_digest
    ON image_security.vex_statements (tenant_id, image_digest, expires_at DESC);

DROP TRIGGER IF EXISTS trg_is_vex_immutable_identity ON image_security.vex_statements;
CREATE TRIGGER trg_is_vex_immutable_identity
    BEFORE UPDATE ON image_security.vex_statements
    FOR EACH ROW EXECUTE FUNCTION image_security.enforce_immutable_identity();

ALTER TABLE image_security.vex_statements ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.vex_statements FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS p_is_vex_tenant ON image_security.vex_statements;
CREATE POLICY p_is_vex_tenant ON image_security.vex_statements
    USING (tenant_id = current_setting('app.current_tenant_id', true));

COMMENT ON TABLE image_security.vex_statements IS 'Digest-bound VEX statements (D05, Data Contract v2.0 critical entity)';

CREATE TABLE IF NOT EXISTS image_security.digest_quarantines (
    tenant_id       VARCHAR(128) NOT NULL,
    id              VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id       VARCHAR(128) NOT NULL,
    image_digest    VARCHAR(128) NOT NULL,
    reason          TEXT         NOT NULL,
    playbook_ref    VARCHAR(64)  NOT NULL DEFAULT 'RB-I1',
    revoked_by      VARCHAR(128) NOT NULL,
    active          BOOLEAN      NOT NULL DEFAULT TRUE,
    correlation_id  UUID         NOT NULL DEFAULT gen_random_uuid(),
    revoked_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by      TEXT         NOT NULL DEFAULT 'system',
    CONSTRAINT digest_quarantines_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT digest_quarantines_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_quar_tenant_fk FOREIGN KEY (tenant_id) REFERENCES image_security.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_quar_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$')
);

CREATE INDEX IF NOT EXISTS idx_is_quar_tenant_digest
    ON image_security.digest_quarantines (tenant_id, image_digest, active);

DROP TRIGGER IF EXISTS trg_is_quar_immutable_identity ON image_security.digest_quarantines;
CREATE TRIGGER trg_is_quar_immutable_identity
    BEFORE UPDATE ON image_security.digest_quarantines
    FOR EACH ROW EXECUTE FUNCTION image_security.enforce_immutable_identity();

ALTER TABLE image_security.digest_quarantines ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.digest_quarantines FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS p_is_quar_tenant ON image_security.digest_quarantines;
CREATE POLICY p_is_quar_tenant ON image_security.digest_quarantines
    USING (tenant_id = current_setting('app.current_tenant_id', true));

COMMENT ON TABLE image_security.digest_quarantines IS 'Quarantined immutable digests (RB-I1/EC-44, Data Contract v2.0 critical ledger)';

GRANT SELECT, INSERT, UPDATE ON image_security.vex_statements TO svc_image_security;
GRANT SELECT, INSERT, UPDATE ON image_security.digest_quarantines TO svc_image_security;
