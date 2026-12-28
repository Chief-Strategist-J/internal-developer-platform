-- migration:      20261226150010
-- description:    create routing.gateway_servers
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

CREATE TABLE IF NOT EXISTS routing.gateway_servers (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    gateway_id UUID NOT NULL,
    position INTEGER NOT NULL,
    port INTEGER NOT NULL,
    protocol VARCHAR(8) NOT NULL,
    tls_mode VARCHAR(16),
    tls_secret_name VARCHAR(253),
    CONSTRAINT gateway_servers_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT gateway_servers_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT gateway_servers_public_id_ck CHECK (public_id ~ '^gsrv_[0-9a-f]{26}$'),
    CONSTRAINT gateway_servers_parent_fk FOREIGN KEY (tenant_id, gateway_id) REFERENCES routing.gateways (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT gateway_servers_position_uk UNIQUE (tenant_id, gateway_id, position) DEFERRABLE INITIALLY IMMEDIATE,
    CONSTRAINT gateway_servers_protocol_ck CHECK (protocol IN ('HTTP', 'HTTPS', 'TLS', 'TCP', 'GRPC', 'HTTP2')),
    CONSTRAINT gateway_servers_port_ck CHECK (port BETWEEN 1 AND 65535),
    CONSTRAINT gateway_servers_tls_mode_ck CHECK (tls_mode IN ('SIMPLE', 'MUTUAL', 'PASSTHROUGH'))
);

SELECT idp_shared.apply_tenant_isolation('routing.gateway_servers'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.gateway_servers FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.gateway_servers TO svc_routing;
