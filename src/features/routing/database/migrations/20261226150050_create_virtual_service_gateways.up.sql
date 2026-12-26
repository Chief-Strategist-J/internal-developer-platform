-- migration:      20261226150050
-- description:    create routing.virtual_service_gateways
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

CREATE TABLE IF NOT EXISTS routing.virtual_service_gateways (
    tenant_id UUID NOT NULL,
    virtual_service_id UUID NOT NULL,
    position INTEGER NOT NULL,
    gateway_id UUID NOT NULL,
    CONSTRAINT virtual_service_gateways_pk PRIMARY KEY (tenant_id, virtual_service_id, position),
    CONSTRAINT virtual_service_gateways_parent_fk FOREIGN KEY (tenant_id, virtual_service_id) REFERENCES routing.virtual_services (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT virtual_service_gateways_position_ck CHECK (position >= 0),
    CONSTRAINT virtual_service_gateways_gateway_fk FOREIGN KEY (tenant_id, gateway_id) REFERENCES routing.gateways (tenant_id, id) ON DELETE RESTRICT
);

SELECT idp_shared.apply_tenant_isolation('routing.virtual_service_gateways'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.virtual_service_gateways FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.virtual_service_gateways TO svc_routing;
