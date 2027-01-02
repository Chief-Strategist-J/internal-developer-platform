-- migration:      20261231210000
-- description:    let the platform worker read application health checks of all tenants so they can be run
-- author:         platform-core
-- date:           2026-12-31T21:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (policy and grant only)
-- replica_impact: NONE (catalog only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         POLICY

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS application_health_checks_platform_read ON server_deployment.application_health_checks;
CREATE POLICY application_health_checks_platform_read ON server_deployment.application_health_checks
    FOR SELECT TO svc_platform_worker USING (current_setting('app.statement_scope', true) = 'platform');
GRANT USAGE ON SCHEMA server_deployment TO svc_platform_worker;
GRANT SELECT ON server_deployment.application_health_checks TO svc_platform_worker;
