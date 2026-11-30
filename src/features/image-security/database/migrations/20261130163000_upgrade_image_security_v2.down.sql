SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE image_security.image_scans NO FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.image_scan_transitions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.security_waivers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.runtime_digest_inventory NO FORCE ROW LEVEL SECURITY;

DROP TRIGGER IF EXISTS trg_is_scans_immutable_identity ON image_security.image_scans;
DROP TRIGGER IF EXISTS trg_is_waivers_immutable_identity ON image_security.security_waivers;
DROP FUNCTION IF EXISTS image_security.enforce_immutable_identity();

ALTER TABLE image_security.image_scan_transitions
    DROP CONSTRAINT IF EXISTS is_trans_scan_fk;
ALTER TABLE image_security.image_scan_transitions
    ADD CONSTRAINT is_trans_scan_fk
    FOREIGN KEY (scan_id) REFERENCES image_security.image_scans(id) ON DELETE CASCADE;

DROP TABLE IF EXISTS image_security.tenant_ref;
