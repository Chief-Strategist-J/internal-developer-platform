-- migration:      20270101190000
-- description:    drop tenant member settings and member profile photos
-- author:         platform-core
-- date:           2027-01-01T19:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE

DROP TABLE IF EXISTS identity_integration.identity_member_photos;
DROP TABLE IF EXISTS identity_integration.identity_member_settings;
