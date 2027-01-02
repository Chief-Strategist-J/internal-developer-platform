-- migration:      20270102400000
-- description:    revert: add the PagerDuty API address the tenant entered
-- author:         platform-core
-- date:           2027-01-02T23:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE incident_management.oncall_settings DROP COLUMN IF EXISTS pagerduty_api_url;
