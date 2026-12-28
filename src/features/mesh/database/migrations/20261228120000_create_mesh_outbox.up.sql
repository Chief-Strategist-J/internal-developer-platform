-- migration:      20261228120000
-- description:    create mesh.outbox
-- author:         platform-core
-- date:           2026-12-28T12:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS mesh;

CREATE TABLE IF NOT EXISTS mesh.outbox (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    CONSTRAINT outbox_pk PRIMARY KEY (tenant_id, id)
);

SELECT idp_shared.apply_tenant_isolation('mesh.outbox'::regclass, ARRAY['svc_mesh']::name[], 'tenant_id', true);
REVOKE ALL ON mesh.outbox FROM PUBLIC;
GRANT USAGE ON SCHEMA mesh TO svc_mesh, cdc_mesh;
GRANT SELECT, INSERT, UPDATE ON mesh.outbox TO svc_mesh;
SELECT idp_shared.apply_outbox_relay_policy('mesh.outbox'::regclass, 'cdc_mesh');
