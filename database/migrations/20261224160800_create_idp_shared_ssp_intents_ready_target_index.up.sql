-- migration:      20261224160800
-- description:    index for the ssp intents ready target query
-- author:         platform-core
-- date:           2026-12-24T16:08:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ssp_intents_ready_target ON self_service_provisioning.provisioning_intents (resource_kind, target_id) WHERE status = 'READY';
