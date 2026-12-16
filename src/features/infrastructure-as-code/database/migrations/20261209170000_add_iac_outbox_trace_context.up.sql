-- migration:      20261209170000
-- description:    add trace_context to infrastructure_as_code.outbox so the relay continues the originating request trace (forward-only additive)
-- author:         platform-core
-- date:           2026-12-09T17:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    ADD COLUMN with a constant default (metadata-only on PostgreSQL 11+)
-- replica_impact: negligible
-- backfill:       none; existing rows default to an empty object and relay as fresh roots
-- compatibility:  backward and forward compatible with app versions N and N-1 (additive column)
-- reason:         OB v4.0 VI.2: outbox rows carry W3C trace context so publish spans attach to the request trace
-- entity:         infrastructure_as_code.outbox
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         ADD COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE infrastructure_as_code.outbox
    ADD COLUMN IF NOT EXISTS trace_context JSONB NOT NULL DEFAULT '{}'::jsonb;
