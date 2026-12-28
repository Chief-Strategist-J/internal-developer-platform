-- migration:      20261226150070
-- description:    create routing.route_matches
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

CREATE TABLE IF NOT EXISTS routing.route_matches (
    tenant_id UUID NOT NULL,
    route_id UUID NOT NULL,
    position INTEGER NOT NULL,
    kind VARCHAR(16) NOT NULL,
    match_key VARCHAR(256),
    match_value VARCHAR(1024) NOT NULL,
    CONSTRAINT route_matches_pk PRIMARY KEY (tenant_id, route_id, position),
    CONSTRAINT route_matches_parent_fk FOREIGN KEY (tenant_id, route_id) REFERENCES routing.virtual_service_routes (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT route_matches_position_ck CHECK (position >= 0),
    CONSTRAINT route_matches_kind_ck CHECK (kind IN ('URI_PREFIX', 'HOST', 'METHOD', 'HEADER'))
);

SELECT idp_shared.apply_tenant_isolation('routing.route_matches'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.route_matches FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.route_matches TO svc_routing;
