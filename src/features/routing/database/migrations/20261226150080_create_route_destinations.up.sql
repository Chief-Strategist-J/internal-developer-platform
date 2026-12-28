-- migration:      20261226150080
-- description:    create routing.route_destinations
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

CREATE TABLE IF NOT EXISTS routing.route_destinations (
    tenant_id UUID NOT NULL,
    route_id UUID NOT NULL,
    position INTEGER NOT NULL,
    host VARCHAR(253) NOT NULL,
    port INTEGER,
    subset VARCHAR(63),
    weight INTEGER NOT NULL,
    CONSTRAINT route_destinations_pk PRIMARY KEY (tenant_id, route_id, position),
    CONSTRAINT route_destinations_parent_fk FOREIGN KEY (tenant_id, route_id) REFERENCES routing.virtual_service_routes (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT route_destinations_position_ck CHECK (position >= 0),
    CONSTRAINT route_destinations_port_ck CHECK (port BETWEEN 1 AND 65535),
    CONSTRAINT route_destinations_weight_ck CHECK (weight BETWEEN 0 AND 100)
);

SELECT idp_shared.apply_tenant_isolation('routing.route_destinations'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.route_destinations FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.route_destinations TO svc_routing;
