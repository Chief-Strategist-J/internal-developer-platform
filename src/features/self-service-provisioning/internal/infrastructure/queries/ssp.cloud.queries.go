/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY SQL QUERIES (D-07, DC-72)

 1. Role:
    - Parameterized SQL constants for cloud_resources, cloud_resource_history, cloud_operations,
    and cluster_infrastructure_links under self_service_provisioning schema.
 2. Invariants:
    - Zero inline SQL strings in adapters or services; zero inline comments below header.
*/
package queries

const FlowSelectCloudResources = `
SELECT tenant_id, id, provider, connection_id, region, resource_type, provider_resource_id,
       name, environment, project_id, workspace_id, status, managed_by, tags,
       COALESCE(provider_created_at, discovered_at), discovered_at, last_synced_at, version, metadata
FROM self_service_provisioning.cloud_resources
WHERE tenant_id = $1 AND status <> 'DELETED'
  AND ($2 = '' OR provider = $2)
  AND ($3 = '' OR region = $3)
  AND ($4 = '' OR resource_type = $4)
  AND ($5 = '' OR environment = $5)
  AND ($6 = '' OR status = $6)
ORDER BY discovered_at DESC, id ASC`

const FlowSelectCloudResourceByID = `
SELECT tenant_id, id, provider, connection_id, region, resource_type, provider_resource_id,
       name, environment, project_id, workspace_id, status, managed_by, tags, relationships, terraform_link,
       COALESCE(provider_created_at, discovered_at), discovered_at, last_synced_at, version, metadata
FROM self_service_provisioning.cloud_resources
WHERE tenant_id = $1 AND id = $2 AND status <> 'DELETED'`

const FlowSoftDeleteCloudResource = `
UPDATE self_service_provisioning.cloud_resources
SET status = 'DELETED', last_synced_at = NOW(), version = version + 1
WHERE tenant_id = $1 AND id = $2 AND status <> 'DELETED' AND version = $3`

const FlowSelectCloudResourceHistory = `
SELECT tenant_id, id, resource_id, occurred_at, kind, actor_id, run_id, summary, changes
FROM self_service_provisioning.cloud_resource_history
WHERE tenant_id = $1 AND resource_id = $2
ORDER BY occurred_at DESC, id ASC`

const FlowInsertCloudOperation = `
INSERT INTO self_service_provisioning.cloud_operations
    (tenant_id, id, kind, resource_id, provider, status, requested_by, requested_at, completed_at, failure)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb)
RETURNING requested_at`

const FlowSelectCloudOperationByID = `
SELECT tenant_id, id, kind, resource_id, provider, status, requested_by, requested_at, completed_at, failure
FROM self_service_provisioning.cloud_operations
WHERE tenant_id = $1 AND id = $2`

const FlowInsertClusterInfraLink = `
INSERT INTO self_service_provisioning.cluster_infrastructure_links
    (tenant_id, id, infrastructure_project_id, workspace_id, provider, cluster_resource_id, cluster_name,
     connection_mode, connection_status, api_server_reachable, last_checked_at, registered_by, registered_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true, NOW(), $10, NOW())
ON CONFLICT (tenant_id, id) DO UPDATE SET
    connection_mode = EXCLUDED.connection_mode,
    connection_status = EXCLUDED.connection_status,
    last_checked_at = NOW()
RETURNING registered_at`

const FlowSelectClusterInfraLink = `
SELECT tenant_id, id, infrastructure_project_id, workspace_id, provider, cluster_resource_id, cluster_name,
       connection_mode, connection_status, api_server_reachable, last_checked_at, last_connected_at,
       failure_reason, next_retry_at, registered_by, registered_at
FROM self_service_provisioning.cluster_infrastructure_links
WHERE tenant_id = $1 AND id = $2`

const FlowUpdateClusterReconnect = `
UPDATE self_service_provisioning.cluster_infrastructure_links
SET connection_status = 'PENDING', last_checked_at = NOW()
WHERE tenant_id = $1 AND id = $2`
