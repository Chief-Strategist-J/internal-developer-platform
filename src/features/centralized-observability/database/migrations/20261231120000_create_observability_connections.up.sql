-- migration:      20261231120000
-- description:    create centralized_observability tenant_ref and monitoring connections with FORCE row level security
-- author:         platform-core
-- date:           2026-12-31T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new schema and tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         SCHEMA | ROLE | TABLE | INDEX | TRIGGER | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS centralized_observability;
REVOKE ALL ON SCHEMA centralized_observability FROM PUBLIC;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_centralized_observability') THEN
        CREATE ROLE svc_centralized_observability NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END $$;

GRANT USAGE ON SCHEMA centralized_observability TO svc_centralized_observability;

CREATE TABLE IF NOT EXISTS centralized_observability.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT tenant_ref_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS centralized_observability.connections (
    id UUID NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    source VARCHAR(64) NOT NULL,
    base_url TEXT NOT NULL,
    secret_ref VARCHAR(255) NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT connections_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT connections_public_id_uk UNIQUE (public_id),
    CONSTRAINT connections_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT connections_public_id_ck CHECK (public_id ~ '^omc_[0-9a-f]{32}$'),
    CONSTRAINT connections_source_ck CHECK (source <> '' AND source = lower(btrim(source))),
    CONSTRAINT connections_base_url_ck CHECK (base_url <> '' AND base_url = btrim(base_url)),
    CONSTRAINT connections_version_ck CHECK (version >= 1)
);

CREATE UNIQUE INDEX IF NOT EXISTS connections_live_source_uk
    ON centralized_observability.connections (tenant_id, source)
    WHERE deleted_at IS NULL;

CREATE OR REPLACE FUNCTION centralized_observability.connections_guard_update()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
    IF NEW.id <> OLD.id OR NEW.tenant_id <> OLD.tenant_id OR NEW.public_id <> OLD.public_id
       OR NEW.correlation_id <> OLD.correlation_id THEN
        RAISE EXCEPTION 'centralized_observability: identifiers of a connection are immutable' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS connections_guard_update ON centralized_observability.connections;
CREATE TRIGGER connections_guard_update
    BEFORE UPDATE ON centralized_observability.connections
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.connections_guard_update();

ALTER TABLE centralized_observability.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.tenant_ref FORCE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.connections FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_ref_tenant_isolation ON centralized_observability.tenant_ref;
CREATE POLICY tenant_ref_tenant_isolation ON centralized_observability.tenant_ref
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS connections_tenant_isolation ON centralized_observability.connections;
CREATE POLICY connections_tenant_isolation ON centralized_observability.connections
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.tenant_ref, centralized_observability.connections FROM PUBLIC;
GRANT SELECT, INSERT ON centralized_observability.tenant_ref TO svc_centralized_observability;
GRANT SELECT, INSERT, UPDATE ON centralized_observability.connections TO svc_centralized_observability;
