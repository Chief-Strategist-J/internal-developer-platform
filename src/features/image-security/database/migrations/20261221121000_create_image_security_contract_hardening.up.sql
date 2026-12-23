SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE image_security.image_scan_transitions
    DROP CONSTRAINT IF EXISTS is_trans_scan_fk;

ALTER TABLE image_security.image_scan_transitions
    ADD CONSTRAINT is_trans_scan_fk
    FOREIGN KEY (scan_id) REFERENCES image_security.image_scans(id) ON DELETE RESTRICT NOT VALID;

ALTER TABLE image_security.image_scan_transitions
    VALIDATE CONSTRAINT is_trans_scan_fk;

CREATE TABLE IF NOT EXISTS image_security.outbox (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'v1',
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL,
    CONSTRAINT image_security_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT image_security_outbox_tenant_fk FOREIGN KEY (tenant_id) REFERENCES image_security.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT image_security_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT image_security_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT image_security_outbox_agg_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT image_security_outbox_evt_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT image_security_outbox_payload_ck CHECK (jsonb_typeof(payload_json) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_image_security_outbox_unpub
    ON image_security.outbox (occurred_at)
    WHERE published_at IS NULL;

CREATE OR REPLACE FUNCTION image_security.outbox_guard_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'image_security.outbox is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'image_security.outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on image_security.outbox';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_image_security_outbox_immutable ON image_security.outbox;
CREATE TRIGGER trg_image_security_outbox_immutable
    BEFORE UPDATE OR DELETE ON image_security.outbox
    FOR EACH ROW EXECUTE FUNCTION image_security.outbox_guard_immutable();

ALTER TABLE image_security.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS image_security_outbox_tenant_isolation ON image_security.outbox;
CREATE POLICY image_security_outbox_tenant_isolation ON image_security.outbox
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    );

DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['image_scans', 'image_scan_transitions', 'runtime_digest_inventory'] LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON image_security.%I', t || '_tenant_isolation', t);
        EXECUTE format(
            $p$CREATE POLICY %I ON image_security.%I
               USING (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
               )
               WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))$p$,
            t || '_tenant_isolation', t
        );
    END LOOP;
END $$;

REVOKE ALL ON image_security.outbox FROM PUBLIC;
GRANT USAGE ON SCHEMA image_security TO svc_image_security, svc_platform_worker;
GRANT SELECT, INSERT ON image_security.outbox TO svc_image_security;
GRANT SELECT ON image_security.image_scans, image_security.image_scan_transitions, image_security.security_waivers, image_security.runtime_digest_inventory, image_security.vex_statements, image_security.digest_quarantines, image_security.outbox TO svc_platform_worker;
GRANT UPDATE (published_at) ON image_security.outbox TO svc_image_security, svc_platform_worker;
