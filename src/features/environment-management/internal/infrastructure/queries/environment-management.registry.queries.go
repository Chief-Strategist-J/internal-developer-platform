/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY SQL QUERIES (V.3 role 10)

 1. Role:
    - Centralizes parameterized PostgreSQL statements for EnvironmentRegistryRepositoryPort.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	QueryUpsertEnvClass = `
		INSERT INTO environment_management.env_classes (
			id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, ttl_max_seconds, data_policy,
			guardrail_bundle_version, version, effective_from, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, folder_id=EXCLUDED.folder_id, allowed_regions=EXCLUDED.allowed_regions,
			perimeter_id=EXCLUDED.perimeter_id, shared_vpc_host_by_region=EXCLUDED.shared_vpc_host_by_region,
			approver_roles=EXCLUDED.approver_roles, freeze_calendar_ref=EXCLUDED.freeze_calendar_ref,
			ttl_max_seconds=EXCLUDED.ttl_max_seconds, data_policy=EXCLUDED.data_policy,
			guardrail_bundle_version=EXCLUDED.guardrail_bundle_version, version=EXCLUDED.version,
			effective_from=EXCLUDED.effective_from, updated_at=EXCLUDED.updated_at`

	QueryGetEnvClass = `
		SELECT id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, ttl_max_seconds, data_policy,
			guardrail_bundle_version, version, effective_from, created_at, updated_at
		FROM environment_management.env_classes WHERE id = $1 OR name = $1 LIMIT 1`

	QueryListEnvClasses = `
		SELECT id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, ttl_max_seconds, data_policy,
			guardrail_bundle_version, version, effective_from, created_at, updated_at
		FROM environment_management.env_classes ORDER BY name ASC`

	QueryUpsertEnvType = `
		INSERT INTO environment_management.env_types (id, name, class_ref, promotion_from, gates, version, effective_from, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, class_ref=EXCLUDED.class_ref, promotion_from=EXCLUDED.promotion_from,
			gates=EXCLUDED.gates, version=EXCLUDED.version, effective_from=EXCLUDED.effective_from,
			updated_at=EXCLUDED.updated_at`

	QueryGetEnvType = `
		SELECT id, name, class_ref, promotion_from, gates, version, effective_from, created_at, updated_at
		FROM environment_management.env_types WHERE id = $1 OR name = $1 LIMIT 1`

	QueryListEnvTypes = `
		SELECT id, name, class_ref, promotion_from, gates, version, effective_from, created_at, updated_at
		FROM environment_management.env_types ORDER BY name ASC`

	QuerySaveEnvironment = `
		INSERT INTO environment_management.environments (
			env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, identities, state, reap_at, audit_findings, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (env_uid) DO UPDATE SET
			regions=EXCLUDED.regions, project_ids=EXCLUDED.project_ids, identities=EXCLUDED.identities,
			state=EXCLUDED.state, reap_at=EXCLUDED.reap_at, audit_findings=EXCLUDED.audit_findings,
			version=EXCLUDED.version, updated_at=EXCLUDED.updated_at`

	QueryGetEnvironment = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, identities, state, reap_at, audit_findings, version, created_at, updated_at
		FROM environment_management.environments WHERE env_uid = $1`

	QueryListEnvironments = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, identities, state, reap_at, audit_findings, version, created_at, updated_at
		FROM environment_management.environments WHERE ($1 = '' OR tenant_ref = $1) ORDER BY created_at DESC`

	QueryIsProjectIDRetired = `SELECT EXISTS(SELECT 1 FROM environment_management.retired_project_ids WHERE project_id = $1)`

	QueryRetireProjectID = `
		INSERT INTO environment_management.retired_project_ids (project_id, retired_at) VALUES ($1, $2)
		ON CONFLICT (project_id) DO NOTHING`

	QuerySavePreview = `
		INSERT INTO environment_management.ephemeral_previews (id, tenant_ref, app_ref, pr_ref, env_uid, ttl_seconds, reap_at, state, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			reap_at=EXCLUDED.reap_at, state=EXCLUDED.state, updated_at=EXCLUDED.updated_at`

	QueryGetPreview = `
		SELECT id, tenant_ref, app_ref, pr_ref, env_uid, ttl_seconds, reap_at, state, created_at, updated_at
		FROM environment_management.ephemeral_previews WHERE id = $1`

	QueryListExpiredPreviews = `
		SELECT id, tenant_ref, app_ref, pr_ref, env_uid, ttl_seconds, reap_at, state, created_at, updated_at
		FROM environment_management.ephemeral_previews WHERE state != 'RETIRED' AND reap_at <= $1`

	QuerySaveFlow = `
		INSERT INTO environment_management.cross_env_flows (id, source_env, target_env, kind, services, methods, identities, direction, state, approver, approved_at, expires_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (id) DO UPDATE SET
			state=EXCLUDED.state, approver=EXCLUDED.approver, approved_at=EXCLUDED.approved_at, updated_at=EXCLUDED.updated_at`

	QueryGetFlow = `
		SELECT id, source_env, target_env, kind, services, methods, identities, direction, state, approver, approved_at, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE id = $1`

	QueryListFlowsByEnv = `
		SELECT id, source_env, target_env, kind, services, methods, identities, direction, state, approver, approved_at, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE source_env = $1 OR target_env = $1 ORDER BY created_at DESC`

	QuerySavePromotion = `
		INSERT INTO environment_management.promotions (id, target_env, source_env, digest, plan_hash, requester, approver, state, gates_status, rollout_status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			approver=EXCLUDED.approver, state=EXCLUDED.state, gates_status=EXCLUDED.gates_status, rollout_status=EXCLUDED.rollout_status, updated_at=EXCLUDED.updated_at`

	QueryGetPromotion = `
		SELECT id, target_env, source_env, digest, plan_hash, requester, approver, state, gates_status, rollout_status, created_at, updated_at
		FROM environment_management.promotions WHERE id = $1`

	QuerySaveAccessRequest = `
		INSERT INTO environment_management.access_requests (id, env_uid, requester, role, justification, duration_seconds, state, expires_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET state=EXCLUDED.state, updated_at=EXCLUDED.updated_at`

	QueryListAccessRequestsByEnv = `
		SELECT id, env_uid, requester, role, justification, duration_seconds, state, expires_at, created_at, updated_at
		FROM environment_management.access_requests WHERE env_uid = $1 ORDER BY created_at DESC`
)
