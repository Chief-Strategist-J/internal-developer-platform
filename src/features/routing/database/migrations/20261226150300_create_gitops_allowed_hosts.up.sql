-- migration:      20261226150300
-- description:    create routing.gitops_allowed_hosts
-- author:         platform-core
-- date:           2026-12-28T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS routing.gitops_allowed_hosts (
    host VARCHAR(253) NOT NULL,
    created_by VARCHAR(256) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT gitops_allowed_hosts_pk PRIMARY KEY (host),
    CONSTRAINT gitops_allowed_hosts_lower_ck CHECK (host = lower(host) AND host <> '')
);

REVOKE ALL ON routing.gitops_allowed_hosts FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON routing.gitops_allowed_hosts TO svc_routing;
