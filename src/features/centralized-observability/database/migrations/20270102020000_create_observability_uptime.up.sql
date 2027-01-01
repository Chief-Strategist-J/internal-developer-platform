-- migration:      20270102020000
-- description:    create overview_settings and daily_uptime_rollups with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T02:00:00Z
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

CREATE TABLE IF NOT EXISTS centralized_observability.overview_settings (
    tenant_id VARCHAR(128) NOT NULL,
    host_alert_percent INTEGER,
    host_top_n INTEGER,
    slow_ratio_percent INTEGER,
    region_degraded_percent INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT overview_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT overview_settings_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT overview_settings_alert_ck CHECK (host_alert_percent BETWEEN 1 AND 100),
    CONSTRAINT overview_settings_top_ck CHECK (host_top_n >= 1),
    CONSTRAINT overview_settings_slow_ck CHECK (slow_ratio_percent BETWEEN 1 AND 100),
    CONSTRAINT overview_settings_region_ck CHECK (region_degraded_percent >= 1)
);

CREATE TABLE IF NOT EXISTS centralized_observability.daily_uptime_rollups (
    tenant_id VARCHAR(128) NOT NULL,
    service_id TEXT NOT NULL,
    day_utc DATE NOT NULL,
    total_checks BIGINT NOT NULL,
    failed_checks BIGINT NOT NULL,
    slow_checks BIGINT NOT NULL,
    downtime_seconds BIGINT NOT NULL,
    p95_latency_ms DOUBLE PRECISION,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT daily_uptime_pk PRIMARY KEY (tenant_id, service_id, day_utc),
    CONSTRAINT daily_uptime_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT daily_uptime_counts_ck CHECK (total_checks > 0 AND failed_checks >= 0 AND slow_checks >= 0 AND downtime_seconds >= 0)
);

CREATE INDEX IF NOT EXISTS idx_daily_uptime_day ON centralized_observability.daily_uptime_rollups (tenant_id, day_utc);

DROP TRIGGER IF EXISTS overview_settings_touch ON centralized_observability.overview_settings;
CREATE TRIGGER overview_settings_touch BEFORE UPDATE ON centralized_observability.overview_settings
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();
DROP TRIGGER IF EXISTS daily_uptime_touch ON centralized_observability.daily_uptime_rollups;
CREATE TRIGGER daily_uptime_touch BEFORE UPDATE ON centralized_observability.daily_uptime_rollups
    FOR EACH ROW EXECUTE FUNCTION centralized_observability.touch_row();

ALTER TABLE centralized_observability.overview_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.overview_settings FORCE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.daily_uptime_rollups ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.daily_uptime_rollups FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS overview_settings_tenant ON centralized_observability.overview_settings;
CREATE POLICY overview_settings_tenant ON centralized_observability.overview_settings
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));
DROP POLICY IF EXISTS daily_uptime_tenant ON centralized_observability.daily_uptime_rollups;
CREATE POLICY daily_uptime_tenant ON centralized_observability.daily_uptime_rollups
    FOR SELECT TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));
DROP POLICY IF EXISTS daily_uptime_worker ON centralized_observability.daily_uptime_rollups;
CREATE POLICY daily_uptime_worker ON centralized_observability.daily_uptime_rollups
    FOR ALL TO svc_centralized_observability_worker USING (true) WITH CHECK (true);
DROP POLICY IF EXISTS health_check_results_rollup ON centralized_observability.health_check_results;
CREATE POLICY health_check_results_rollup ON centralized_observability.health_check_results
    FOR SELECT TO svc_centralized_observability_worker USING (true);

GRANT SELECT, INSERT, UPDATE ON centralized_observability.overview_settings TO svc_centralized_observability;
GRANT SELECT ON centralized_observability.daily_uptime_rollups TO svc_centralized_observability;
GRANT SELECT, INSERT, UPDATE ON centralized_observability.daily_uptime_rollups TO svc_centralized_observability_worker;
GRANT SELECT ON centralized_observability.health_check_results TO svc_centralized_observability_worker;
