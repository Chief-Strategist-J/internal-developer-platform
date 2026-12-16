-- migration:      20261215132100
-- description:    no-op; a validated CHECK has no cheaper un-validated form
-- author:         platform-core
-- date:           2026-12-15T13:21:00Z
-- reversible:     YES
-- lock_impact:    NONE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

SELECT 1;
