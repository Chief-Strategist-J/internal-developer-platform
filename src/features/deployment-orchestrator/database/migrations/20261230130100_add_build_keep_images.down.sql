-- migration:      20261230130100
-- description:    drop the keep built images choice
-- author:         platform-core
-- date:           2026-12-30T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         DROP COLUMN

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE deployment_orchestrator.build_settings DROP COLUMN IF EXISTS keep_images;
