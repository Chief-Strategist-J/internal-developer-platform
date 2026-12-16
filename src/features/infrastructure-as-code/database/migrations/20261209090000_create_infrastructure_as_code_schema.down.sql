-- migration:      20261209090000
-- description:    drop infrastructure_as_code schema (reverse of create)
-- author:         platform-core
-- date:           2026-12-09T09:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE SCHEMA and new tables only; zero contention on existing relations
-- replica_impact: negligible (empty tables and metadata DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable tenant-scoped ledger for the multi-cloud IaC pipeline with FORCE RLS and a transactional outbox
-- entity:         infrastructure_as_code.runs, stacks, resources, tenant_settings, savings, drift_findings, state_versions, outbox
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         SCHEMA | TABLE | CHECK | INDEX | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP SCHEMA IF EXISTS infrastructure_as_code CASCADE;
