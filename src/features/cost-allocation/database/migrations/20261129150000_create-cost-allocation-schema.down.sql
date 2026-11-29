-- migration:      20261129150000
-- description:    revert cost_allocation schema
-- author:         platform-core
-- date:           2026-11-29T15:00:00Z
-- reversible:     YES

SET lock_timeout = '3s';

DROP TABLE IF EXISTS cost_allocation.statement_lines CASCADE;
DROP TABLE IF EXISTS cost_allocation.allocation_runs CASCADE;
DROP TABLE IF EXISTS cost_allocation.statement_transition CASCADE;
DROP TABLE IF EXISTS cost_allocation.statement_state CASCADE;
DROP FUNCTION IF EXISTS cost_allocation.allocation_runs_before_write() CASCADE;
DROP FUNCTION IF EXISTS cost_allocation.statement_lines_append_only() CASCADE;
DROP SCHEMA IF EXISTS cost_allocation CASCADE;
