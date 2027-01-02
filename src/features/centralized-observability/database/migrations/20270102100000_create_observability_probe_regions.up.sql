-- migration:      20270102100000
-- description:    create probe_regions with FORCE row level security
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

CREATE TABLE IF NOT EXISTS centralized_observability.probe_regions (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    code TEXT NOT NULL,
    label TEXT NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lon DOUBLE PRECISION NOT NULL,
    endpoint_url TEXT NOT NULL,
    secret_ref TEXT NOT NULL,
    last_seen_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT probe_regions_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT probe_regions_code_uq UNIQUE (tenant_id, code),
    CONSTRAINT probe_regions_lat_ck CHECK (lat BETWEEN -90 AND 90),
    CONSTRAINT probe_regions_lon_ck CHECK (lon BETWEEN -180 AND 180),
    CONSTRAINT probe_regions_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT
);

ALTER TABLE centralized_observability.probe_regions ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.probe_regions FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS probe_regions_tenant ON centralized_observability.probe_regions;
CREATE POLICY probe_regions_tenant ON centralized_observability.probe_regions
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

GRANT SELECT, INSERT, UPDATE, DELETE ON centralized_observability.probe_regions TO svc_centralized_observability;

DROP TRIGGER IF EXISTS probe_regions_touch ON centralized_observability.probe_regions;
CREATE TRIGGER probe_regions_touch BEFORE UPDATE ON centralized_observability.probe_regions
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();
