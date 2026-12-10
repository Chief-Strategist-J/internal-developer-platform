SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP POLICY IF EXISTS slo_processed_tenant_isolation ON slo_management.processed_events;
DROP POLICY IF EXISTS slo_outbox_tenant_isolation ON slo_management.slo_outbox_events;
DROP POLICY IF EXISTS slo_scorecards_tenant_isolation ON slo_management.slo_monthly_scorecards;
DROP POLICY IF EXISTS slo_overrides_tenant_isolation ON slo_management.budget_overrides;
DROP POLICY IF EXISTS slo_freezes_tenant_isolation ON slo_management.error_budget_freezes;
DROP POLICY IF EXISTS slo_dispatches_tenant_isolation ON slo_management.slo_alert_dispatches;
DROP POLICY IF EXISTS slo_evals_tenant_isolation ON slo_management.slo_evaluations;
DROP POLICY IF EXISTS slo_defs_tenant_isolation ON slo_management.slo_definitions;
DROP POLICY IF EXISTS slo_tenant_ref_tenant_isolation ON slo_management.tenant_ref;

DROP TRIGGER IF EXISTS slo_outbox_immutable_tg ON slo_management.slo_outbox_events;
DROP TRIGGER IF EXISTS slo_processed_immutable_tg ON slo_management.processed_events;
DROP TRIGGER IF EXISTS slo_scorecards_immutable_tg ON slo_management.slo_monthly_scorecards;
DROP TRIGGER IF EXISTS slo_evals_immutable_tg ON slo_management.slo_evaluations;

DROP TRIGGER IF EXISTS slo_overrides_ver_tg ON slo_management.budget_overrides;
DROP TRIGGER IF EXISTS slo_freezes_ver_tg ON slo_management.error_budget_freezes;
DROP TRIGGER IF EXISTS slo_dispatches_ver_tg ON slo_management.slo_alert_dispatches;
DROP TRIGGER IF EXISTS slo_defs_ver_tg ON slo_management.slo_definitions;
DROP TRIGGER IF EXISTS slo_tenant_ref_ver_tg ON slo_management.tenant_ref;

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.processed_events;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_outbox_events;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_monthly_scorecards;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.budget_overrides;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.error_budget_freezes;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_alert_dispatches;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_evaluations;
DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_definitions;

DROP INDEX IF EXISTS slo_management.idx_slo_processed_event;
DROP INDEX IF EXISTS slo_management.idx_slo_outbox_unpub;
DROP INDEX IF EXISTS slo_management.idx_slo_scorecards_period;
DROP INDEX IF EXISTS slo_management.idx_slo_overrides_slo_fk;
DROP INDEX IF EXISTS slo_management.idx_slo_freezes_active_uk;
DROP INDEX IF EXISTS slo_management.idx_slo_freezes_slo_fk;
DROP INDEX IF EXISTS slo_management.idx_slo_dispatches_eval_fk;
DROP INDEX IF EXISTS slo_management.idx_slo_dispatches_slo_fk;
DROP INDEX IF EXISTS slo_management.idx_slo_evals_slo_fk;
DROP INDEX IF EXISTS slo_management.idx_slo_defs_service;
DROP INDEX IF EXISTS slo_management.idx_slo_defs_status;

DROP TABLE IF EXISTS slo_management.processed_events;
DROP TABLE IF EXISTS slo_management.slo_outbox_events;
DROP TABLE IF EXISTS slo_management.slo_monthly_scorecards;
DROP TABLE IF EXISTS slo_management.budget_overrides;
DROP TABLE IF EXISTS slo_management.error_budget_freezes;
DROP TABLE IF EXISTS slo_management.slo_alert_dispatches;
DROP TABLE IF EXISTS slo_management.slo_evaluations;
DROP TABLE IF EXISTS slo_management.slo_definitions;
DROP TABLE IF EXISTS slo_management.tenant_ref;

DROP FUNCTION IF EXISTS slo_management.slo_guard_outbox_immutable();
DROP FUNCTION IF EXISTS slo_management.slo_guard_ledger_immutable();
DROP FUNCTION IF EXISTS slo_management.slo_bump_version_and_updated_at();
DROP FUNCTION IF EXISTS slo_management.slo_require_active_tenant();

DROP SCHEMA IF EXISTS slo_management;
