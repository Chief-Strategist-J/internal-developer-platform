-- migration:      20261226150200
-- description:    create routing.app_traffic_policies
-- author:         platform-core
-- date:           2026-12-26T15:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.app_traffic_policies (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    app_public_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    timeout_ms INTEGER,
    retry_attempts INTEGER,
    per_try_timeout_ms INTEGER,
    lb_algorithm VARCHAR(16),
    max_connections INTEGER,
    max_pending_requests INTEGER,
    max_requests_per_connection INTEGER,
    outlier_consecutive_errors INTEGER,
    outlier_interval_ms INTEGER,
    outlier_base_ejection_ms INTEGER,
    outlier_max_ejection_percent INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT app_traffic_policies_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT app_traffic_policies_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT app_traffic_policies_public_id_ck CHECK (public_id ~ '^tpol_[0-9a-f]{26}$'),
    CONSTRAINT app_traffic_policies_app_environment_uk UNIQUE (tenant_id, app_public_id, environment),
    CONSTRAINT app_traffic_policies_lb_algorithm_ck CHECK (lb_algorithm IN ('ROUND_ROBIN', 'LEAST_REQUEST', 'RANDOM', 'PASSTHROUGH')),
    CONSTRAINT app_traffic_policies_retry_attempts_ck CHECK (retry_attempts >= 0)
);

DROP TRIGGER IF EXISTS app_traffic_policies_touch_trg ON routing.app_traffic_policies;
CREATE TRIGGER app_traffic_policies_touch_trg
    BEFORE INSERT OR UPDATE ON routing.app_traffic_policies
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.app_traffic_policies'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.app_traffic_policies FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.app_traffic_policies TO svc_routing;
