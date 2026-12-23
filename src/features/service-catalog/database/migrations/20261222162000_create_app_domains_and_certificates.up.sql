-- migration:      20261222162000
-- description:    create service_catalog app_domains, ssl_certificates, and async_operations with FORCE RLS and add tenant_id to outbox
-- author:         platform-core
-- date:           2026-12-22T16:20:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | FK_RESTRICT | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS service_catalog.app_domains (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    hostname VARCHAR(253) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    target_port INTEGER NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING_VERIFICATION',
    verification_json JSONB NOT NULL,
    ssl_json JSONB NULL,
    primary_domain BOOLEAN NOT NULL DEFAULT FALSE,
    redirect_to_https BOOLEAN NOT NULL DEFAULT TRUE,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT sc_domains_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT sc_domains_hostname_uk UNIQUE (hostname),
    CONSTRAINT sc_domains_id_fmt_ck CHECK (id ~ '^dom_[0-9a-f]{26}$'),
    CONSTRAINT sc_domains_app_fmt_ck CHECK (app_id ~ '^app_[0-9a-f]{26}$'),
    CONSTRAINT sc_domains_env_fmt_ck CHECK (environment ~ '^[a-z][a-z0-9-]{1,30}$'),
    CONSTRAINT sc_domains_port_ck CHECK (target_port BETWEEN 1 AND 65535),
    CONSTRAINT sc_domains_status_ck CHECK (status IN ('PENDING_VERIFICATION', 'VERIFIED', 'ACTIVE', 'FAILED')),
    CONSTRAINT sc_domains_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_sc_domains_tenant_app_id
    ON service_catalog.app_domains (tenant_id, app_id, environment, status, id);

CREATE TABLE IF NOT EXISTS service_catalog.ssl_certificates (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    domain_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'NONE',
    issuer VARCHAR(32) NOT NULL DEFAULT 'LETS_ENCRYPT',
    challenge VARCHAR(32) NOT NULL DEFAULT 'HTTP_01',
    san_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    custom_secret_ref VARCHAR(512) NULL,
    not_before TIMESTAMPTZ NULL,
    not_after TIMESTAMPTZ NULL,
    fingerprint_sha256 VARCHAR(64) NULL,
    auto_renew BOOLEAN NOT NULL DEFAULT TRUE,
    last_renewal_at TIMESTAMPTZ NULL,
    failure_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT sc_ssl_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT sc_ssl_domain_fk FOREIGN KEY (tenant_id, domain_id) REFERENCES service_catalog.app_domains(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT sc_ssl_domain_uk UNIQUE (tenant_id, domain_id),
    CONSTRAINT sc_ssl_id_fmt_ck CHECK (id ~ '^crt_[0-9a-f]{26}$'),
    CONSTRAINT sc_ssl_status_ck CHECK (status IN ('NONE', 'PENDING', 'ISSUED', 'RENEWING', 'EXPIRED', 'FAILED', 'REVOKED')),
    CONSTRAINT sc_ssl_issuer_ck CHECK (issuer IN ('LETS_ENCRYPT', 'CUSTOM')),
    CONSTRAINT sc_ssl_challenge_ck CHECK (challenge IN ('HTTP_01', 'DNS_01'))
);

CREATE TABLE IF NOT EXISTS service_catalog.async_operations (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL,
    resource_type VARCHAR(64) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    status_url TEXT NOT NULL,
    error_json JSONB NULL,
    trace_id VARCHAR(128) NOT NULL DEFAULT '',
    request_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT sc_async_ops_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT sc_async_ops_status_ck CHECK (status IN ('ACCEPTED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED'))
);

ALTER TABLE service_catalog.outbox
    ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128) NOT NULL DEFAULT 'default';

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['app_domains', 'ssl_certificates', 'async_operations'] LOOP
        EXECUTE format('ALTER TABLE service_catalog.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE service_catalog.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON service_catalog.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format(
            $p$CREATE POLICY %I ON service_catalog.%I
               USING (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
                   OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
               )
               WITH CHECK (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
               )$p$,
            tbl || '_tenant_isolation', tbl
        );
        EXECUTE format('REVOKE ALL ON service_catalog.%I FROM PUBLIC', tbl);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog.%I TO svc_service_catalog', tbl);
        EXECUTE format('GRANT SELECT ON service_catalog.%I TO svc_platform_worker', tbl);
    END LOOP;
END $$;
