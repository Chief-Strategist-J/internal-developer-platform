-- migration:      20270102000000
-- description:    create centralized_observability saved_views with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T00:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS centralized_observability.saved_views (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    owner_id VARCHAR(128) NOT NULL,
    name TEXT NOT NULL,
    scope VARCHAR(8) NOT NULL,
    environment TEXT NOT NULL,
    cluster TEXT NOT NULL,
    service_ids TEXT[] NOT NULL,
    time_range VARCHAR(4) NOT NULL,
    pinned_cards TEXT[] NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT saved_views_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT saved_views_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT saved_views_owner_ck CHECK (owner_id <> ''),
    CONSTRAINT saved_views_name_ck CHECK (name <> '' AND name = btrim(name)),
    CONSTRAINT saved_views_scope_ck CHECK (scope IN ('private', 'tenant')),
    CONSTRAINT saved_views_range_ck CHECK (time_range IN ('1h', '6h', '24h', '7d', '30d')),
    CONSTRAINT saved_views_version_ck CHECK (version >= 1)
);

CREATE OR REPLACE FUNCTION centralized_observability.touch_row() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.created_at = OLD.created_at;
    NEW.updated_at = now();
    RETURN NEW;
END
$$;

DROP TRIGGER IF EXISTS saved_views_touch ON centralized_observability.saved_views;
CREATE TRIGGER saved_views_touch BEFORE UPDATE ON centralized_observability.saved_views
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();

ALTER TABLE centralized_observability.saved_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.saved_views FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS saved_views_tenant ON centralized_observability.saved_views;
CREATE POLICY saved_views_tenant ON centralized_observability.saved_views
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

GRANT SELECT, INSERT, UPDATE, DELETE ON centralized_observability.saved_views TO svc_centralized_observability;
