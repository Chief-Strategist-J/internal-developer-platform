SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP POLICY IF EXISTS st_outbox_tenant_isolation ON service_templates.template_outbox_events;
DROP POLICY IF EXISTS st_upgrades_tenant_isolation ON service_templates.template_upgrade_prs;
DROP POLICY IF EXISTS st_lineage_tenant_isolation ON service_templates.template_lineage;
DROP POLICY IF EXISTS st_instantiations_tenant_isolation ON service_templates.template_instantiations;
DROP POLICY IF EXISTS st_templates_tenant_isolation ON service_templates.service_templates;
DROP POLICY IF EXISTS st_tenant_ref_tenant_isolation ON service_templates.tenant_ref;

DROP TRIGGER IF EXISTS st_outbox_immutable_tg ON service_templates.template_outbox_events;
DROP TRIGGER IF EXISTS st_upgrades_ver_tg ON service_templates.template_upgrade_prs;
DROP TRIGGER IF EXISTS st_lineage_ver_tg ON service_templates.template_lineage;
DROP TRIGGER IF EXISTS st_instantiations_ver_tg ON service_templates.template_instantiations;
DROP TRIGGER IF EXISTS st_templates_ver_tg ON service_templates.service_templates;
DROP TRIGGER IF EXISTS st_tenant_ref_ver_tg ON service_templates.tenant_ref;

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_outbox_events;
DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_upgrade_prs;
DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_lineage;
DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.template_instantiations;
DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.service_templates;

DROP INDEX IF EXISTS service_templates.idx_st_outbox_unpub;
DROP INDEX IF EXISTS service_templates.idx_st_upgrades_lineage_fk;
DROP INDEX IF EXISTS service_templates.idx_st_upgrades_status;
DROP INDEX IF EXISTS service_templates.idx_st_lineage_tpl_fk;
DROP INDEX IF EXISTS service_templates.idx_st_lineage_template;
DROP INDEX IF EXISTS service_templates.idx_st_instantiations_tpl_fk;
DROP INDEX IF EXISTS service_templates.idx_st_instantiations_status;
DROP INDEX IF EXISTS service_templates.idx_st_templates_status;

DROP TABLE IF EXISTS service_templates.template_outbox_events;
DROP TABLE IF EXISTS service_templates.template_upgrade_prs;
DROP TABLE IF EXISTS service_templates.template_lineage;
DROP TABLE IF EXISTS service_templates.template_instantiations;
DROP TABLE IF EXISTS service_templates.service_templates;
DROP TABLE IF EXISTS service_templates.tenant_ref;

DROP FUNCTION IF EXISTS service_templates.st_guard_outbox_immutable();
DROP FUNCTION IF EXISTS service_templates.st_bump_version_and_updated_at();
DROP FUNCTION IF EXISTS service_templates.st_require_active_tenant();

DROP SCHEMA IF EXISTS service_templates;
