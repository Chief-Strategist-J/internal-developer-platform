-- migration:      20270102100100
-- description:    create region_probe_results with FORCE row level security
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

CREATE TABLE IF NOT EXISTS centralized_observability.region_probe_results (
    tenant_id VARCHAR(128) NOT NULL,
    region_id UUID NOT NULL,
    check_id TEXT NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL,
    success BOOLEAN NOT NULL,
    duration_seconds DOUBLE PRECISION NOT NULL,
    CONSTRAINT region_probe_results_pk PRIMARY KEY (tenant_id, region_id, check_id, checked_at),
    CONSTRAINT region_probe_results_region_fk FOREIGN KEY (tenant_id, region_id) REFERENCES centralized_observability.probe_regions (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT region_probe_results_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT
);

ALTER TABLE centralized_observability.region_probe_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.region_probe_results FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS region_probe_results_tenant ON centralized_observability.region_probe_results;
CREATE POLICY region_probe_results_tenant ON centralized_observability.region_probe_results
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

GRANT SELECT, INSERT, UPDATE, DELETE ON centralized_observability.region_probe_results TO svc_centralized_observability;
