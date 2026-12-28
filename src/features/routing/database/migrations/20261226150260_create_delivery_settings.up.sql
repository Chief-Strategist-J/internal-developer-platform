-- migration:      20261226150260
-- description:    create routing.delivery_settings
-- author:         platform-core
-- date:           2026-12-28T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.delivery_settings (
    tenant_id UUID NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    git_repository_url VARCHAR(2048) NOT NULL,
    git_ref VARCHAR(253) NOT NULL,
    manifest_path VARCHAR(253) NOT NULL,
    argo_application_name VARCHAR(63) NOT NULL,
    change_expiry_seconds INTEGER NOT NULL,
    sync_timeout_seconds INTEGER NOT NULL,
    verify_timeout_seconds INTEGER NOT NULL,
    max_error_ratio DOUBLE PRECISION NOT NULL,
    max_p99_latency_ms INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT delivery_settings_pk PRIMARY KEY (tenant_id, cluster_public_id),
    CONSTRAINT delivery_settings_positive_ck CHECK (change_expiry_seconds > 0 AND sync_timeout_seconds > 0 AND verify_timeout_seconds > 0 AND max_p99_latency_ms > 0),
    CONSTRAINT delivery_settings_error_ratio_ck CHECK (max_error_ratio > 0 AND max_error_ratio <= 1)
);

DROP TRIGGER IF EXISTS delivery_settings_touch_trg ON routing.delivery_settings;
CREATE TRIGGER delivery_settings_touch_trg
    BEFORE INSERT OR UPDATE ON routing.delivery_settings
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.delivery_settings'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.delivery_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.delivery_settings TO svc_routing;
