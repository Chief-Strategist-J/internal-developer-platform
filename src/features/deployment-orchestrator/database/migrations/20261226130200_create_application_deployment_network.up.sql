-- migration:      20261226130200
-- description:    network intent of an application deployment
-- author:         platform-core
-- date:           2026-12-26T13:02:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table)
-- replica_impact: NONE
-- compatibility:  n_minus_1
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | FK_RESTRICT | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_orchestrator.application_deployment_network (
    tenant_id VARCHAR(128) NOT NULL,
    deployment_id VARCHAR(128) NOT NULL,
    mesh_enabled BOOLEAN NOT NULL,
    domain_public_id VARCHAR(30) NULL,
    path VARCHAR(256) NULL,
    gateway_public_id VARCHAR(30) NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_app_deploy_net_pk PRIMARY KEY (tenant_id, deployment_id),
    CONSTRAINT do_app_deploy_net_dep_fk FOREIGN KEY (tenant_id, deployment_id) REFERENCES deployment_orchestrator.application_deployments(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_app_deploy_net_domain_ck CHECK (domain_public_id ~ '^dom_[0-9a-f]{26}$'),
    CONSTRAINT do_app_deploy_net_path_ck CHECK (path ~ '^/[A-Za-z0-9._~/-]*$'),
    CONSTRAINT do_app_deploy_net_gateway_ck CHECK (gateway_public_id ~ '^mgw_[0-9a-f]{26}$')
);

ALTER TABLE deployment_orchestrator.application_deployment_network ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.application_deployment_network FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS application_deployment_network_tenant_isolation ON deployment_orchestrator.application_deployment_network;
CREATE POLICY application_deployment_network_tenant_isolation ON deployment_orchestrator.application_deployment_network
               USING (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
                   OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
               )
               WITH CHECK (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
               );

REVOKE ALL ON deployment_orchestrator.application_deployment_network FROM PUBLIC;
GRANT SELECT, INSERT ON deployment_orchestrator.application_deployment_network TO svc_deployment_orchestrator;
