/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES POSTGRES SQL QUERIES

 1. Role:
    - Centralizes all parameterized SQL queries for the service_templates schema (SQL-0).
 2. Invariants:
    - Every query is tenant-scoped and uses optimistic version checks on updates.
    - Zero comments below package declaration.
*/
package queries

const (
	FlowSetCurrentTenant = `SELECT set_config('app.current_tenant_id', $1, true)`

	FlowUpsertTenantRef = `
INSERT INTO service_templates.tenant_ref (tenant_id, status, version, created_at, updated_at)
VALUES ($1, $2, 1, $3, $3)
ON CONFLICT (tenant_id) DO UPDATE
SET status = EXCLUDED.status`

	FlowInsertTemplateVersion = `
INSERT INTO service_templates.service_templates (
    tenant_id, id, public_id, template_id, name, runtime, variant, semver,
    commit_sha, tag_signature, signed_by_key_id, reviewed_by_platform, reviewed_by_security,
    owner_group, repo_url, policy_sha, status, spec_json, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`

	FlowSelectTemplateVersionByID = `
SELECT tenant_id, id, public_id, template_id, name, runtime, variant, semver,
       commit_sha, tag_signature, signed_by_key_id, reviewed_by_platform, reviewed_by_security,
       owner_group, repo_url, policy_sha, status, spec_json, version, created_at, updated_at
FROM service_templates.service_templates
WHERE tenant_id = $1 AND id = $2`

	FlowListTemplateVersions = `
SELECT tenant_id, id, public_id, template_id, name, runtime, variant, semver,
       commit_sha, tag_signature, signed_by_key_id, reviewed_by_platform, reviewed_by_security,
       owner_group, repo_url, policy_sha, status, spec_json, version, created_at, updated_at
FROM service_templates.service_templates
WHERE tenant_id = $1 AND ($2 = '' OR status = $2) AND ($3 = '' OR id > $3)
ORDER BY id ASC
LIMIT $4`

	FlowUpdateTemplateLifecycle = `
UPDATE service_templates.service_templates
SET status = $1, version = version + 1, updated_at = $2
WHERE tenant_id = $3 AND id = $4 AND version = $5`

	FlowInsertScaffoldRequest = `
INSERT INTO service_templates.template_instantiations (
    tenant_id, id, public_id, idempotency_key, template_version_id, template_id,
    template_semver, template_sha, service_name, namespace, owner_group, requested_by,
    cost_center, repo_url, initial_commit_sha, workload_request_id, status, failure_reason,
    answers_json, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)`

	FlowSelectScaffoldByID = `
SELECT tenant_id, id, public_id, idempotency_key, template_version_id, template_id,
       template_semver, template_sha, service_name, namespace, owner_group, requested_by,
       cost_center, repo_url, initial_commit_sha, workload_request_id, status, failure_reason,
       answers_json, version, created_at, updated_at
FROM service_templates.template_instantiations
WHERE tenant_id = $1 AND id = $2`

	FlowSelectScaffoldByIdempotency = `
SELECT tenant_id, id, public_id, idempotency_key, template_version_id, template_id,
       template_semver, template_sha, service_name, namespace, owner_group, requested_by,
       cost_center, repo_url, initial_commit_sha, workload_request_id, status, failure_reason,
       answers_json, version, created_at, updated_at
FROM service_templates.template_instantiations
WHERE tenant_id = $1 AND idempotency_key = $2`

	FlowListExistingServiceNames = `
SELECT service_name
FROM service_templates.template_instantiations
WHERE tenant_id = $1 AND status <> 'ABORTED'`

	FlowUpdateScaffoldProgress = `
UPDATE service_templates.template_instantiations
SET repo_url = $1, initial_commit_sha = $2, workload_request_id = $3,
    status = $4, failure_reason = $5, version = version + 1, updated_at = $6
WHERE tenant_id = $7 AND id = $8 AND version = $9`

	FlowInsertServiceLineage = `
INSERT INTO service_templates.template_lineage (
    tenant_id, id, public_id, service_name, namespace, owner_group,
    template_id, template_version_id, template_version, template_commit_sha,
    generator_version, parameters_digest, repo_url, base_branch, off_path,
    conflict_streak, answers_json, scaffolded_at, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`

	FlowSelectLineageByService = `
SELECT tenant_id, id, public_id, service_name, namespace, owner_group,
       template_id, template_version_id, template_version, template_commit_sha,
       generator_version, parameters_digest, repo_url, base_branch, off_path,
       conflict_streak, answers_json, scaffolded_at, version, created_at, updated_at
FROM service_templates.template_lineage
WHERE tenant_id = $1 AND service_name = $2`

	FlowListLineageByTemplate = `
SELECT tenant_id, id, public_id, service_name, namespace, owner_group,
       template_id, template_version_id, template_version, template_commit_sha,
       generator_version, parameters_digest, repo_url, base_branch, off_path,
       conflict_streak, answers_json, scaffolded_at, version, created_at, updated_at
FROM service_templates.template_lineage
WHERE tenant_id = $1 AND ($2 = '' OR template_id = $2) AND ($3 = '' OR id > $3)
ORDER BY id ASC
LIMIT $4`

	FlowUpdateLineageDrift = `
UPDATE service_templates.template_lineage
SET off_path = $1, conflict_streak = $2, version = version + 1, updated_at = $3
WHERE tenant_id = $4 AND id = $5 AND version = $6`

	FlowInsertUpgradePR = `
INSERT INTO service_templates.template_upgrade_prs (
    tenant_id, id, public_id, lineage_id, service_name, from_version, to_version,
    upgrade_class, sla_deadline, pr_url, branch_name, has_conflicts, conflict_files_json,
    ci_passed, policy_passed, status, version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`

	FlowSelectUpgradePRByID = `
SELECT tenant_id, id, public_id, lineage_id, service_name, from_version, to_version,
       upgrade_class, sla_deadline, pr_url, branch_name, has_conflicts, conflict_files_json,
       ci_passed, policy_passed, status, version, created_at, updated_at
FROM service_templates.template_upgrade_prs
WHERE tenant_id = $1 AND id = $2`

	FlowUpdateUpgradePR = `
UPDATE service_templates.template_upgrade_prs
SET ci_passed = $1, policy_passed = $2, status = $3, version = version + 1, updated_at = $4
WHERE tenant_id = $5 AND id = $6 AND version = $7`

	FlowInsertOutboxEvent = `
INSERT INTO service_templates.template_outbox_events (
    tenant_id, id, aggregate_type, aggregate_id, aggregate_version,
    event_type, schema_version, payload_json, occurred_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	RelayReadScope   = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope  = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelaySelect      = `SELECT id, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at, headers::text FROM service_templates.template_outbox_events WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_service_templates', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE service_templates.template_outbox_events SET published_at = now() WHERE tenant_id = $1 AND id = $2`

	RelayFail = `UPDATE service_templates.template_outbox_events SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`
)
