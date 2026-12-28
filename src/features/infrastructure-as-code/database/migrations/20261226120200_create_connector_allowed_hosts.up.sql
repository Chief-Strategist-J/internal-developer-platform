SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS infrastructure_as_code.connector_allowed_hosts (
    host VARCHAR(253) PRIMARY KEY CHECK (host = lower(host) AND host <> ''),
    created_by VARCHAR(256) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

REVOKE ALL ON infrastructure_as_code.connector_allowed_hosts FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON infrastructure_as_code.connector_allowed_hosts TO svc_infrastructure_as_code;
