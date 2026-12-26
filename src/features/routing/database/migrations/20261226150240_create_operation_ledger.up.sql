-- migration:      20261226150240
-- description:    create routing.operation_ledger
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

CREATE TABLE IF NOT EXISTS routing.operation_ledger (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    change_id UUID NOT NULL,
    step VARCHAR(32) NOT NULL,
    attempt INTEGER NOT NULL,
    state VARCHAR(16) NOT NULL,
    external_ref VARCHAR(512),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT operation_ledger_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT operation_ledger_step_uk UNIQUE (tenant_id, change_id, step, attempt),
    CONSTRAINT operation_ledger_change_fk FOREIGN KEY (tenant_id, change_id) REFERENCES routing.network_changes (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT operation_ledger_state_ck CHECK (state IN ('STARTED', 'SUCCEEDED', 'FAILED', 'UNKNOWN'))
);

DROP TRIGGER IF EXISTS operation_ledger_touch_trg ON routing.operation_ledger;
CREATE TRIGGER operation_ledger_touch_trg
    BEFORE INSERT OR UPDATE ON routing.operation_ledger
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.operation_ledger'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.operation_ledger FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.operation_ledger TO svc_routing;
