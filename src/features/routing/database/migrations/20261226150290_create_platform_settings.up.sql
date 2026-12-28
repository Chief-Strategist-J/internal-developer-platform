-- migration:      20261226150290
-- description:    create routing.platform_settings
-- author:         platform-core
-- date:           2026-12-28T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.platform_settings (
    singleton BOOLEAN NOT NULL DEFAULT true,
    apply_lease_seconds INTEGER,
    egress_gateway_selector TEXT,
    updated_by VARCHAR(256) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT platform_settings_pk PRIMARY KEY (singleton),
    CONSTRAINT platform_settings_singleton_ck CHECK (singleton),
    CONSTRAINT platform_settings_lease_ck CHECK (apply_lease_seconds > 0)
);

DROP TRIGGER IF EXISTS platform_settings_touch_trg ON routing.platform_settings;
CREATE TRIGGER platform_settings_touch_trg
    BEFORE INSERT OR UPDATE ON routing.platform_settings
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

REVOKE ALL ON routing.platform_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.platform_settings TO svc_routing;
