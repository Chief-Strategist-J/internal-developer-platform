-- migration:      20270102830100
-- description:    revert: create audit_outbox
-- author:         platform-core
-- date:           2027-01-02T23:30:00Z
-- reversible:     YES
-- lock_impact:    LOW (table drop)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TABLE IF EXISTS centralized_observability.audit_outbox;
