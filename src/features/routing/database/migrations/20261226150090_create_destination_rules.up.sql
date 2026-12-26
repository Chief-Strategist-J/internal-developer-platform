-- migration:      20261226150090
-- description:    create routing.destination_rules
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

CREATE TABLE IF NOT EXISTS routing.destination_rules (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    name VARCHAR(63) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    host VARCHAR(253) NOT NULL,
    lb_algorithm VARCHAR(16),
    max_connections INTEGER,
    outlier_consecutive_errors INTEGER,
    outlier_interval_ms INTEGER,
    outlier_base_ejection_ms INTEGER,
    outlier_max_ejection_percent INTEGER,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT destination_rules_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT destination_rules_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT destination_rules_public_id_ck CHECK (public_id ~ '^drul_[0-9a-f]{26}$'),
    CONSTRAINT destination_rules_state_ck CHECK (state IN ('ACTIVE', 'DELETE_PENDING', 'DELETED')),
    CONSTRAINT destination_rules_lb_algorithm_ck CHECK (lb_algorithm IN ('ROUND_ROBIN', 'LEAST_REQUEST', 'RANDOM', 'PASSTHROUGH'))
);

CREATE UNIQUE INDEX IF NOT EXISTS destination_rules_name_uk
    ON routing.destination_rules (tenant_id, cluster_public_id, namespace, name) WHERE state <> 'DELETED';

DROP TRIGGER IF EXISTS destination_rules_touch_trg ON routing.destination_rules;
CREATE TRIGGER destination_rules_touch_trg
    BEFORE INSERT OR UPDATE ON routing.destination_rules
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.destination_rules'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.destination_rules FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.destination_rules TO svc_routing;
