-- migration:      20261224100000
-- description:    remove the outbox trace columns
-- author:         platform-core
-- date:           2026-12-24T10:00:00Z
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

ALTER TABLE cost_allocation.outbox DROP COLUMN IF EXISTS headers;
ALTER TABLE service_templates.template_outbox_events DROP COLUMN IF EXISTS headers;
ALTER TABLE incident_management.outbox DROP COLUMN IF EXISTS headers;
ALTER TABLE image_security.outbox DROP COLUMN IF EXISTS headers;
ALTER TABLE self_service_provisioning.outbox DROP COLUMN IF EXISTS headers;
ALTER TABLE slo_management.slo_outbox_events DROP COLUMN IF EXISTS headers;
ALTER TABLE deployment_orchestrator.outbox DROP COLUMN IF EXISTS headers;
ALTER TABLE gitops_reconciliation.gitops_outbox_events DROP COLUMN IF EXISTS headers;
ALTER TABLE role_based_access_control.rbac_audit_outbox DROP COLUMN IF EXISTS headers;
