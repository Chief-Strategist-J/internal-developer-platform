-- migration:      20270102830000
-- description:    move the cross-tenant share link and check default reads to svc_platform_worker (DAT-002.29)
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

GRANT USAGE ON SCHEMA centralized_observability TO svc_platform_worker;

DROP POLICY IF EXISTS status_page_share_links_resolve ON centralized_observability.status_page_share_links;
CREATE POLICY status_page_share_links_resolve ON centralized_observability.status_page_share_links
    FOR SELECT TO svc_platform_worker USING (revoked_at IS NULL AND expires_at > NOW() AND current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
GRANT SELECT ON centralized_observability.status_page_share_links TO svc_platform_worker;
REVOKE SELECT ON centralized_observability.status_page_share_links FROM svc_centralized_observability_worker;

DROP POLICY IF EXISTS check_defaults_worker ON centralized_observability.check_defaults;
CREATE POLICY check_defaults_worker ON centralized_observability.check_defaults
    FOR SELECT TO svc_platform_worker USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
GRANT SELECT ON centralized_observability.check_defaults TO svc_platform_worker;
REVOKE SELECT ON centralized_observability.check_defaults FROM svc_centralized_observability_worker;
