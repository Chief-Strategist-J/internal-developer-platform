-- migration:      20261229100300
-- description:    let the apply runner see unconfirmed changes
-- author:         platform-core
-- date:           2026-12-29T10:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

GRANT USAGE ON SCHEMA routing TO svc_platform_worker;
GRANT SELECT, INSERT, UPDATE ON routing.network_changes TO svc_platform_worker;
GRANT SELECT ON routing.platform_settings, routing.gitops_allowed_hosts TO svc_platform_worker;

DROP POLICY IF EXISTS network_changes_tenant_isolation ON routing.network_changes;
CREATE POLICY network_changes_tenant_isolation ON routing.network_changes FOR ALL TO svc_routing
    USING (
        CASE
            WHEN pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')
             AND current_setting('app.routing_runner', true) = 'on'
            THEN false
            ELSE tenant_id = idp_shared.current_tenant_id()
        END
    )
    WITH CHECK (
        CASE
            WHEN pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')
             AND current_setting('app.routing_runner', true) = 'on'
            THEN false
            ELSE tenant_id = idp_shared.current_tenant_id()
        END
    );

DROP POLICY IF EXISTS network_changes_runner ON routing.network_changes;
CREATE POLICY network_changes_runner ON routing.network_changes FOR ALL TO svc_platform_worker
    USING (
        pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')
        AND current_setting('app.routing_runner', true) = 'on'
        AND state IN ('AWAITING_APPROVAL', 'APPROVED', 'COMMITTING', 'AWAITING_SYNC', 'VERIFYING', 'PENDING_CONFIRMATION')
    )
    WITH CHECK (
        pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')
        AND current_setting('app.routing_runner', true) = 'on'
    );
