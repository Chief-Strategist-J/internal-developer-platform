-- migration:      20261212100300
-- description:    add SHA-256 hash-chain columns to audit_events and append-only audit_chain_roots (Merkle roots anchored to WORM)
-- author:         platform-core
-- date:           2026-12-12T10:03:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    ALTER TABLE ADD COLUMN nullable without default (metadata only), CREATE UNIQUE INDEX on new column, CREATE TABLE (new relation)
-- replica_impact: negligible
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1 (columns nullable)
-- reason:         tamper-evident integrity tier (P0-02): per-tenant hash chain plus batched Merkle roots
-- entity:         platform_audit_trail.audit_events, platform_audit_trail.audit_chain_roots
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         ADD COLUMN | CHECK | UNIQUE INDEX | TABLE | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE platform_audit_trail.audit_events
    ADD COLUMN IF NOT EXISTS chain_seq BIGINT CONSTRAINT audit_events_chain_seq_ck CHECK (chain_seq > 0),
    ADD COLUMN IF NOT EXISTS prev_hash BYTEA CONSTRAINT audit_events_prev_hash_ck CHECK (octet_length(prev_hash) = 32),
    ADD COLUMN IF NOT EXISTS event_hash BYTEA CONSTRAINT audit_events_event_hash_ck CHECK (octet_length(event_hash) = 32),
    ADD COLUMN IF NOT EXISTS chain_nonce BYTEA CONSTRAINT audit_events_chain_ck CHECK (num_nulls(chain_seq, event_hash, chain_nonce) IN (0, 3));

CREATE UNIQUE INDEX IF NOT EXISTS audit_events_tenant_chain_seq_uq
    ON platform_audit_trail.audit_events (tenant_id, chain_seq)
    WHERE chain_seq IS NOT NULL;

CREATE TABLE IF NOT EXISTS platform_audit_trail.audit_chain_roots (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    from_seq BIGINT NOT NULL,
    to_seq BIGINT NOT NULL,
    leaf_count INT NOT NULL,
    merkle_root BYTEA NOT NULL,
    worm_ref TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT audit_chain_roots_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT audit_chain_roots_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT audit_chain_roots_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT audit_chain_roots_worm_ref_ck CHECK (worm_ref <> '' AND worm_ref = btrim(worm_ref)),
    CONSTRAINT audit_chain_roots_range_ck CHECK (from_seq > 0 AND to_seq >= from_seq),
    CONSTRAINT audit_chain_roots_leaf_count_ck CHECK (leaf_count > 0),
    CONSTRAINT audit_chain_roots_root_ck CHECK (octet_length(merkle_root) = 32),
    CONSTRAINT audit_chain_roots_range_uq UNIQUE (tenant_id, from_seq, to_seq)
);

COMMENT ON TABLE platform_audit_trail.audit_chain_roots IS 'Append-only Merkle roots over audit_events chain ranges, each anchored to WORM storage (P0-02).';

CREATE OR REPLACE FUNCTION platform_audit_trail.audit_chain_roots_reject_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'platform_audit_trail: % on audit_chain_roots is rejected, audit records are append-only', TG_OP USING ERRCODE = 'P0001';
END
$$;

DROP TRIGGER IF EXISTS audit_chain_roots_no_update ON platform_audit_trail.audit_chain_roots;
CREATE TRIGGER audit_chain_roots_no_update
    BEFORE UPDATE ON platform_audit_trail.audit_chain_roots
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_chain_roots_reject_mutation();

DROP TRIGGER IF EXISTS audit_chain_roots_no_delete ON platform_audit_trail.audit_chain_roots;
CREATE TRIGGER audit_chain_roots_no_delete
    BEFORE DELETE ON platform_audit_trail.audit_chain_roots
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_chain_roots_reject_mutation();

DROP TRIGGER IF EXISTS audit_chain_roots_no_truncate ON platform_audit_trail.audit_chain_roots;
CREATE TRIGGER audit_chain_roots_no_truncate
    BEFORE TRUNCATE ON platform_audit_trail.audit_chain_roots
    FOR EACH STATEMENT EXECUTE FUNCTION platform_audit_trail.audit_chain_roots_reject_mutation();

ALTER TABLE platform_audit_trail.audit_chain_roots ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.audit_chain_roots FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS audit_chain_roots_select_tenant ON platform_audit_trail.audit_chain_roots;
CREATE POLICY audit_chain_roots_select_tenant ON platform_audit_trail.audit_chain_roots
    FOR SELECT TO svc_platform_audit_trail USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_chain_roots_insert_tenant ON platform_audit_trail.audit_chain_roots;
CREATE POLICY audit_chain_roots_insert_tenant ON platform_audit_trail.audit_chain_roots
    FOR INSERT TO svc_platform_audit_trail WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_chain_roots_relay_select ON platform_audit_trail.audit_chain_roots;
CREATE POLICY audit_chain_roots_relay_select ON platform_audit_trail.audit_chain_roots
    FOR SELECT TO svc_platform_audit_trail_relay USING (true);

DROP POLICY IF EXISTS audit_chain_roots_relay_insert ON platform_audit_trail.audit_chain_roots;
CREATE POLICY audit_chain_roots_relay_insert ON platform_audit_trail.audit_chain_roots
    FOR INSERT TO svc_platform_audit_trail_relay WITH CHECK (true);

REVOKE ALL ON platform_audit_trail.audit_chain_roots FROM PUBLIC;
GRANT SELECT, INSERT ON platform_audit_trail.audit_chain_roots TO svc_platform_audit_trail, svc_platform_audit_trail_relay;
