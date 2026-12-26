-- migration:      20261226150220
-- description:    create routing.network_changes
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

CREATE TABLE IF NOT EXISTS routing.network_changes (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    cluster_public_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    resource_kind VARCHAR(32) NOT NULL,
    resource_public_id VARCHAR(128) NOT NULL,
    operation VARCHAR(16) NOT NULL,
    state VARCHAR(24) NOT NULL,
    manifest_before TEXT NOT NULL DEFAULT '',
    manifest_after TEXT NOT NULL,
    plan_hash VARCHAR(64),
    expires_at TIMESTAMPTZ,
    author_id VARCHAR(128) NOT NULL,
    approver_id VARCHAR(128),
    approved_at TIMESTAMPTZ,
    git_repository_ref VARCHAR(512),
    git_commit VARCHAR(64),
    pull_request_url VARCHAR(2048),
    failure_code VARCHAR(64),
    rollback_of UUID,
    lease_owner VARCHAR(128),
    lease_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT network_changes_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT network_changes_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT network_changes_public_id_ck CHECK (public_id ~ '^nchg_[0-9a-f]{26}$'),
    CONSTRAINT network_changes_kind_ck CHECK (resource_kind IN ('GATEWAY', 'VIRTUAL_SERVICE', 'DESTINATION_RULE', 'SERVICE_ENTRY', 'EGRESS_GATEWAY', 'NAMESPACE_ENROLLMENT', 'APP_TRAFFIC_POLICY')),
    CONSTRAINT network_changes_operation_ck CHECK (operation IN ('CREATE', 'UPDATE', 'DELETE', 'ROLLBACK')),
    CONSTRAINT network_changes_state_ck CHECK (state IN ('VALIDATING', 'INVALID', 'PLANNED', 'AWAITING_APPROVAL', 'APPROVED', 'EXPIRED', 'COMMITTING', 'AWAITING_SYNC', 'VERIFYING', 'SUCCEEDED', 'FAILED', 'PENDING_CONFIRMATION', 'ROLLED_BACK')),
    CONSTRAINT network_changes_approver_ck CHECK (approver_id IS DISTINCT FROM author_id),
    CONSTRAINT network_changes_rollback_fk FOREIGN KEY (tenant_id, rollback_of) REFERENCES routing.network_changes (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS network_changes_open_resource_uk
    ON routing.network_changes (tenant_id, resource_public_id)
    WHERE state IN ('VALIDATING', 'PLANNED', 'AWAITING_APPROVAL', 'APPROVED', 'COMMITTING', 'AWAITING_SYNC', 'VERIFYING', 'PENDING_CONFIRMATION');

CREATE OR REPLACE FUNCTION routing.forbid_manifest_change()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF NEW.manifest_before IS DISTINCT FROM OLD.manifest_before OR NEW.manifest_after IS DISTINCT FROM OLD.manifest_after OR NEW.author_id IS DISTINCT FROM OLD.author_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'manifests and author are immutable';
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS network_changes_immutable_trg ON routing.network_changes;
CREATE TRIGGER network_changes_immutable_trg
    BEFORE UPDATE ON routing.network_changes
    FOR EACH ROW EXECUTE FUNCTION routing.forbid_manifest_change();

DROP TRIGGER IF EXISTS network_changes_touch_trg ON routing.network_changes;
CREATE TRIGGER network_changes_touch_trg
    BEFORE INSERT OR UPDATE ON routing.network_changes
    FOR EACH ROW EXECUTE FUNCTION routing.touch_row();

SELECT idp_shared.apply_tenant_isolation('routing.network_changes'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.network_changes FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON routing.network_changes TO svc_routing;
