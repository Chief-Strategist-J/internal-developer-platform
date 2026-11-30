-- migration:      20261130163000
-- description:    upgrade image_security schema to Data Contract v2.0 (forced RLS, immutability triggers, tenant_ref, no CASCADE)
-- author:         platform-core
-- date:           2026-11-30T16:30:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  metadata & triggers only
-- reason:         satisfy DC-18 (no CASCADE on critical tables), DC-21 (identity immutability), DC-71 (tenant_ref), DC-72 (forced RLS)
-- entity:         image_security
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | TRIGGER | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS image_security.tenant_ref (
    tenant_id VARCHAR(128) PRIMARY KEY CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE image_security.image_scan_transitions
    DROP CONSTRAINT IF EXISTS is_trans_scan_fk;

ALTER TABLE image_security.image_scan_transitions
    ADD CONSTRAINT is_trans_scan_fk
    FOREIGN KEY (scan_id) REFERENCES image_security.image_scans(id) ON DELETE RESTRICT;

CREATE OR REPLACE FUNCTION image_security.enforce_immutable_identity()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.id <> OLD.id
       OR NEW.public_id <> OLD.public_id
       OR NEW.tenant_id <> OLD.tenant_id
       OR NEW.correlation_id <> OLD.correlation_id THEN
        RAISE EXCEPTION 'DC-21 violation: immutable identity columns (id, public_id, tenant_id, correlation_id) cannot be modified';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_is_scans_immutable_identity ON image_security.image_scans;
CREATE TRIGGER trg_is_scans_immutable_identity
    BEFORE UPDATE ON image_security.image_scans
    FOR EACH ROW EXECUTE FUNCTION image_security.enforce_immutable_identity();

DROP TRIGGER IF EXISTS trg_is_waivers_immutable_identity ON image_security.security_waivers;
CREATE TRIGGER trg_is_waivers_immutable_identity
    BEFORE UPDATE ON image_security.security_waivers
    FOR EACH ROW EXECUTE FUNCTION image_security.enforce_immutable_identity();

ALTER TABLE image_security.image_scans FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.image_scan_transitions FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.security_waivers FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.runtime_digest_inventory FORCE ROW LEVEL SECURITY;

GRANT SELECT, INSERT, UPDATE ON image_security.tenant_ref TO svc_image_security;
