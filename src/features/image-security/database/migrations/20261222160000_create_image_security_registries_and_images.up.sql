SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS image_security.registries (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(63) NOT NULL,
    type VARCHAR(32) NOT NULL,
    url VARCHAR(512) NOT NULL,
    namespace VARCHAR(255) NOT NULL DEFAULT '',
    auth_type VARCHAR(32) NOT NULL,
    credential_ref VARCHAR(512) NULL,
    has_credentials BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(32) NOT NULL DEFAULT 'UNVERIFIED',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    last_tested_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NULL,
    CONSTRAINT is_registries_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT is_registries_tenant_fk FOREIGN KEY (tenant_id) REFERENCES image_security.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_registries_tenant_name_uk UNIQUE (tenant_id, name),
    CONSTRAINT is_registries_id_fmt_ck CHECK (id ~ '^reg_[0-9a-f]{26}$'),
    CONSTRAINT is_registries_name_fmt_ck CHECK (name ~ '^[a-z][a-z0-9-]{1,62}$'),
    CONSTRAINT is_registries_type_ck CHECK (type IN ('DOCKER_HUB', 'GHCR', 'ECR', 'ARTIFACT_REGISTRY', 'ACR', 'HARBOR', 'GENERIC_V2')),
    CONSTRAINT is_registries_url_ck CHECK (url <> '' AND url = btrim(url)),
    CONSTRAINT is_registries_auth_type_ck CHECK (auth_type IN ('ANONYMOUS', 'BASIC', 'TOKEN', 'CLOUD_IAM')),
    CONSTRAINT is_registries_status_ck CHECK (status IN ('UNVERIFIED', 'VERIFIED', 'FAILED', 'DISABLED')),
    CONSTRAINT is_registries_version_ck CHECK (version >= 1)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_is_registries_single_default
    ON image_security.registries (tenant_id)
    WHERE is_default = TRUE;

CREATE INDEX IF NOT EXISTS idx_is_registries_tenant_type_id
    ON image_security.registries (tenant_id, type, id);

CREATE TABLE IF NOT EXISTS image_security.images (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    registry_id VARCHAR(128) NOT NULL,
    repository VARCHAR(255) NOT NULL,
    digest VARCHAR(128) NOT NULL,
    tags_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    size_bytes BIGINT NULL,
    os VARCHAR(32) NULL,
    architecture VARCHAR(32) NULL,
    pushed_at TIMESTAMPTZ NULL,
    app_id VARCHAR(128) NULL,
    build_id VARCHAR(128) NULL,
    signed BOOLEAN NOT NULL DEFAULT FALSE,
    scan_status VARCHAR(32) NOT NULL DEFAULT 'NOT_SCANNED',
    scan_critical INTEGER NULL,
    scan_high INTEGER NULL,
    scan_medium INTEGER NULL,
    scan_low INTEGER NULL,
    scanned_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT is_images_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT is_images_tenant_fk FOREIGN KEY (tenant_id) REFERENCES image_security.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_images_registry_fk FOREIGN KEY (tenant_id, registry_id) REFERENCES image_security.registries(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT is_images_reg_repo_digest_uk UNIQUE (tenant_id, registry_id, repository, digest),
    CONSTRAINT is_images_id_fmt_ck CHECK (id ~ '^img_[0-9a-f]{26}$'),
    CONSTRAINT is_images_repo_ck CHECK (repository <> '' AND repository = btrim(repository)),
    CONSTRAINT is_images_digest_sha256_ck CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT is_images_tags_array_ck CHECK (jsonb_typeof(tags_json) = 'array'),
    CONSTRAINT is_images_size_nonneg_ck CHECK (size_bytes IS NULL OR size_bytes >= 0),
    CONSTRAINT is_images_app_id_ck CHECK (app_id IS NULL OR app_id ~ '^app_[0-9a-f]{26}$'),
    CONSTRAINT is_images_build_id_ck CHECK (build_id IS NULL OR build_id ~ '^bld_[0-9a-f]{26}$'),
    CONSTRAINT is_images_scan_status_ck CHECK (scan_status IN ('NOT_SCANNED', 'PENDING', 'PASSED', 'FAILED', 'WAIVED', 'QUARANTINED'))
);

CREATE INDEX IF NOT EXISTS idx_is_images_tenant_filters
    ON image_security.images (tenant_id, registry_id, repository, app_id, digest, id);

CREATE OR REPLACE FUNCTION image_security.guard_registries_immutable_identity()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'immutable identity column changed on image_security.%', TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_is_registries_immutable_identity ON image_security.registries;
CREATE TRIGGER trg_is_registries_immutable_identity
    BEFORE UPDATE ON image_security.registries
    FOR EACH ROW EXECUTE FUNCTION image_security.guard_registries_immutable_identity();

DROP TRIGGER IF EXISTS trg_is_images_immutable_identity ON image_security.images;
CREATE TRIGGER trg_is_images_immutable_identity
    BEFORE UPDATE ON image_security.images
    FOR EACH ROW EXECUTE FUNCTION image_security.guard_registries_immutable_identity();

ALTER TABLE image_security.registries ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.registries FORCE ROW LEVEL SECURITY;
ALTER TABLE image_security.images ENABLE ROW LEVEL SECURITY;
ALTER TABLE image_security.images FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS registries_tenant_isolation ON image_security.registries;
CREATE POLICY registries_tenant_isolation ON image_security.registries
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DROP POLICY IF EXISTS images_tenant_isolation ON image_security.images;
CREATE POLICY images_tenant_isolation ON image_security.images
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON image_security.registries, image_security.images FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON image_security.registries TO svc_image_security;
GRANT SELECT, INSERT, UPDATE ON image_security.images TO svc_image_security;
GRANT SELECT ON image_security.registries, image_security.images TO svc_platform_worker;
