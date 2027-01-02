-- migration:      20270102600000
-- description:    create telemetry_addresses with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T23:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS centralized_observability.telemetry_addresses (
    tenant_id VARCHAR(128) NOT NULL,
    loki_url TEXT,
    tempo_url TEXT,
    prometheus_url TEXT,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT telemetry_addresses_pk PRIMARY KEY (tenant_id),
    CONSTRAINT telemetry_addresses_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT telemetry_addresses_loki_ck CHECK (loki_url <> '' AND loki_url = btrim(loki_url)),
    CONSTRAINT telemetry_addresses_tempo_ck CHECK (tempo_url <> '' AND tempo_url = btrim(tempo_url)),
    CONSTRAINT telemetry_addresses_prometheus_ck CHECK (prometheus_url <> '' AND prometheus_url = btrim(prometheus_url)),
    CONSTRAINT telemetry_addresses_version_ck CHECK (version >= 1)
);

DROP TRIGGER IF EXISTS telemetry_addresses_touch ON centralized_observability.telemetry_addresses;
CREATE TRIGGER telemetry_addresses_touch BEFORE UPDATE ON centralized_observability.telemetry_addresses
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();

ALTER TABLE centralized_observability.telemetry_addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.telemetry_addresses FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS telemetry_addresses_tenant ON centralized_observability.telemetry_addresses;
CREATE POLICY telemetry_addresses_tenant ON centralized_observability.telemetry_addresses
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.telemetry_addresses FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON centralized_observability.telemetry_addresses TO svc_centralized_observability;
