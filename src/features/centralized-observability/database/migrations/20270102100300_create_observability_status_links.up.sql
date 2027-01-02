-- migration:      20270102100300
-- description:    create status_page_share_links with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T10:00:00Z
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

CREATE TABLE IF NOT EXISTS centralized_observability.status_page_share_links (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    page_id UUID NOT NULL,
    token_hash BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT status_page_share_links_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT status_page_share_links_token_uq UNIQUE (token_hash),
    CONSTRAINT status_page_share_links_page_fk FOREIGN KEY (tenant_id, page_id) REFERENCES centralized_observability.status_pages (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT status_page_share_links_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT
);

ALTER TABLE centralized_observability.status_page_share_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.status_page_share_links FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS status_page_share_links_tenant ON centralized_observability.status_page_share_links;
CREATE POLICY status_page_share_links_tenant ON centralized_observability.status_page_share_links
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

GRANT SELECT, INSERT, UPDATE, DELETE ON centralized_observability.status_page_share_links TO svc_centralized_observability;

DROP POLICY IF EXISTS status_page_share_links_resolve ON centralized_observability.status_page_share_links;
CREATE POLICY status_page_share_links_resolve ON centralized_observability.status_page_share_links
    FOR SELECT TO svc_centralized_observability_worker USING (revoked_at IS NULL AND expires_at > NOW());
GRANT SELECT ON centralized_observability.status_page_share_links TO svc_centralized_observability_worker;
