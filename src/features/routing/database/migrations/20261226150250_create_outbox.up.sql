-- migration:      20261226150250
-- description:    create routing.outbox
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

CREATE TABLE IF NOT EXISTS routing.outbox (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    CONSTRAINT outbox_pk PRIMARY KEY (tenant_id, id)
);

SELECT idp_shared.apply_tenant_isolation('routing.outbox'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.outbox FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.outbox TO svc_routing;
SELECT idp_shared.apply_outbox_relay_policy('routing.outbox'::regclass, 'cdc_routing');
