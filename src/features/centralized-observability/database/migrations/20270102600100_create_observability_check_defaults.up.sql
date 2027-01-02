-- migration:      20270102600100
-- description:    create check_defaults with FORCE row level security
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

CREATE TABLE IF NOT EXISTS centralized_observability.check_defaults (
    tenant_id VARCHAR(128) NOT NULL,
    period_seconds INTEGER NOT NULL,
    timeout_seconds INTEGER NOT NULL,
    failure_threshold INTEGER NOT NULL,
    success_threshold INTEGER NOT NULL,
    tcp_port INTEGER NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT check_defaults_pk PRIMARY KEY (tenant_id),
    CONSTRAINT check_defaults_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT check_defaults_period_ck CHECK (period_seconds >= 1),
    CONSTRAINT check_defaults_timeout_ck CHECK (timeout_seconds >= 1 AND timeout_seconds <= period_seconds),
    CONSTRAINT check_defaults_thresholds_ck CHECK (failure_threshold >= 1 AND success_threshold >= 1),
    CONSTRAINT check_defaults_port_ck CHECK (tcp_port BETWEEN 1 AND 65535),
    CONSTRAINT check_defaults_version_ck CHECK (version >= 1)
);

DROP TRIGGER IF EXISTS check_defaults_touch ON centralized_observability.check_defaults;
CREATE TRIGGER check_defaults_touch BEFORE UPDATE ON centralized_observability.check_defaults
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();

ALTER TABLE centralized_observability.check_defaults ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.check_defaults FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS check_defaults_tenant ON centralized_observability.check_defaults;
CREATE POLICY check_defaults_tenant ON centralized_observability.check_defaults
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.check_defaults FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON centralized_observability.check_defaults TO svc_centralized_observability;

DROP POLICY IF EXISTS check_defaults_worker ON centralized_observability.check_defaults;
CREATE POLICY check_defaults_worker ON centralized_observability.check_defaults
    FOR SELECT TO svc_centralized_observability_worker USING (true);
GRANT SELECT ON centralized_observability.check_defaults TO svc_centralized_observability_worker;
