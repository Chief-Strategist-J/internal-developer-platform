-- description:    force row-level security on cost_allocation.statement_lines (DC-72)

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE cost_allocation.statement_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE cost_allocation.statement_lines FORCE ROW LEVEL SECURITY;
