-- migration:      20270101230000
-- description:    drop keycloak admin connection, member invites and directory profiles
-- author:         platform-core
-- date:           2027-01-01T23:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

DROP TABLE IF EXISTS identity_integration.identity_member_profiles;
DROP TABLE IF EXISTS identity_integration.identity_invites;
DROP TABLE IF EXISTS identity_integration.identity_idp_admin;
