-- migration:      20261226150160
-- description:    create routing.egress_gateways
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

CREATE TABLE IF NOT EXISTS routing.egress_gateways (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    name VARCHAR(63) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT egress_gateways_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT egress_gateways_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT egress_gateways_public_id_ck CHECK (public_id ~ '^egw_[0-9a-f]{26}$'),
    CONSTRAINT egress_gateways_state_ck CHECK (state IN ('ACTIVE', 'DELETE_PENDING', 'DELETED'))
);

CREATE UNIQUE INDEX IF NOT EXISTS egress_gateways_name_uk
    ON routing.egress_gateways (tenant_id, cluster_public_id, namespace, name) WHERE state <> 'DELETED';

DROP TRIGGER IF EXISTS egress_gateways_touch_trg ON routing.egress_gateways;
CREATE TRIGGER egress_gateways_touch_trg
    BEFORE INSERT OR UPDATE ON routing.egress_gateways
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.egress_gateways'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.egress_gateways FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.egress_gateways TO svc_routing;
