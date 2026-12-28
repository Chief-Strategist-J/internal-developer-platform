-- migration:      20261226150170
-- description:    create routing.egress_gateway_servers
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

CREATE TABLE IF NOT EXISTS routing.egress_gateway_servers (
    tenant_id UUID NOT NULL,
    egress_gateway_id UUID NOT NULL,
    position INTEGER NOT NULL,
    port INTEGER NOT NULL,
    protocol VARCHAR(8) NOT NULL,
    CONSTRAINT egress_gateway_servers_pk PRIMARY KEY (tenant_id, egress_gateway_id, position),
    CONSTRAINT egress_gateway_servers_parent_fk FOREIGN KEY (tenant_id, egress_gateway_id) REFERENCES routing.egress_gateways (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT egress_gateway_servers_position_ck CHECK (position >= 0),
    CONSTRAINT egress_gateway_servers_protocol_ck CHECK (protocol IN ('HTTP', 'HTTPS', 'TLS', 'TCP', 'GRPC', 'HTTP2')),
    CONSTRAINT egress_gateway_servers_port_ck CHECK (port BETWEEN 1 AND 65535)
);

SELECT idp_shared.apply_tenant_isolation('routing.egress_gateway_servers'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.egress_gateway_servers FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.egress_gateway_servers TO svc_routing;
