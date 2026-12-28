-- migration:      20261226140600
-- description:    create append-only rollout events
-- author:         platform-core
-- date:           2026-12-26T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_strategies.rollout_events (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    execution_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    from_status VARCHAR(32),
    to_status VARCHAR(32) NOT NULL,
    weight_pct INTEGER NOT NULL,
    detail VARCHAR(1024) NOT NULL DEFAULT '',
    actor_id VARCHAR(128) NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT rollout_events_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT rollout_events_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT rollout_events_execution_fk FOREIGN KEY (tenant_id, execution_id) REFERENCES deployment_strategies.rollout_executions (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT rollout_events_public_id_ck CHECK (public_id ~ '^revt_[0-9a-f]{26}$'),
    CONSTRAINT rollout_events_weight_ck CHECK (weight_pct BETWEEN 0 AND 100)
);

CREATE INDEX IF NOT EXISTS idx_rollout_events_execution
    ON deployment_strategies.rollout_events (tenant_id, execution_id, occurred_at, id);

CREATE OR REPLACE FUNCTION deployment_strategies.forbid_rollout_event_change()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'rollout_events is append-only';
END $$;

DROP TRIGGER IF EXISTS rollout_events_append_only_trg ON deployment_strategies.rollout_events;
CREATE TRIGGER rollout_events_append_only_trg
    BEFORE UPDATE OR DELETE ON deployment_strategies.rollout_events
    FOR EACH ROW EXECUTE FUNCTION deployment_strategies.forbid_rollout_event_change();

SELECT idp_shared.apply_tenant_isolation('deployment_strategies.rollout_events'::regclass, ARRAY['svc_deployment_strategies']::name[], 'tenant_id', false);
REVOKE ALL ON deployment_strategies.rollout_events FROM PUBLIC;
GRANT SELECT, INSERT ON deployment_strategies.rollout_events TO svc_deployment_strategies;
