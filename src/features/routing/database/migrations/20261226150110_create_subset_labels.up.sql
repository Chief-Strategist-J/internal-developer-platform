-- migration:      20261226150110
-- description:    create routing.subset_labels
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

CREATE TABLE IF NOT EXISTS routing.subset_labels (
    tenant_id UUID NOT NULL,
    subset_id UUID NOT NULL,
    position INTEGER NOT NULL,
    label_key VARCHAR(317) NOT NULL,
    label_value VARCHAR(63) NOT NULL,
    CONSTRAINT subset_labels_pk PRIMARY KEY (tenant_id, subset_id, position),
    CONSTRAINT subset_labels_parent_fk FOREIGN KEY (tenant_id, subset_id) REFERENCES routing.destination_rule_subsets (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT subset_labels_position_ck CHECK (position >= 0)
);

SELECT idp_shared.apply_tenant_isolation('routing.subset_labels'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);
REVOKE ALL ON routing.subset_labels FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON routing.subset_labels TO svc_routing;
