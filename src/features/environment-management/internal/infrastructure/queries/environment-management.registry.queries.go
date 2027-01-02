/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY SQL QUERIES (V.3 role 12)

 1. Role:
    - Centralizes parameterized PostgreSQL statements for EnvironmentRegistryRepositoryPort,
    operation ledger, outbox events, and quota queries.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	QueryUpsertEnvClass = `
		INSERT INTO environment_management.env_classes (
			id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, freeze_windows, ttl_max_seconds, data_policy,
			guardrail_bundle_version, max_quota_per_tenant, tf_state_bucket, tf_state_kms_key_by_region,
			version, effective_from, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, folder_id=EXCLUDED.folder_id, allowed_regions=EXCLUDED.allowed_regions,
			perimeter_id=EXCLUDED.perimeter_id, shared_vpc_host_by_region=EXCLUDED.shared_vpc_host_by_region,
			approver_roles=EXCLUDED.approver_roles, freeze_calendar_ref=EXCLUDED.freeze_calendar_ref,
			freeze_windows=EXCLUDED.freeze_windows,
			ttl_max_seconds=EXCLUDED.ttl_max_seconds, data_policy=EXCLUDED.data_policy,
			guardrail_bundle_version=EXCLUDED.guardrail_bundle_version,
			max_quota_per_tenant=EXCLUDED.max_quota_per_tenant,
			tf_state_bucket=EXCLUDED.tf_state_bucket, tf_state_kms_key_by_region=EXCLUDED.tf_state_kms_key_by_region,
			version=EXCLUDED.version, effective_from=EXCLUDED.effective_from, updated_at=EXCLUDED.updated_at`

	QueryGetEnvClass = `
		SELECT id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, freeze_windows, ttl_max_seconds, data_policy,
			guardrail_bundle_version, max_quota_per_tenant, tf_state_bucket, tf_state_kms_key_by_region,
			version, effective_from, created_at, updated_at
		FROM environment_management.env_classes WHERE id = $1 OR name = $1 LIMIT 1`

	QueryListEnvClasses = `
		SELECT id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, freeze_windows, ttl_max_seconds, data_policy,
			guardrail_bundle_version, max_quota_per_tenant, tf_state_bucket, tf_state_kms_key_by_region,
			version, effective_from, created_at, updated_at
		FROM environment_management.env_classes ORDER BY name ASC, id`

	QueryPageEnvClasses = `
		SELECT id, name, folder_id, allowed_regions, perimeter_id, shared_vpc_host_by_region,
			approver_roles, freeze_calendar_ref, freeze_windows, ttl_max_seconds, data_policy,
			guardrail_bundle_version, max_quota_per_tenant, tf_state_bucket, tf_state_kms_key_by_region,
			version, effective_from, created_at, updated_at
		FROM environment_management.env_classes
		WHERE ($1 = '' OR (name, id) > (SELECT name, id FROM environment_management.env_classes WHERE id::text = $1))
		ORDER BY name ASC, id ASC
		LIMIT $2;`

	QueryUpsertEnvType = `
		INSERT INTO environment_management.env_types (
			id, name, class_ref, promotion_from, gates, required_apis, allow_emergency, version, effective_from, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name, class_ref=EXCLUDED.class_ref, promotion_from=EXCLUDED.promotion_from,
			gates=EXCLUDED.gates, required_apis=EXCLUDED.required_apis, allow_emergency=EXCLUDED.allow_emergency,
			version=EXCLUDED.version, effective_from=EXCLUDED.effective_from, updated_at=EXCLUDED.updated_at`

	QueryGetEnvType = `
		SELECT id, name, class_ref, promotion_from, gates, required_apis, allow_emergency, version, effective_from, created_at, updated_at
		FROM environment_management.env_types WHERE id = $1 OR name = $1 LIMIT 1`

	QueryListEnvTypes = `
		SELECT id, name, class_ref, promotion_from, gates, required_apis, allow_emergency, version, effective_from, created_at, updated_at
		FROM environment_management.env_types ORDER BY name ASC, id`

	QueryPageEnvTypes = `
		SELECT id, name, class_ref, promotion_from, gates, required_apis, allow_emergency, version, effective_from, created_at, updated_at
		FROM environment_management.env_types
		WHERE ($1 = '' OR (name, id) > (SELECT name, id FROM environment_management.env_types WHERE id::text = $1))
		ORDER BY name ASC, id ASC
		LIMIT $2;`

	QuerySaveEnvironment = `
		INSERT INTO environment_management.environments (
			env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)
		ON CONFLICT (env_uid) DO UPDATE SET
			regions=EXCLUDED.regions, project_ids=EXCLUDED.project_ids, project_numbers=EXCLUDED.project_numbers,
			subnet_cidrs=EXCLUDED.subnet_cidrs, kms_keys=EXCLUDED.kms_keys,
			identities=EXCLUDED.identities, data_classes=EXCLUDED.data_classes,
			billing_account=EXCLUDED.billing_account, state=EXCLUDED.state,
			posture_status=EXCLUDED.posture_status, retention_decision=EXCLUDED.retention_decision,
			terraform_stack=EXCLUDED.terraform_stack, reap_at=EXCLUDED.reap_at,
			audit_findings=EXCLUDED.audit_findings, version=EXCLUDED.version, updated_at=EXCLUDED.updated_at`

	QueryUpdateEnvironmentFenced = `
		UPDATE environment_management.environments SET
			regions=$2, project_ids=$3, project_numbers=$4, subnet_cidrs=$5, kms_keys=$6,
			identities=$7, data_classes=$8, billing_account=$9, state=$10, posture_status=$11,
			retention_decision=$12, terraform_stack=$13, reap_at=$14, audit_findings=$15,
			version=$16, updated_at=$17
		WHERE env_uid = $1 AND version = $18`

	QueryLockTenantClassQuota = `SELECT pg_advisory_xact_lock(hashtext($1 || ':' || $2))`

	QueryGetEnvironment = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		FROM environment_management.environments WHERE env_uid = $1 AND ($2 = '' OR tenant_ref = $2)`

	QueryListEnvironments = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		FROM environment_management.environments WHERE tenant_ref = $1 ORDER BY created_at DESC, env_uid`

	QueryPageEnvironments = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		FROM environment_management.environments WHERE tenant_ref = $1
		AND ($2 = '' OR (created_at, env_uid) < (SELECT created_at, env_uid FROM environment_management.environments WHERE env_uid::text = $2))
		ORDER BY created_at DESC, env_uid DESC
		LIMIT $3;`

	QueryListAllEnvironments = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		FROM environment_management.environments ORDER BY created_at DESC, env_uid`

	QueryPageAllEnvironments = `
		SELECT env_uid, tenant_ref, app_ref, type_ref, class_ref, mode, regions,
			project_ids, project_numbers, subnet_cidrs, kms_keys, identities, data_classes, billing_account, state,
			posture_status, retention_decision, terraform_stack, reap_at, audit_findings,
			version, created_at, updated_at
		FROM environment_management.environments
		WHERE ($1 = '' OR (created_at, env_uid) < (SELECT created_at, env_uid FROM environment_management.environments WHERE env_uid::text = $1))
		ORDER BY created_at DESC, env_uid DESC
		LIMIT $2;`

	QueryCountActiveEnvsByTenantClass = `
		SELECT COUNT(*) FROM environment_management.environments
		WHERE tenant_ref = $1 AND class_ref = $2 AND state != 'RETIRED'`

	QueryIsProjectIDRetired = `SELECT EXISTS(SELECT 1 FROM environment_management.retired_project_ids WHERE project_id = $1)`

	QueryRetireProjectID = `
		INSERT INTO environment_management.retired_project_ids (project_id, retired_at) VALUES ($1, $2)
		ON CONFLICT (project_id) DO NOTHING`

	QuerySavePreview = `
		INSERT INTO environment_management.ephemeral_previews (
			id, tenant_ref, app_ref, pr_ref, env_uid, namespace, dns_record, ttl_seconds, reap_at, state, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			namespace=EXCLUDED.namespace, dns_record=EXCLUDED.dns_record,
			reap_at=EXCLUDED.reap_at, state=EXCLUDED.state, updated_at=EXCLUDED.updated_at`

	QueryGetPreview = `
		SELECT id, tenant_ref, app_ref, pr_ref, env_uid, namespace, dns_record, ttl_seconds, reap_at, state, created_at, updated_at
		FROM environment_management.ephemeral_previews WHERE id = $1 AND ($2 = '' OR tenant_ref = $2)`

	QueryGetPreviewByKey = `
		SELECT id, tenant_ref, app_ref, pr_ref, env_uid, namespace, dns_record, ttl_seconds, reap_at, state, created_at, updated_at
		FROM environment_management.ephemeral_previews WHERE tenant_ref = $1 AND app_ref = $2 AND pr_ref = $3 LIMIT 1`

	QueryCountActivePreviewsByTenant = `
		SELECT COUNT(*) FROM environment_management.ephemeral_previews
		WHERE tenant_ref = $1 AND state != 'RETIRED'`

	QueryListExpiredPreviews = `
		SELECT id, tenant_ref, app_ref, pr_ref, env_uid, namespace, dns_record, ttl_seconds, reap_at, state, created_at, updated_at
		FROM environment_management.ephemeral_previews WHERE state != 'RETIRED' AND reap_at <= $1`

	QuerySaveFlow = `
		INSERT INTO environment_management.cross_env_flows (
			id, source_env, target_env, tenant_ref, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (id) DO UPDATE SET
			state=EXCLUDED.state, rendered_controls=EXCLUDED.rendered_controls,
			approver=EXCLUDED.approver, approved_at=EXCLUDED.approved_at,
			dry_run_started_at=EXCLUDED.dry_run_started_at, soak_until=EXCLUDED.soak_until, updated_at=EXCLUDED.updated_at`

	QueryGetFlow = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE id = $1 AND ($2 = '' OR tenant_ref = $2)`

	QueryListFlowsByEnv = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE (source_env = $1 OR target_env = $1) AND ($2 = '' OR tenant_ref = $2) ORDER BY created_at DESC, id`

	QueryPageFlowsByEnv = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE (source_env = $1 OR target_env = $1) AND ($4 = '' OR tenant_ref = $4)
		AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM environment_management.cross_env_flows WHERE id::text = $2))
		ORDER BY created_at DESC, id DESC
		LIMIT $3;`

	QueryListExpiringFlows = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE state = 'ACTIVE' AND expires_at <= $1`

	QueryListSoakedFlows = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE state = 'DRY_RUN_SOAK' AND soak_until IS NOT NULL AND soak_until <= $1`

	QueryListActiveFlows = `
		SELECT id, tenant_ref, source_env, target_env, kind, services, methods, identities, direction,
			state, rendered_controls, approver, approved_at, dry_run_started_at, soak_until, expires_at, created_at, updated_at
		FROM environment_management.cross_env_flows WHERE state IN ('ACTIVE', 'EXPIRING_WARNED')`

	QuerySetPlatformScope = `SELECT set_config('app.statement_scope', 'platform', true)`

	QueryClearPlatformScope = `SELECT set_config('app.statement_scope', '', true)`

	QueryListAllocatedCIDRs = `
		SELECT cidr FROM environment_management.cidr_allocations
		WHERE env_class_id = $1 AND region = $2 FOR UPDATE`

	QueryInsertAllocatedCIDR = `
		INSERT INTO environment_management.cidr_allocations (
			id, tenant_id, env_class_id, region, env_uid, cidr, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7)`

	QuerySavePromotion = `
		INSERT INTO environment_management.promotions (
			id, target_env, source_env, tenant_ref, app_ref, digest, plan_hash, requester, approver,
			emergency, incident_link, break_glass_approvers, state, gates_status, rollout_status, pr_url, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (id) DO UPDATE SET
			approver=EXCLUDED.approver, state=EXCLUDED.state, gates_status=EXCLUDED.gates_status,
			rollout_status=EXCLUDED.rollout_status, pr_url=EXCLUDED.pr_url, updated_at=EXCLUDED.updated_at`

	QueryGetPromotion = `
		SELECT id, target_env, source_env, tenant_ref, app_ref, digest, plan_hash, requester, approver,
			emergency, incident_link, break_glass_approvers, state, gates_status, rollout_status, pr_url, created_at, updated_at
		FROM environment_management.promotions WHERE id = $1 AND ($2 = '' OR tenant_ref = $2)`

	QuerySaveAccessRequest = `
		INSERT INTO environment_management.access_requests (
			id, env_uid, tenant_ref, requester, approver, approved_at, role, justification, ticket_ref, duration_seconds, state, expires_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (id) DO UPDATE SET
			approver=EXCLUDED.approver, approved_at=EXCLUDED.approved_at, state=EXCLUDED.state, updated_at=EXCLUDED.updated_at`

	QueryGetAccessRequest = `
		SELECT id, env_uid, tenant_ref, requester, approver, approved_at, role, justification, ticket_ref, duration_seconds, state, expires_at, created_at, updated_at
		FROM environment_management.access_requests WHERE id = $1 AND ($2 = '' OR tenant_ref = $2)`

	QueryListAccessRequestsByEnv = `
		SELECT id, env_uid, tenant_ref, requester, approver, approved_at, role, justification, ticket_ref, duration_seconds, state, expires_at, created_at, updated_at
		FROM environment_management.access_requests WHERE env_uid = $1 AND ($2 = '' OR tenant_ref = $2) ORDER BY created_at DESC, id`

	QueryPageAccessRequestsByEnv = `
		SELECT id, env_uid, tenant_ref, requester, approver, approved_at, role, justification, ticket_ref, duration_seconds, state, expires_at, created_at, updated_at
		FROM environment_management.access_requests WHERE env_uid = $1 AND ($2 = '' OR tenant_ref = $2)
		AND ($3 = '' OR (created_at, id) < (SELECT created_at, id FROM environment_management.access_requests WHERE id::text = $3))
		ORDER BY created_at DESC, id DESC
		LIMIT $4;`

	QuerySaveOperation = `
		INSERT INTO environment_management.operation_ledger (
			id, env_uid, tenant_ref, idempotency_key, operation_type, external_op_name, step, plan_hash, status, error_message, request_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (id) DO UPDATE SET
			external_op_name=EXCLUDED.external_op_name, step=EXCLUDED.step, plan_hash=EXCLUDED.plan_hash,
			status=EXCLUDED.status, error_message=EXCLUDED.error_message, updated_at=EXCLUDED.updated_at`

	QueryGetOperationByKey = `
		SELECT id, env_uid, tenant_ref, idempotency_key, operation_type, external_op_name, step, plan_hash, status, error_message, request_id, created_at, updated_at
		FROM environment_management.operation_ledger WHERE idempotency_key = $1 AND ($2 = '' OR tenant_ref = $2) LIMIT 1`

	QueryAppendOutbox = `
		INSERT INTO environment_management.outbox (
			id, tenant_ref, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, payload, headers, occurred_at, published_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`

	QueryListOutbox = `
		SELECT id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, payload, headers, occurred_at, published_at
		FROM environment_management.outbox ORDER BY occurred_at DESC LIMIT 100`

	QueryGetOutbox = `
		SELECT id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, payload, headers, occurred_at, published_at
		FROM environment_management.outbox WHERE id = $1 AND tenant_ref = $2`

	QuerySetCurrentTenant = `SELECT set_config('app.current_tenant', $1, true)`

	QueryUpsertTenantProject = `
		INSERT INTO environment_management.tenant_projects (
			id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
			onboarding_mode, status, enabled_apis, error_message
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10)
		ON CONFLICT (tenant_id, gcp_project_id)
		DO UPDATE SET status = EXCLUDED.status, enabled_apis = EXCLUDED.enabled_apis,
		              error_message = EXCLUDED.error_message,
		              version = environment_management.tenant_projects.version + 1, updated_at = NOW()`

	QueryInsertOnboardingTransition = `
		INSERT INTO environment_management.project_onboarding_transitions (
			id, tenant_id, project_record_id, from_status, to_status, reason
		) VALUES ($1,$2,$3,$4,$5,$6)`

	QueryGetTenantProject = `
		SELECT id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
		       onboarding_mode, status, enabled_apis, error_message, created_at, updated_at
		FROM environment_management.tenant_projects
		WHERE tenant_id = $1 AND gcp_project_id = $2 LIMIT 1`

	QueryListTenantProjects = `
		SELECT id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
		       onboarding_mode, status, enabled_apis, error_message, created_at, updated_at
		FROM environment_management.tenant_projects WHERE tenant_id = $1 ORDER BY updated_at DESC, id`

	QueryPageTenantProjects = `
		SELECT id, public_id, tenant_id, gcp_project_id, parent_resource, billing_account_id,
		       onboarding_mode, status, enabled_apis, error_message, created_at, updated_at
		FROM environment_management.tenant_projects WHERE tenant_id = $1
		AND ($2 = '' OR (updated_at, id) < (SELECT updated_at, id FROM environment_management.tenant_projects WHERE id::text = $2))
		ORDER BY updated_at DESC, id DESC
		LIMIT $3;`
)

const (
	RelayReadScope  = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelaySelect     = `SELECT id::text, tenant_ref, event_type, aggregate_type || '/' || aggregate_id, payload::text, occurred_at, headers::text
	FROM environment_management.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_environment_management', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE environment_management.outbox SET published_at = now() WHERE tenant_ref = $1 AND id::text = $2`

	RelayFail = `UPDATE environment_management.outbox SET attempts = attempts + 1 WHERE tenant_ref = $1 AND id::text = $2 RETURNING attempts`
)

const (
	LoadEdgeSettingsSQL = `SELECT dns_project_id, dns_zone, iap_backend_service
FROM environment_management.edge_settings WHERE tenant_ref = $1`

	SaveEdgeSettingsSQL = `INSERT INTO environment_management.edge_settings (tenant_ref, dns_project_id, dns_zone, iap_backend_service, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_ref) DO UPDATE SET dns_project_id = EXCLUDED.dns_project_id, dns_zone = EXCLUDED.dns_zone,
iap_backend_service = EXCLUDED.iap_backend_service, updated_by = EXCLUDED.updated_by, updated_at = now()`
)
