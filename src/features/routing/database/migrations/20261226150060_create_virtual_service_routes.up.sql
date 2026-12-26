-- migration:      20261226150060
-- description:    create routing.virtual_service_routes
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

CREATE TABLE IF NOT EXISTS routing.virtual_service_routes (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    virtual_service_id UUID NOT NULL,
    position INTEGER NOT NULL,
    name VARCHAR(63),
    CONSTRAINT virtual_service_routes_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT virtual_service_routes_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT virtual_service_routes_public_id_ck CHECK (public_id ~ '^rte_[0-9a-f]{26}$'),
    CONSTRAINT virtual_service_routes_parent_fk FOREIGN KEY (tenant_id, virtual_service_id) REFERENCES routing.virtual_services (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT virtual_service_routes_position_uk UNIQUE (tenant_id, virtual_service_id, position) DEFERRABLE INITIALLY IMMEDIATE
);

SELECT idp_shared.apply_tenant_isolation('routing.virtual_service_routes'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.virtual_service_routes FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.virtual_service_routes TO svc_routing;
