-- forward-only: disabling FORCE ROW LEVEL SECURITY on environment_management.tenant_projects violates Data Contract v2.0 DC-72
SET lock_timeout = '3s';
SET statement_timeout = '5min';
SELECT 1;
