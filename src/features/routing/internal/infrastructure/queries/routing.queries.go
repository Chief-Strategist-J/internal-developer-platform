/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing SQL QUERIES

  - Named, parameterized queries only; %s takes a table name from the fixed kind map.
*/
package queries

const (
	HeadColumns = "public_id, cluster_public_id, environment, namespace, name, state, version, created_at, updated_at"

	SelectHeads   = "SELECT " + HeadColumns + " FROM %s WHERE ($1 = '' OR cluster_public_id = $1) AND (($2 = '' AND state <> 'DELETED') OR public_id = $2) ORDER BY public_id"
	InsertHead    = "INSERT INTO %s (tenant_id, id, public_id, cluster_public_id, environment, namespace, name, state, version) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)"
	InsertDRHead  = "INSERT INTO routing.destination_rules (tenant_id, id, public_id, cluster_public_id, environment, namespace, name, state, version, host, lb_algorithm, max_connections, outlier_consecutive_errors, outlier_interval_ms, outlier_base_ejection_ms, outlier_max_ejection_percent) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),NULLIF($12,0),NULLIF($13,0),NULLIF($14,0),NULLIF($15,0),NULLIF($16,0))"
	UpdateDRHead  = "UPDATE routing.destination_rules SET state = $2, version = $3, host = $4, lb_algorithm = NULLIF($5,''), max_connections = NULLIF($6,0), outlier_consecutive_errors = NULLIF($7,0), outlier_interval_ms = NULLIF($8,0), outlier_base_ejection_ms = NULLIF($9,0), outlier_max_ejection_percent = NULLIF($10,0) WHERE public_id = $1 AND version = $3 - 1"
	UpdateSEHead  = "UPDATE routing.service_entries SET state = $2, version = $3, location = $4, resolution = $5 WHERE public_id = $1 AND version = $3 - 1"
	InsertSEHead  = "INSERT INTO routing.service_entries (tenant_id, id, public_id, cluster_public_id, environment, namespace, name, state, version, location, resolution) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)"
	UpdateHead    = "UPDATE %s SET state = $2, version = $3 WHERE public_id = $1 AND version = $3 - 1"
	FinishDelete  = "UPDATE %s SET state = 'DELETED', version = version + 1 WHERE public_id = $1 AND state = 'DELETE_PENDING'"
	ResourceRowID = "SELECT id FROM %s WHERE public_id = $1"

	SelectDR = "SELECT host, COALESCE(lb_algorithm,''), COALESCE(max_connections,0), COALESCE(outlier_consecutive_errors,0), COALESCE(outlier_interval_ms,0), COALESCE(outlier_base_ejection_ms,0), COALESCE(outlier_max_ejection_percent,0) FROM routing.destination_rules WHERE id = $1"
	SelectSE = "SELECT location, resolution FROM routing.service_entries WHERE id = $1"

	DeleteGatewayHosts   = "DELETE FROM routing.gateway_server_hosts WHERE server_id IN (SELECT id FROM routing.gateway_servers WHERE gateway_id = $1)"
	DeleteGatewayServers = "DELETE FROM routing.gateway_servers WHERE gateway_id = $1"
	InsertGatewayServer  = "INSERT INTO routing.gateway_servers (tenant_id, id, public_id, gateway_id, position, port, protocol, tls_mode, tls_secret_name) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''))"
	InsertGatewayHost    = "INSERT INTO routing.gateway_server_hosts (tenant_id, server_id, position, host) VALUES ($1,$2,$3,$4)"
	SelectGatewayServers = "SELECT id, port, protocol, COALESCE(tls_mode,''), COALESCE(tls_secret_name,'') FROM routing.gateway_servers WHERE gateway_id = $1 ORDER BY position"
	SelectGatewayHosts   = "SELECT host FROM routing.gateway_server_hosts WHERE server_id = $1 ORDER BY position"
	DeleteVSHosts        = "DELETE FROM routing.virtual_service_hosts WHERE virtual_service_id = $1"
	DeleteVSGateways     = "DELETE FROM routing.virtual_service_gateways WHERE virtual_service_id = $1"
	DeleteRouteMatches   = "DELETE FROM routing.route_matches WHERE route_id IN (SELECT id FROM routing.virtual_service_routes WHERE virtual_service_id = $1)"
	DeleteRouteTargets   = "DELETE FROM routing.route_destinations WHERE route_id IN (SELECT id FROM routing.virtual_service_routes WHERE virtual_service_id = $1)"
	DeleteRoutes         = "DELETE FROM routing.virtual_service_routes WHERE virtual_service_id = $1"
	InsertVSHost         = "INSERT INTO routing.virtual_service_hosts (tenant_id, virtual_service_id, position, host) VALUES ($1,$2,$3,$4)"
	InsertVSGateway      = "INSERT INTO routing.virtual_service_gateways (tenant_id, virtual_service_id, position, gateway_id) VALUES ($1,$2,$3,(SELECT id FROM routing.gateways WHERE public_id = $4))"
	InsertRoute          = "INSERT INTO routing.virtual_service_routes (tenant_id, id, public_id, virtual_service_id, position, name) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''))"
	InsertRouteMatch     = "INSERT INTO routing.route_matches (tenant_id, route_id, position, kind, match_key, match_value) VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)"
	InsertRouteTarget    = "INSERT INTO routing.route_destinations (tenant_id, route_id, position, host, port, subset, weight) VALUES ($1,$2,$3,$4,NULLIF($5,0),NULLIF($6,''),$7)"
	SelectVSHosts        = "SELECT host FROM routing.virtual_service_hosts WHERE virtual_service_id = $1 ORDER BY position"
	SelectVSGateways     = "SELECT g.public_id FROM routing.virtual_service_gateways v JOIN routing.gateways g ON g.tenant_id = v.tenant_id AND g.id = v.gateway_id WHERE v.virtual_service_id = $1 ORDER BY v.position"
	SelectRoutes         = "SELECT id, public_id, position, COALESCE(name,'') FROM routing.virtual_service_routes WHERE virtual_service_id = $1 ORDER BY position"
	SelectRouteMatches   = "SELECT kind, COALESCE(match_key,''), match_value FROM routing.route_matches WHERE route_id = $1 ORDER BY position"
	SelectRouteTargets   = "SELECT host, COALESCE(port,0), COALESCE(subset,''), weight FROM routing.route_destinations WHERE route_id = $1 ORDER BY position"
	DeleteSubsetLabels   = "DELETE FROM routing.subset_labels WHERE subset_id IN (SELECT id FROM routing.destination_rule_subsets WHERE destination_rule_id = $1)"
	DeleteSubsets        = "DELETE FROM routing.destination_rule_subsets WHERE destination_rule_id = $1"
	InsertSubset         = "INSERT INTO routing.destination_rule_subsets (tenant_id, id, public_id, destination_rule_id, position, name) VALUES ($1,$2,$3,$4,$5,$6)"
	InsertSubsetLabel    = "INSERT INTO routing.subset_labels (tenant_id, subset_id, position, label_key, label_value) VALUES ($1,$2,$3,$4,$5)"
	SelectSubsets        = "SELECT id, name FROM routing.destination_rule_subsets WHERE destination_rule_id = $1 ORDER BY position"
	SelectSubsetLabels   = "SELECT label_key, label_value FROM routing.subset_labels WHERE subset_id = $1 ORDER BY position"
	DeleteSEHosts        = "DELETE FROM routing.service_entry_hosts WHERE service_entry_id = $1"
	DeleteSEPorts        = "DELETE FROM routing.service_entry_ports WHERE service_entry_id = $1"
	DeleteSEEndpoints    = "DELETE FROM routing.service_entry_endpoints WHERE service_entry_id = $1"
	InsertSEHost         = "INSERT INTO routing.service_entry_hosts (tenant_id, service_entry_id, position, host) VALUES ($1,$2,$3,$4)"
	InsertSEPort         = "INSERT INTO routing.service_entry_ports (tenant_id, service_entry_id, position, port, name, protocol) VALUES ($1,$2,$3,$4,$5,$6)"
	InsertSEEndpoint     = "INSERT INTO routing.service_entry_endpoints (tenant_id, service_entry_id, position, address, port) VALUES ($1,$2,$3,$4,NULLIF($5,0))"
	SelectSEHosts        = "SELECT host FROM routing.service_entry_hosts WHERE service_entry_id = $1 ORDER BY position"
	SelectSEPorts        = "SELECT port, name, protocol FROM routing.service_entry_ports WHERE service_entry_id = $1 ORDER BY position"
	SelectSEEndpoints    = "SELECT address, COALESCE(port,0) FROM routing.service_entry_endpoints WHERE service_entry_id = $1 ORDER BY position"
	DeleteEgressServers  = "DELETE FROM routing.egress_gateway_servers WHERE egress_gateway_id = $1"
	DeleteEgressHosts    = "DELETE FROM routing.egress_gateway_hosts WHERE egress_gateway_id = $1"
	InsertEgressServer   = "INSERT INTO routing.egress_gateway_servers (tenant_id, egress_gateway_id, position, port, protocol) VALUES ($1,$2,$3,$4,$5)"
	InsertEgressHost     = "INSERT INTO routing.egress_gateway_hosts (tenant_id, egress_gateway_id, position, host) VALUES ($1,$2,$3,$4)"
	SelectEgressServers  = "SELECT port, protocol FROM routing.egress_gateway_servers WHERE egress_gateway_id = $1 ORDER BY position"
	SelectEgressHosts    = "SELECT host FROM routing.egress_gateway_hosts WHERE egress_gateway_id = $1 ORDER BY position"
	DeletePolicyRetries  = "DELETE FROM routing.app_traffic_policy_retry_conditions WHERE policy_id = $1"
	InsertPolicyRetry    = "INSERT INTO routing.app_traffic_policy_retry_conditions (tenant_id, policy_id, position, condition) VALUES ($1,$2,$3,$4)"
	SelectPolicyRetries  = "SELECT condition FROM routing.app_traffic_policy_retry_conditions WHERE policy_id = $1 ORDER BY position"
	SelectPolicy         = "SELECT id, public_id, app_public_id, environment, cluster_public_id, namespace, service_host, version, created_at, updated_at, COALESCE(timeout_ms,0), retry_attempts, COALESCE(per_try_timeout_ms,0), COALESCE(lb_algorithm,''), COALESCE(max_connections,0), COALESCE(max_pending_requests,0), COALESCE(max_requests_per_connection,0), COALESCE(outlier_consecutive_errors,0), COALESCE(outlier_interval_ms,0), COALESCE(outlier_base_ejection_ms,0), COALESCE(outlier_max_ejection_percent,0) FROM routing.app_traffic_policies WHERE app_public_id = $1 AND environment = $2"
	InsertPolicy         = "INSERT INTO routing.app_traffic_policies (tenant_id, id, public_id, app_public_id, environment, cluster_public_id, namespace, version) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)"
	UpdatePolicy         = "UPDATE routing.app_traffic_policies SET cluster_public_id = $2, namespace = $3, service_host = $4, timeout_ms = NULLIF($5,0), retry_attempts = $6, per_try_timeout_ms = NULLIF($7,0), lb_algorithm = NULLIF($8,''), max_connections = NULLIF($9,0), max_pending_requests = NULLIF($10,0), max_requests_per_connection = NULLIF($11,0), outlier_consecutive_errors = NULLIF($12,0), outlier_interval_ms = NULLIF($13,0), outlier_base_ejection_ms = NULLIF($14,0), outlier_max_ejection_percent = NULLIF($15,0), version = $16 WHERE public_id = $1 AND version = $16 - 1"

	ChangeSelect = "SELECT c.public_id, c.cluster_public_id, c.environment, c.resource_kind, c.resource_public_id, c.operation, c.state, COALESCE(c.plan_hash,''), c.expires_at, c.author_id, COALESCE(c.approver_id,''), c.approved_at, COALESCE(c.git_commit,''), COALESCE(c.pull_request_url,''), COALESCE(c.failure_code,''), COALESCE(r.public_id,''), c.version, c.created_at, c.updated_at FROM routing.network_changes c LEFT JOIN routing.network_changes r ON r.tenant_id = c.tenant_id AND r.id = c.rollback_of"
	SelectChange = ChangeSelect + " WHERE c.public_id = $1"
	ListChanges  = ChangeSelect + " WHERE ($1 = '' OR c.state = $1) AND ($2 = '' OR c.cluster_public_id = $2) AND ($3 = '' OR c.resource_public_id = $3) ORDER BY c.id DESC"
	SelectDiff   = "SELECT public_id, manifest_before, manifest_after, COALESCE(plan_hash,'') FROM routing.network_changes WHERE public_id = $1"
	InsertChange = "INSERT INTO routing.network_changes (tenant_id, id, public_id, cluster_public_id, environment, resource_kind, resource_public_id, operation, state, manifest_before, manifest_after, plan_hash, expires_at, author_id, rollback_of) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'PLANNED',$9,$10,$11,$12,$13,(SELECT id FROM routing.network_changes WHERE public_id = NULLIF($14,'')))"
	UpdateChange = "UPDATE routing.network_changes SET state = $2, approver_id = NULLIF($3,''), approved_at = $4, git_commit = NULLIF($5,''), failure_code = NULLIF($6,''), version = version + 1 WHERE public_id = $1 AND version = $7"
	RollBack     = "UPDATE routing.network_changes SET state = 'ROLLED_BACK', version = version + 1 WHERE public_id = $1"
	RunnerScope  = "SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.routing_runner', 'on', true)"
	ClaimChanges = "UPDATE routing.network_changes SET lease_owner = $1, lease_expires_at = now() + make_interval(secs => $2), version = version + 1 WHERE (tenant_id, id) IN (SELECT tenant_id, id FROM routing.network_changes WHERE (state IN ('COMMITTING','PENDING_CONFIRMATION','AWAITING_SYNC','VERIFYING') OR (state IN ('AWAITING_APPROVAL','APPROVED') AND expires_at < now())) AND (lease_expires_at IS NULL OR lease_expires_at < now() OR lease_owner = $1) AND public_id <> ALL(string_to_array($3, ',')) ORDER BY lease_expires_at NULLS FIRST, id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING tenant_id, public_id"
	BeginStep    = "INSERT INTO routing.operation_ledger (tenant_id, id, change_id, step, attempt, state) VALUES ($1,$2,(SELECT id FROM routing.network_changes WHERE public_id = $3),$4,1,'STARTED') ON CONFLICT (tenant_id, change_id, step, attempt) DO UPDATE SET version = operation_ledger.version + 1 RETURNING EXTRACT(EPOCH FROM now() - created_at)::int"
	InsertOutbox = "INSERT INTO routing.outbox (tenant_id, id, aggregate_id, event_type, payload) VALUES ($1,$2,$3,$4,$5)"

	SelectSettings = "SELECT cluster_public_id, git_repository_url, git_ref, manifest_path, argo_application_name, change_expiry_seconds, sync_timeout_seconds, verify_timeout_seconds, max_error_ratio, max_p99_latency_ms, version FROM routing.delivery_settings WHERE cluster_public_id = $1"
	UpsertSettings = "INSERT INTO routing.delivery_settings (tenant_id, cluster_public_id, git_repository_url, git_ref, manifest_path, argo_application_name, change_expiry_seconds, sync_timeout_seconds, verify_timeout_seconds, max_error_ratio, max_p99_latency_ms, version) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (tenant_id, cluster_public_id) DO UPDATE SET git_repository_url = $3, git_ref = $4, manifest_path = $5, argo_application_name = $6, change_expiry_seconds = $7, sync_timeout_seconds = $8, verify_timeout_seconds = $9, max_error_ratio = $10, max_p99_latency_ms = $11, version = $12 WHERE delivery_settings.version = $12 - 1"
)

const (
	SelectPlatform = "SELECT apply_lease_seconds, egress_gateway_selector, version FROM routing.platform_settings"
	UpsertPlatform = "INSERT INTO routing.platform_settings (apply_lease_seconds, egress_gateway_selector, updated_by, version) VALUES ($1,$2,$3,$4) ON CONFLICT (singleton) DO UPDATE SET apply_lease_seconds = $1, egress_gateway_selector = $2, updated_by = $3, version = $4 WHERE platform_settings.version = $4 - 1"
	SelectGitHosts = "SELECT host, created_by, created_at FROM routing.gitops_allowed_hosts ORDER BY host"
	InsertGitHost  = "INSERT INTO routing.gitops_allowed_hosts (host, created_by) VALUES ($1,$2) ON CONFLICT (host) DO NOTHING"
	DeleteGitHost  = "DELETE FROM routing.gitops_allowed_hosts WHERE host = $1"
)

const (
	RelayReadScope   = `SET LOCAL ROLE cdc_routing`
	RelayResetScope  = `RESET ROLE`
	RelayTenantScope = `SELECT set_config('role', 'svc_routing', true), set_config('app.tenant_id', $1, true)`
	RelaySelect      = `SELECT id::text, tenant_id::text, event_type, aggregate_id, payload, occurred_at FROM routing.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayMark = `UPDATE routing.outbox SET published_at = now() WHERE tenant_id = $1 AND id = $2::uuid`
	RelayFail = `UPDATE routing.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2::uuid RETURNING attempts`
)
