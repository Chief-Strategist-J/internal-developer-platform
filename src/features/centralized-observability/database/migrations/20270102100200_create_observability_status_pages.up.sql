-- migration:      20270102100200
-- description:    create status_pages with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS centralized_observability.status_pages (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    name TEXT NOT NULL,
    components JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT status_pages_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT status_pages_components_ck CHECK (jsonb_typeof(components) = 'array'),
    CONSTRAINT status_pages_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT
);

ALTER TABLE centralized_observability.status_pages ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.status_pages FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS status_pages_tenant ON centralized_observability.status_pages;
CREATE POLICY status_pages_tenant ON centralized_observability.status_pages
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

GRANT SELECT, INSERT, UPDATE, DELETE ON centralized_observability.status_pages TO svc_centralized_observability;

DROP TRIGGER IF EXISTS status_pages_touch ON centralized_observability.status_pages;
CREATE TRIGGER status_pages_touch BEFORE UPDATE ON centralized_observability.status_pages
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();
