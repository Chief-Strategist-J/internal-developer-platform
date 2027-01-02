-- migration:      20270102400000
-- description:    add the PagerDuty API address the tenant entered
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

ALTER TABLE incident_management.oncall_settings ADD COLUMN IF NOT EXISTS pagerduty_api_url VARCHAR(128) NOT NULL DEFAULT '';
