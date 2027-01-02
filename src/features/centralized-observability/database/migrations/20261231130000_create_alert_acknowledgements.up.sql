-- migration:      20261231130000
-- description:    create centralized_observability alert acknowledgements with FORCE row level security
-- author:         platform-core
-- date:           2026-12-31T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS centralized_observability.alert_acknowledgements (
    tenant_id VARCHAR(128) NOT NULL,
    alert_id VARCHAR(64) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    actor_id VARCHAR(128) NOT NULL,
    comment TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT alert_acknowledgements_pk PRIMARY KEY (tenant_id, alert_id, starts_at),
    CONSTRAINT alert_acknowledgements_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT alert_acknowledgements_alert_ck CHECK (alert_id <> ''),
    CONSTRAINT alert_acknowledgements_actor_ck CHECK (actor_id <> '')
);

ALTER TABLE centralized_observability.alert_acknowledgements ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.alert_acknowledgements FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS alert_acknowledgements_tenant_isolation ON centralized_observability.alert_acknowledgements;
CREATE POLICY alert_acknowledgements_tenant_isolation ON centralized_observability.alert_acknowledgements
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.alert_acknowledgements FROM PUBLIC;
GRANT SELECT, INSERT ON centralized_observability.alert_acknowledgements TO svc_centralized_observability;
