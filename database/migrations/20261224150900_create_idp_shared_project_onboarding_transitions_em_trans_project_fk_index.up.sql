-- migration:      20261224150900
-- description:    index the foreign key em_trans_project_fk
-- author:         platform-core
-- date:           2026-12-24T15:09:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_em_trans_project_fk ON environment_management.project_onboarding_transitions (project_record_id);
