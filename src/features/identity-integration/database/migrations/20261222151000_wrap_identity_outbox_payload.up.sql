-- migration:      20261222151000
-- description:    turn unpublished identity_outbox payloads holding a bare user id into the JSON object the relay can publish
-- author:         platform-core
-- date:           2026-12-22T15:10:00Z
-- reversible:     YES
-- lock_impact:    LOW (row locks on unpublished rows only)
-- replica_impact: NONE (unpublished rows only)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         BACKFILL

SET lock_timeout = '3s';
SET statement_timeout = '10s';

UPDATE identity_integration.identity_outbox
SET payload = json_build_object('userId', payload)::text
WHERE published = FALSE AND payload NOT LIKE '{%';
