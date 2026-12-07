-- migration:      20261207132200
-- description:    replace ON DELETE CASCADE on rbac_role_hierarchy FKs with ON DELETE RESTRICT per DC-18
-- author:         platform-core
-- date:           2026-12-07T07:50:00Z
-- reversible:     NO (-- forward-only: restoring ON DELETE CASCADE violates Data Contract v2.0 DC-18)
-- lock_risk:      LOW
-- rows_affected:  metadata constraint validation only
-- reason:         satisfy DC-18 (prevent silent cascading deletion of RBAC role graph edges) and DC-118 (NOT VALID then VALIDATE)
-- entity:         role_based_access_control.rbac_role_hierarchy
-- contract_rev:   2.0
-- lock_timeout:   3s
-- lock_impact:    SHARE ROW EXCLUSIVE (NOT VALID) + SHARE UPDATE EXCLUSIVE (VALIDATE CONSTRAINT)
-- replica_impact: low (catalog metadata update only; zero row rewrites)
-- backfill:       none
-- compatibility:  backward and forward compatible (app N and N-1)
-- reviewers:      @platform-core, @platform-security
-- recipe:         NOT VALID | VALIDATE CONSTRAINT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
DECLARE
    fk RECORD;
BEGIN
    FOR fk IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class cls ON cls.oid = c.conrelid
        JOIN pg_namespace ns ON ns.oid = cls.relnamespace
        WHERE ns.nspname = 'role_based_access_control'
          AND cls.relname = 'rbac_role_hierarchy'
          AND c.contype = 'f'
          AND c.confdeltype = 'c'
    LOOP
        EXECUTE format('ALTER TABLE role_based_access_control.rbac_role_hierarchy DROP CONSTRAINT IF EXISTS %I', fk.conname);
    END LOOP;
END $$;

ALTER TABLE role_based_access_control.rbac_role_hierarchy
    DROP CONSTRAINT IF EXISTS rbac_role_hierarchy_parent_role_fk,
    ADD CONSTRAINT rbac_role_hierarchy_parent_role_fk
        FOREIGN KEY (parent_role) REFERENCES role_based_access_control.rbac_roles(name) ON DELETE RESTRICT NOT VALID;

ALTER TABLE role_based_access_control.rbac_role_hierarchy
    DROP CONSTRAINT IF EXISTS rbac_role_hierarchy_child_role_fk,
    ADD CONSTRAINT rbac_role_hierarchy_child_role_fk
        FOREIGN KEY (child_role) REFERENCES role_based_access_control.rbac_roles(name) ON DELETE RESTRICT NOT VALID;

ALTER TABLE role_based_access_control.rbac_role_hierarchy
    VALIDATE CONSTRAINT rbac_role_hierarchy_parent_role_fk;

ALTER TABLE role_based_access_control.rbac_role_hierarchy
    VALIDATE CONSTRAINT rbac_role_hierarchy_child_role_fk;
