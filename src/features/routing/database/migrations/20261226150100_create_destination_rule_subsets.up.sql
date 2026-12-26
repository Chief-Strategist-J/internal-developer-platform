-- migration:      20261226150100
-- description:    create routing.destination_rule_subsets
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

CREATE TABLE IF NOT EXISTS routing.destination_rule_subsets (
    tenant_id UUID NOT NULL,
    id UUID NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    destination_rule_id UUID NOT NULL,
    position INTEGER NOT NULL,
    name VARCHAR(63) NOT NULL,
    CONSTRAINT destination_rule_subsets_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT destination_rule_subsets_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT destination_rule_subsets_public_id_ck CHECK (public_id ~ '^dsub_[0-9a-f]{26}$'),
    CONSTRAINT destination_rule_subsets_parent_fk FOREIGN KEY (tenant_id, destination_rule_id) REFERENCES routing.destination_rules (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT destination_rule_subsets_position_uk UNIQUE (tenant_id, destination_rule_id, position) DEFERRABLE INITIALLY IMMEDIATE
);

SELECT idp_shared.apply_tenant_isolation('routing.destination_rule_subsets'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.destination_rule_subsets FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.destination_rule_subsets TO svc_routing;
