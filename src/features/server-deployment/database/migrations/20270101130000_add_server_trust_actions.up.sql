-- migration:      20270101130000
-- description:    remember the discovery and setup asked for until the fingerprint is confirmed, and which output stream a log line came from
-- author:         platform-core
-- date:           2027-01-01T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.servers
    ADD COLUMN IF NOT EXISTS discover_on_trust BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS set_up_on_trust BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE server_deployment.server_logs ADD COLUMN IF NOT EXISTS stderr BOOLEAN NOT NULL DEFAULT false;
