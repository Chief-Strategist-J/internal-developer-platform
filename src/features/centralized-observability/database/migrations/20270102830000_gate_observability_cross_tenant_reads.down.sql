-- migration:      20270102830000
-- description:    revert: move the cross-tenant reads back to the feature worker role
-- author:         platform-core
-- date:           2027-01-02T23:30:00Z
-- reversible:     YES
-- lock_impact:    LOW (policy change only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         POLICY | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

REVOKE SELECT ON centralized_observability.status_page_share_links FROM svc_platform_worker;
REVOKE SELECT ON centralized_observability.check_defaults FROM svc_platform_worker;

DROP POLICY IF EXISTS status_page_share_links_resolve ON centralized_observability.status_page_share_links;
CREATE POLICY status_page_share_links_resolve ON centralized_observability.status_page_share_links
    FOR SELECT TO svc_centralized_observability_worker USING (revoked_at IS NULL AND expires_at > NOW());
GRANT SELECT ON centralized_observability.status_page_share_links TO svc_centralized_observability_worker;

DROP POLICY IF EXISTS check_defaults_worker ON centralized_observability.check_defaults;
CREATE POLICY check_defaults_worker ON centralized_observability.check_defaults
    FOR SELECT TO svc_centralized_observability_worker USING (true);
GRANT SELECT ON centralized_observability.check_defaults TO svc_centralized_observability_worker;
