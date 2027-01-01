-- migration:      20270101190000
-- description:    add tenant member settings (seat limit, photo size) and member profile photos
-- author:         platform-core
-- date:           2027-01-01T19:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS identity_integration.identity_member_settings (
    tenant_id       VARCHAR(128) NOT NULL,
    seat_limit      INTEGER,
    max_photo_bytes BIGINT,
    correlation_id  UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by      TEXT         NOT NULL,
    version         BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_member_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT identity_member_settings_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT identity_member_settings_seats_ck CHECK (seat_limit > 0),
    CONSTRAINT identity_member_settings_photo_ck CHECK (max_photo_bytes > 0)
);

CREATE TABLE IF NOT EXISTS identity_integration.identity_member_photos (
    tenant_id      VARCHAR(128) NOT NULL,
    user_id        VARCHAR(128) NOT NULL,
    content_type   VARCHAR(32)  NOT NULL,
    data           BYTEA        NOT NULL,
    correlation_id UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT identity_member_photos_pk PRIMARY KEY (tenant_id, user_id),
    CONSTRAINT identity_member_photos_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES identity_integration.identity_users(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT identity_member_photos_type_ck CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp'))
);

ALTER TABLE identity_integration.identity_member_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_member_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_member_settings_tenant ON identity_integration.identity_member_settings;
CREATE POLICY p_id_member_settings_tenant ON identity_integration.identity_member_settings USING (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE identity_integration.identity_member_photos ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_member_photos FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_member_photos_tenant ON identity_integration.identity_member_photos;
CREATE POLICY p_id_member_photos_tenant ON identity_integration.identity_member_photos USING (tenant_id = current_setting('app.current_tenant_id', true));

GRANT SELECT, INSERT, UPDATE ON identity_integration.identity_member_settings TO svc_identity_integration;
GRANT SELECT, INSERT, UPDATE, DELETE ON identity_integration.identity_member_photos TO svc_identity_integration;
