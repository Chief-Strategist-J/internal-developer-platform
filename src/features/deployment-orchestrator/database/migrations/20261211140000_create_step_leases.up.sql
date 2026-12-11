-- migration:      20261211140000
-- description:    create step_leases for Postgres-authoritative monotonic fencing tokens (H-63)
-- author:         platform-core
-- date:           2026-12-11T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE IF NOT EXISTS for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (additive table; existing readers unaffected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_orchestrator.step_leases (
    lease_key VARCHAR(255) NOT NULL,
    owner VARCHAR(255) NOT NULL,
    token BIGINT NOT NULL DEFAULT 1,
    expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_step_leases_pk PRIMARY KEY (lease_key),
    CONSTRAINT do_step_leases_key_ck CHECK (lease_key <> '' AND lease_key = btrim(lease_key)),
    CONSTRAINT do_step_leases_owner_ck CHECK (owner <> '' AND owner = btrim(owner)),
    CONSTRAINT do_step_leases_token_ck CHECK (token >= 1)
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_orchestrator') THEN
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.step_leases TO svc_deployment_orchestrator;
    END IF;
END $$;
