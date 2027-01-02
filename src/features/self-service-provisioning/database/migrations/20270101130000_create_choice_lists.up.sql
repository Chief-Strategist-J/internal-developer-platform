-- migration:      20270101130000
-- description:    create self_service_provisioning.choice_lists user-managed dropdown values per tenant
-- author:         platform-core
-- date:           2027-01-01T13:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS self_service_provisioning.choice_lists (
    tenant_id VARCHAR(128) NOT NULL,
    list_key VARCHAR(128) NOT NULL,
    list_values JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT choice_lists_pkey PRIMARY KEY (tenant_id, list_key),
    CONSTRAINT choice_lists_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT choice_lists_key_ck CHECK (list_key ~ '^[A-Za-z0-9._:-]+$'),
    CONSTRAINT choice_lists_values_ck CHECK (jsonb_typeof(list_values) = 'array'),
    CONSTRAINT choice_lists_version_ck CHECK (version > 0)
);

ALTER TABLE self_service_provisioning.choice_lists ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.choice_lists FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS choice_lists_tenant_isolation ON self_service_provisioning.choice_lists;
CREATE POLICY choice_lists_tenant_isolation ON self_service_provisioning.choice_lists
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON self_service_provisioning.choice_lists FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON self_service_provisioning.choice_lists TO svc_self_service_provisioning;
