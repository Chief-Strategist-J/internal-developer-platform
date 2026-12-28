-- migration:      20261226150210
-- description:    create routing.app_traffic_policy_retry_conditions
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

CREATE TABLE IF NOT EXISTS routing.app_traffic_policy_retry_conditions (
    tenant_id UUID NOT NULL,
    policy_id UUID NOT NULL,
    position INTEGER NOT NULL,
    condition VARCHAR(64) NOT NULL,
    CONSTRAINT app_traffic_policy_retry_conditions_pk PRIMARY KEY (tenant_id, policy_id, position),
    CONSTRAINT app_traffic_policy_retry_conditions_parent_fk FOREIGN KEY (tenant_id, policy_id) REFERENCES routing.app_traffic_policies (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT app_traffic_policy_retry_conditions_position_ck CHECK (position >= 0)
);

SELECT idp_shared.apply_tenant_isolation('routing.app_traffic_policy_retry_conditions'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.app_traffic_policy_retry_conditions FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.app_traffic_policy_retry_conditions TO svc_routing;
