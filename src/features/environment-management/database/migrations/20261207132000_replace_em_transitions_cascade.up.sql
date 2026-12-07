-- migration:      20261207132000
-- description:    replace ON DELETE CASCADE on project_onboarding_transitions with ON DELETE RESTRICT per DC-18
-- author:         platform-core
-- date:           2026-12-07T07:50:00Z
-- reversible:     NO (-- forward-only: restoring ON DELETE CASCADE violates Data Contract v2.0 DC-18)
-- lock_risk:      LOW
-- rows_affected:  metadata constraint validation only
-- reason:         satisfy DC-18 (no ON DELETE CASCADE) and DC-118 (NOT VALID then VALIDATE CONSTRAINT)
-- entity:         environment_management.project_onboarding_transitions
-- contract_rev:   2.0
-- lock_timeout:   3s
-- lock_impact:    SHARE ROW EXCLUSIVE (NOT VALID) + SHARE UPDATE EXCLUSIVE (VALIDATE CONSTRAINT)
-- replica_impact: low (catalog metadata update only; zero row rewrites)
-- backfill:       none
-- compatibility:  backward and forward compatible (app N and N-1)
-- reviewers:      @platform-core, @platform-security
-- recipe:         NOT VALID | VALIDATE CONSTRAINT | FORCE RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE environment_management.project_onboarding_transitions
    DROP CONSTRAINT IF EXISTS em_trans_project_fk;

ALTER TABLE environment_management.project_onboarding_transitions
    ADD CONSTRAINT em_trans_project_fk
    FOREIGN KEY (project_record_id) REFERENCES environment_management.tenant_projects(id) ON DELETE RESTRICT NOT VALID;

ALTER TABLE environment_management.project_onboarding_transitions
    VALIDATE CONSTRAINT em_trans_project_fk;

ALTER TABLE environment_management.project_onboarding_transitions FORCE ROW LEVEL SECURITY;
