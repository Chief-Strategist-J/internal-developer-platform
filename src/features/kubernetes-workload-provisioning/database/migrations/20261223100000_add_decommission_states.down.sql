-- migration:      20261223100000
-- description:    remove the decommission states; fails while a workload still uses one
-- author:         platform-core
-- date:           2026-12-23T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         DELETE LOOKUP ROWS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DELETE FROM kubernetes_workload_provisioning.workload_lifecycle_states
WHERE code IN ('DECOMMISSIONING', 'DECOMMISSIONED');
