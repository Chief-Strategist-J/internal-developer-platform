-- migration:      20261223100000
-- description:    allow the decommission states the service writes to workload_provisions
-- author:         platform-core
-- date:           2026-12-23T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         INSERT LOOKUP ROWS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

INSERT INTO kubernetes_workload_provisioning.workload_lifecycle_states (code, description) VALUES
    ('DECOMMISSIONING', 'Workload removal in progress'),
    ('DECOMMISSIONED', 'Workload removed from the cluster')
ON CONFLICT (code) DO NOTHING;
