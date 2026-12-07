-- migration:      20261207132050
-- description:    enforce FORCE ROW LEVEL SECURITY on environment_management.tenant_projects per DC-72
-- author:         platform-core
-- date:           2026-12-07T07:50:00Z
-- reversible:     NO (-- forward-only: relaxing FORCE ROW LEVEL SECURITY violates Data Contract v2.0 DC-72)
-- lock_risk:      LOW
-- rows_affected:  catalog flag only
-- reason:         satisfy DC-72 (RLS enabled and forced on all critical tenant-scoped tables)
-- entity:         environment_management.tenant_projects
-- contract_rev:   2.0
-- lock_timeout:   3s
-- lock_impact:    ACCESS EXCLUSIVE (pg_class relforcerowsecurity toggle, sub-millisecond)
-- replica_impact: negligible (catalog-only change)
-- backfill:       none
-- compatibility:  backward and forward compatible (app N and N-1)
-- reviewers:      @platform-core, @platform-security
-- recipe:         FORCE RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE environment_management.tenant_projects FORCE ROW LEVEL SECURITY;
