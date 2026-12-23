SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS orphan_lease_resolutions_no_truncate ON secrets_management.orphan_lease_resolutions;
DROP TRIGGER IF EXISTS orphan_lease_resolutions_no_delete ON secrets_management.orphan_lease_resolutions;
DROP TABLE IF EXISTS secrets_management.orphan_lease_resolutions;
