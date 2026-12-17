# Curl coverage matrix

Source of truth: `src/api/contracts/openapi/<feature>/v1/openapi.yaml` (586 operations, 25 features). "Covered" for the older suites is matched by path only (method not checked); new suites are matched by method and path. Generated statically: nothing was run.

Legend: `new` = suite added in `scripts/test/features/` by this change; `existing` = covered by an older suite or `scripts/check/dev-api-smoke.sh`; `backend not implemented` = Docker, Terraform, cloud-connection and Docker-application operations that the owner confirmed have no backend (no scripts written, see `docs/processes/pending-work.md` section 8).

## Summary

| Feature | Total | Covered | Existing | New | Backend not implemented | Gap |
|---|---|---|---|---|---|---|
| automated-rollback | 10 | 10/10 | 7 | 3 | 0 | 0 |
| autoscaling | 1 | 1/1 | 1 | 0 | 0 | 0 |
| centralized-observability | 7 | 2/2 | 0 | 2 | 5 | 0 |
| cost-allocation | 15 | 4/4 | 0 | 4 | 11 | 0 |
| deployment-orchestrator | 41 | 4/4 | 3 | 1 | 37 | 0 |
| deployment-strategies | 5 | 5/5 | 4 | 1 | 0 | 0 |
| disaster-recovery | 21 | 21/21 | 20 | 1 | 0 | 0 |
| environment-management | 41 | 35/35 | 33 | 2 | 6 | 0 |
| gitops-reconciliation | 9 | 9/9 | 9 | 0 | 0 | 0 |
| health-checks | 2 | 2/2 | 2 | 0 | 0 | 0 |
| identity-integration | 33 | 33/33 | 32 | 1 | 0 | 0 |
| image-security | 20 | 12/12 | 12 | 0 | 8 | 0 |
| incident-management | 5 | 4/4 | 0 | 4 | 1 | 0 |
| infrastructure-as-code | 65 | 0/0 | 0 | 0 | 65 | 0 |
| kubernetes-workload-provisioning | 123 | 87/87 | 6 | 81 | 36 | 0 |
| platform-audit-trail | 1 | 1/1 | 0 | 1 | 0 | 0 |
| platform-regime | 2 | 2/2 | 2 | 0 | 0 | 0 |
| policy-as-code | 12 | 11/11 | 11 | 0 | 1 | 0 |
| role-based-access-control | 21 | 21/21 | 17 | 4 | 0 | 0 |
| secrets-management | 11 | 11/11 | 6 | 5 | 0 | 0 |
| self-service-provisioning | 50 | 7/7 | 4 | 3 | 43 | 0 |
| service-catalog | 9 | 1/1 | 1 | 0 | 8 | 0 |
| service-templates | 11 | 11/11 | 0 | 11 | 0 | 0 |
| slo-management | 12 | 12/12 | 0 | 12 | 0 | 0 |
| source-control-integration | 61 | 61/61 | 0 | 61 | 0 | 0 |

Note: the infrastructure-as-code row counts the per-feature spec, which describes only the unimplemented Terraform program. The implemented API (`/api/v1/iac/*`, 17 operations, described only in `openapi/v1.yaml`) is covered by `infrastructure-as-code.curl.sh`.

Covered column = covered / implemented operations (total minus backend not implemented).

## New suites

| Suite | Features | Env |
|---|---|---|
| cluster-management | kubernetes-workload-provisioning `/cluster/*`, `/clusters/{id}/*` | CLUSTER_ID, CLUSTER_ALLOW_NODE_MUTATION |
| source-control-integration | source-control-integration | SCM_GITHUB_TOKEN+SCM_GITHUB_REPO, SCM_GITLAB_TOKEN+SCM_GITLAB_REPO, SCM_ALLOW_REPO_WRITES |
| slo-management, service-templates (TEMPLATE_* signed release), centralized-observability, incident-management (INCIDENT_WEBHOOK_TOKEN), secrets-management, platform-audit-trail, cost-allocation | same-named features | RBAC_BOOTSTRAP_SECRET, API_URL/API_BASE, TENANT_ID |
| infrastructure-as-code | implemented `/api/v1/iac/*` (from `openapi/v1.yaml`) | IAC_MODULE, IAC_CLOUD |
| contract-gap-fill | rollback reasons/targets, strategies catalog, SCIM group patch, DR approve, JIT revoke, preview edge settings, GCP connection, deployment rollback | GCP_PROJECT_ID, GCP_CREDENTIAL |

Every suite needs `curl`, `jq`, `RBAC_BOOTSTRAP_SECRET`; base URL from `API_URL` or `API_BASE`. Registered in `scripts/test/test.curl-api.sh`.

## Per operation

### automated-rollback

| Method | Path | Status |
|---|---|---|
| POST | `/automated-rollback/preflight:evaluate` | covered: existing suite |
| POST | `/automated-rollback/signals:evaluate` | covered: existing suite |
| GET | `/automated-rollback/rollbacks` | covered: existing suite |
| POST | `/automated-rollback/rollbacks` | covered: existing suite |
| GET | `/automated-rollback/rollbacks/targets` | covered: contract-gap-fill |
| GET | `/automated-rollback/rollbacks/reasons` | covered: contract-gap-fill |
| POST | `/automated-rollback/rollbacks/reasons` | covered: contract-gap-fill |
| GET | `/automated-rollback/rollbacks/{publicId}` | covered: existing suite |
| POST | `/automated-rollback/rollbacks/{publicId}:reconcile-git` | covered: existing suite |
| POST | `/automated-rollback/freezes/{serviceName}/breaker:reset` | covered: existing suite |

### autoscaling

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/autoscaling/plans:evaluate` | covered: existing suite |

### centralized-observability

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/observability/logs` | covered: centralized-observability |
| GET | `/api/v1/observability/traces/{traceId}` | covered: centralized-observability |
| GET | `/api/v1/apps/{appId}/health` | backend not implemented |
| GET | `/api/v1/apps/{appId}/metrics` | backend not implemented |
| GET | `/api/v1/apps/{appId}/logs` | backend not implemented |
| GET | `/api/v1/apps/{appId}/alerts` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/metrics` | backend not implemented |

### cost-allocation

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/cost-allocation/runs` | covered: cost-allocation |
| GET | `/api/v1/cost-allocation/runs/{id}` | covered: cost-allocation |
| POST | `/api/v1/cost-allocation/runs/{id}:replay` | covered: cost-allocation |
| POST | `/api/v1/cost-allocation/runs/{id}:publish` | covered: cost-allocation |
| GET | `/api/v1/cloud-costs/overview` | backend not implemented |
| GET | `/api/v1/cloud-costs/accounts` | backend not implemented |
| GET | `/api/v1/cloud-costs/projects` | backend not implemented |
| GET | `/api/v1/cloud-costs/resources` | backend not implemented |
| GET | `/api/v1/cloud-costs/services` | backend not implemented |
| GET | `/api/v1/cloud-costs/trends` | backend not implemented |
| GET | `/api/v1/cloud-costs/forecasts` | backend not implemented |
| GET | `/api/v1/cloud-costs/budgets` | backend not implemented |
| POST | `/api/v1/cloud-costs/budgets` | backend not implemented |
| PATCH | `/api/v1/cloud-costs/budgets/{budgetId}` | backend not implemented |
| DELETE | `/api/v1/cloud-costs/budgets/{budgetId}` | backend not implemented |

### deployment-orchestrator

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/deployments` | covered: existing suite |
| GET | `/api/v1/deployments` | covered: existing suite |
| GET | `/api/v1/deployments/workloads` | backend not implemented |
| POST | `/api/v1/deployments/{id}/rollback` | covered: contract-gap-fill |
| GET | `/api/v1/deployments/{id}` | covered: existing suite |
| POST | `/api/v1/apps` | backend not implemented |
| GET | `/api/v1/apps` | backend not implemented |
| GET | `/api/v1/apps/{appId}` | backend not implemented |
| PATCH | `/api/v1/apps/{appId}` | backend not implemented |
| DELETE | `/api/v1/apps/{appId}` | backend not implemented |
| GET | `/api/v1/apps/{appId}/overview` | backend not implemented |
| GET | `/api/v1/apps/{appId}/activity` | backend not implemented |
| GET | `/api/v1/apps/{appId}/configuration` | backend not implemented |
| GET | `/api/v1/apps/{appId}/storage` | backend not implemented |
| GET | `/api/v1/apps/{appId}/environments` | backend not implemented |
| POST | `/api/v1/apps/{appId}/environments` | backend not implemented |
| POST | `/api/v1/apps/{appId}/builds` | backend not implemented |
| GET | `/api/v1/apps/{appId}/builds` | backend not implemented |
| GET | `/api/v1/builds/{buildId}` | backend not implemented |
| GET | `/api/v1/builds/{buildId}/logs` | backend not implemented |
| POST | `/api/v1/builds/{buildId}/cancel` | backend not implemented |
| POST | `/api/v1/builds/{buildId}/retry` | backend not implemented |
| GET | `/api/v1/builds/{buildId}/artifacts` | backend not implemented |
| POST | `/api/v1/apps/{appId}/deployments` | backend not implemented |
| GET | `/api/v1/apps/{appId}/deployments` | backend not implemented |
| GET | `/api/v1/deployments/{id}/status` | backend not implemented |
| GET | `/api/v1/deployments/{id}/logs` | backend not implemented |
| GET | `/api/v1/deployments/{id}/events` | backend not implemented |
| GET | `/api/v1/deployments/{id}/diff` | backend not implemented |
| POST | `/api/v1/deployments/{id}/cancel` | backend not implemented |
| POST | `/api/v1/compose/projects` | backend not implemented |
| GET | `/api/v1/compose/projects` | backend not implemented |
| GET | `/api/v1/compose/projects/{projectId}` | backend not implemented |
| POST | `/api/v1/compose/projects/{projectId}/deploy` | backend not implemented |
| POST | `/api/v1/compose/projects/{projectId}/up` | backend not implemented |
| POST | `/api/v1/compose/projects/{projectId}/down` | backend not implemented |
| POST | `/api/v1/compose/projects/{projectId}/restart` | backend not implemented |
| POST | `/api/v1/compose/projects/{projectId}/validate` | backend not implemented |
| GET | `/api/v1/compose/projects/{projectId}/services` | backend not implemented |
| GET | `/api/v1/compose/projects/{projectId}/logs` | backend not implemented |
| GET | `/api/v1/compose/projects/{projectId}/config` | backend not implemented |

### deployment-strategies

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/deployment-strategies/plans` | covered: existing suite |
| POST | `/api/v1/deployment-strategies/plans` | covered: existing suite |
| POST | `/api/v1/deployment-strategies/rollouts` | covered: existing suite |
| GET | `/api/v1/deployment-strategies/catalog` | covered: contract-gap-fill |
| GET | `/api/v1/deployment-strategies/rollouts/{id}` | covered: existing suite |

### disaster-recovery

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/dr/plans` | covered: existing suite |
| GET | `/api/v1/dr/plans` | covered: existing suite |
| GET | `/api/v1/dr/plans/{plan}` | covered: existing suite |
| POST | `/api/v1/dr/plans/{plan}:checkReadiness` | covered: existing suite |
| GET | `/api/v1/dr/plans/{plan}/rpo` | covered: existing suite |
| POST | `/api/v1/dr/incidents:declare` | covered: existing suite |
| POST | `/api/v1/dr/incidents/{incident}:approve` | covered: contract-gap-fill |
| POST | `/api/v1/dr/failovers` | covered: existing suite |
| GET | `/api/v1/dr/failovers/{op}` | covered: existing suite |
| POST | `/api/v1/dr/failovers/{op}:approve` | covered: existing suite |
| POST | `/api/v1/dr/failbacks` | covered: existing suite |
| POST | `/api/v1/dr/datasets/{dataset}:fence` | covered: existing suite |
| GET | `/api/v1/dr/datasets/{dataset}/epoch` | covered: existing suite |
| POST | `/api/v1/dr/drills` | covered: existing suite |
| GET | `/api/v1/dr/drills/{run}` | covered: existing suite |
| GET | `/api/v1/dr/evidence/{run}` | covered: existing suite |
| POST | `/api/v1/dr/restores` | covered: existing suite |
| GET | `/api/v1/dr/restores/{op}` | covered: existing suite |
| POST | `/api/v1/dr/breakglass:activate` | covered: existing suite |
| GET | `/api/v1/dr/failbacks/{op}` | covered: existing suite |
| POST | `/api/v1/dr/failovers/{op}:abort` | covered: existing suite |

### environment-management

| Method | Path | Status |
|---|---|---|
| GET | `/v1/preview-edge-settings` | covered: contract-gap-fill |
| PUT | `/v1/preview-edge-settings` | covered: contract-gap-fill |
| POST | `/api/v1/projects:initialize` | covered: existing suite |
| GET | `/api/v1/projects` | covered: existing suite |
| GET | `/v1/env-classes` | covered: existing suite |
| POST | `/v1/env-classes` | covered: existing suite |
| PATCH | `/v1/env-classes` | covered: existing suite |
| GET | `/v1/env-types` | covered: existing suite |
| POST | `/v1/env-types` | covered: existing suite |
| PATCH | `/v1/env-types` | covered: existing suite |
| POST | `/v1/environments:plan` | covered: existing suite |
| GET | `/v1/environments` | covered: existing suite |
| POST | `/v1/environments` | covered: existing suite |
| GET | `/v1/environments/{env_uid}` | covered: existing suite |
| PATCH | `/v1/environments/{env_uid}` | covered: existing suite |
| GET | `/v1/environments/{env_uid}/audit` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:retire` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:terraform` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:plan-check` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:verify` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:drift` | covered: existing suite |
| POST | `/v1/environments/{env_uid}:render-config` | covered: existing suite |
| POST | `/v1/environments/{env_uid}/promotions` | covered: existing suite |
| POST | `/v1/environments/{env_uid}/access-requests` | covered: existing suite |
| GET | `/v1/environments/{env_uid}/access` | covered: existing suite |
| POST | `/v1/previews` | covered: existing suite |
| POST | `/v1/previews/{id}:extend` | covered: existing suite |
| DELETE | `/v1/previews/{id}` | covered: existing suite |
| GET | `/v1/flows` | covered: existing suite |
| POST | `/v1/flows` | covered: existing suite |
| POST | `/v1/flows/{id}:approve` | covered: existing suite |
| POST | `/v1/flows/{id}:revoke` | covered: existing suite |
| POST | `/v1/promotions/{id}:approve` | covered: existing suite |
| POST | `/v1/promotions/{id}:rollout` | covered: existing suite |
| GET | `/v1/promotions/{id}` | covered: existing suite |
| GET | `/api/v1/apps/{appId}/environments/{environment}/variables` | backend not implemented |
| PUT | `/api/v1/apps/{appId}/environments/{environment}/variables` | backend not implemented |
| DELETE | `/api/v1/apps/{appId}/environments/{environment}/variables/{key}` | backend not implemented |
| POST | `/api/v1/apps/{appId}/environments/{environment}/variables/rotate` | backend not implemented |
| GET | `/api/v1/apps/{appId}/environments/{environment}/config` | backend not implemented |
| PATCH | `/api/v1/apps/{appId}/environments/{environment}/config` | backend not implemented |

### gitops-reconciliation

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/reconciliations` | covered: existing suite |
| POST | `/api/v1/reconciliations` | covered: existing suite |
| GET | `/api/v1/reconciliations/{id}` | covered: existing suite |
| GET | `/api/v1/reconciliations/{id}/diff` | covered: existing suite |
| POST | `/api/v1/webhooks/gitops` | covered: existing suite |
| POST | `/api/v1/gitops/secrets/validate` | covered: existing suite |
| POST | `/api/v1/gitops/fleet/rollout` | covered: existing suite |
| GET | `/api/v1/gitops/secrets/config` | covered: existing suite |
| PUT | `/api/v1/gitops/secrets/config` | covered: existing suite |

### health-checks

| Method | Path | Status |
|---|---|---|
| GET | `/healthz` | covered: existing suite |
| GET | `/readyz` | covered: existing suite |

### identity-integration

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/identity/oidc/authorize` | covered: existing suite |
| GET | `/api/v1/identity/oidc/callback` | covered: existing suite |
| POST | `/api/v1/identity/oidc/callback` | covered: existing suite |
| POST | `/api/v1/identity/sessions:refresh` | covered: existing suite |
| POST | `/api/v1/identity/sessions:logout` | covered: existing suite |
| POST | `/api/v1/identity/oidc/backchannel-logout` | covered: existing suite |
| POST | `/api/v1/identity/ssf/events` | covered: existing suite |
| POST | `/api/v1/identity/scim/v2/Users` | covered: existing suite |
| POST | `/api/v1/identity/scim/v2/Groups` | covered: existing suite |
| POST | `/api/v1/identity/reconcile:trigger` | covered: existing suite |
| POST | `/api/v1/identity/group-mappings` | covered: existing suite |
| POST | `/api/v1/identity/group-mappings:approve` | covered: existing suite |
| DELETE | `/api/v1/identity/group-mappings/{id}` | covered: existing suite |
| GET | `/api/v1/identity/providers` | covered: existing suite |
| POST | `/api/v1/identity/providers` | covered: existing suite |
| GET | `/api/v1/identity/issuers` | covered: existing suite |
| POST | `/api/v1/identity/issuers` | covered: existing suite |
| GET | `/api/v1/identity/users/{id}` | covered: existing suite |
| PATCH | `/api/v1/identity/users/{id}` | covered: existing suite |
| GET | `/api/v1/identity/sessions` | covered: existing suite |
| GET | `/api/v1/identity/sessions/{sid}` | covered: existing suite |
| DELETE | `/api/v1/identity/sessions/{sid}` | covered: existing suite |
| GET | `/api/v1/identity/scim/v2/Users/{id}` | covered: existing suite |
| PATCH | `/api/v1/identity/scim/v2/Groups/{id}` | covered: contract-gap-fill |
| POST | `/api/v1/identity/ci-trust` | covered: existing suite |
| GET | `/api/v1/identity/ci-trust/{id}` | covered: existing suite |
| DELETE | `/api/v1/identity/ci-trust/{id}` | covered: existing suite |
| POST | `/api/v1/identity/tokens:exchange` | covered: existing suite |
| POST | `/api/v1/identity/break-glass:activate` | covered: existing suite |
| POST | `/api/v1/identity/users:approve` | covered: existing suite |
| POST | `/api/v1/identity/mfa:step-up` | covered: existing suite |
| POST | `/api/v1/identity/workload-identities` | covered: existing suite |
| GET | `/api/v1/identity/audit-logs` | covered: existing suite |

### image-security

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/image-security/scans:assess` | covered: existing suite |
| POST | `/api/v1/image-security/waivers` | covered: existing suite |
| GET | `/api/v1/image-security/inventory` | covered: existing suite |
| POST | `/api/v1/image-security/inventory` | covered: existing suite |
| GET | `/api/v1/image-security/inventory:by-digest` | covered: existing suite |
| POST | `/api/v1/image-security/scans:self-hosted` | covered: existing suite |
| POST | `/api/v1/image-security/scans:cloud-gcp` | covered: existing suite |
| GET | `/api/v1/image-security/backends` | covered: existing suite |
| GET | `/api/v1/image-security/vex` | covered: existing suite |
| POST | `/api/v1/image-security/vex` | covered: existing suite |
| POST | `/api/v1/image-security/quarantine` | covered: existing suite |
| POST | `/api/v1/image-security/rescans:trigger` | covered: existing suite |
| POST | `/api/v1/registries` | backend not implemented |
| GET | `/api/v1/registries` | backend not implemented |
| GET | `/api/v1/registries/{registryId}` | backend not implemented |
| PATCH | `/api/v1/registries/{registryId}` | backend not implemented |
| DELETE | `/api/v1/registries/{registryId}` | backend not implemented |
| POST | `/api/v1/registries/{registryId}/test` | backend not implemented |
| GET | `/api/v1/images` | backend not implemented |
| GET | `/api/v1/images/{imageId}` | backend not implemented |

### incident-management

| Method | Path | Status |
|---|---|---|
| POST | `/webhooks/alertmanager/v1` | covered: incident-management |
| GET | `/api/v1/incidents` | covered: incident-management |
| POST | `/api/v1/incidents:acknowledge` | covered: incident-management |
| POST | `/api/v1/incidents:resolve` | covered: incident-management |
| GET | `/api/v1/apps/{appId}/incidents` | backend not implemented |

### infrastructure-as-code

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/iac/regions` | backend not implemented |
| POST | `/api/v1/cloud-connections` | backend not implemented |
| GET | `/api/v1/cloud-connections` | backend not implemented |
| GET | `/api/v1/cloud-connections/{connectionId}` | backend not implemented |
| PATCH | `/api/v1/cloud-connections/{connectionId}` | backend not implemented |
| DELETE | `/api/v1/cloud-connections/{connectionId}` | backend not implemented |
| POST | `/api/v1/cloud-connections/{connectionId}/validate` | backend not implemented |
| GET | `/api/v1/cloud-connections/{connectionId}/identity` | backend not implemented |
| GET | `/api/v1/cloud-connections/{connectionId}/regions` | backend not implemented |
| GET | `/api/v1/cloud-connections/{connectionId}/quotas` | backend not implemented |
| GET | `/api/v1/cloud-connections/{connectionId}/services` | backend not implemented |
| GET | `/api/v1/infrastructure-templates` | backend not implemented |
| POST | `/api/v1/infrastructure-templates` | backend not implemented |
| GET | `/api/v1/infrastructure-templates/{templateId}` | backend not implemented |
| PATCH | `/api/v1/infrastructure-templates/{templateId}` | backend not implemented |
| GET | `/api/v1/infrastructure-templates/{templateId}/versions` | backend not implemented |
| GET | `/api/v1/infrastructure-templates/{templateId}/schema` | backend not implemented |
| POST | `/api/v1/infrastructure-templates/{templateId}/validate` | backend not implemented |
| GET | `/api/v1/terraform-modules` | backend not implemented |
| GET | `/api/v1/terraform-modules/{moduleId}` | backend not implemented |
| GET | `/api/v1/terraform-modules/{moduleId}/versions` | backend not implemented |
| POST | `/api/v1/infrastructure-projects` | backend not implemented |
| GET | `/api/v1/infrastructure-projects` | backend not implemented |
| GET | `/api/v1/infrastructure-projects/{projectId}` | backend not implemented |
| PATCH | `/api/v1/infrastructure-projects/{projectId}` | backend not implemented |
| DELETE | `/api/v1/infrastructure-projects/{projectId}` | backend not implemented |
| GET | `/api/v1/infrastructure-projects/{projectId}/environments` | backend not implemented |
| POST | `/api/v1/infrastructure-projects/{projectId}/environments` | backend not implemented |
| GET | `/api/v1/infrastructure-projects/{projectId}/resources` | backend not implemented |
| GET | `/api/v1/infrastructure-projects/{projectId}/outputs` | backend not implemented |
| GET | `/api/v1/infrastructure-projects/{projectId}/history` | backend not implemented |
| POST | `/api/v1/terraform/workspaces` | backend not implemented |
| GET | `/api/v1/terraform/workspaces` | backend not implemented |
| GET | `/api/v1/terraform/workspaces/{workspaceId}` | backend not implemented |
| PATCH | `/api/v1/terraform/workspaces/{workspaceId}` | backend not implemented |
| DELETE | `/api/v1/terraform/workspaces/{workspaceId}` | backend not implemented |
| GET | `/api/v1/terraform/workspaces/{workspaceId}/variables` | backend not implemented |
| PUT | `/api/v1/terraform/workspaces/{workspaceId}/variables` | backend not implemented |
| DELETE | `/api/v1/terraform/workspaces/{workspaceId}/variables/{key}` | backend not implemented |
| GET | `/api/v1/terraform/workspaces/{workspaceId}/state` | backend not implemented |
| GET | `/api/v1/terraform/workspaces/{workspaceId}/state/versions` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/refresh` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/init` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/validate` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/drift-detection` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/plan` | backend not implemented |
| POST | `/api/v1/terraform/workspaces/{workspaceId}/destroy-plan` | backend not implemented |
| GET | `/api/v1/terraform/plans/{planId}` | backend not implemented |
| GET | `/api/v1/terraform/plans/{planId}/changes` | backend not implemented |
| POST | `/api/v1/terraform/plans/{planId}/approve` | backend not implemented |
| POST | `/api/v1/terraform/plans/{planId}/reject` | backend not implemented |
| POST | `/api/v1/terraform/plans/{planId}/apply` | backend not implemented |
| POST | `/api/v1/terraform/plans/{planId}/destroy-apply` | backend not implemented |
| GET | `/api/v1/terraform/runs/{runId}` | backend not implemented |
| GET | `/api/v1/terraform/runs/{runId}/logs` | backend not implemented |
| GET | `/api/v1/terraform/runs/{runId}/events` | backend not implemented |
| POST | `/api/v1/terraform/runs/{runId}/cancel` | backend not implemented |
| POST | `/api/v1/terraform/runs/{runId}/retry` | backend not implemented |
| GET | `/api/v1/terraform/drift-reports` | backend not implemented |
| GET | `/api/v1/terraform/drift-reports/{reportId}` | backend not implemented |
| POST | `/api/v1/terraform/drift-reports/{reportId}/reconcile` | backend not implemented |
| GET | `/api/v1/apps/{appId}/infrastructure-targets` | backend not implemented |
| POST | `/api/v1/apps/{appId}/infrastructure-targets` | backend not implemented |
| GET | `/api/v1/apps/{appId}/infrastructure-targets/{targetId}` | backend not implemented |
| DELETE | `/api/v1/apps/{appId}/infrastructure-targets/{targetId}` | backend not implemented |

### kubernetes-workload-provisioning

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/workloads` | covered: existing suite |
| POST | `/api/v1/workloads` | covered: existing suite |
| GET | `/api/v1/workloads/{id}` | covered: existing suite |
| GET | `/api/v1/workloads/timeline` | covered: existing suite |
| POST | `/api/v1/workloads/timeline` | covered: existing suite |
| GET | `/api/v1/cluster/overview` | covered: cluster-management |
| GET | `/api/v1/cluster/nodes` | covered: cluster-management |
| GET | `/api/v1/cluster/namespaces` | covered: cluster-management |
| POST | `/api/v1/cluster/namespaces` | covered: cluster-management |
| GET | `/api/v1/cluster/network/services` | covered: cluster-management |
| GET | `/api/v1/cluster/network/ingresses` | covered: cluster-management |
| GET | `/api/v1/cluster/network/policies` | covered: cluster-management |
| GET | `/api/v1/cluster/volumes/claims` | covered: cluster-management |
| POST | `/api/v1/cluster/volumes/claims` | covered: cluster-management |
| GET | `/api/v1/cluster/volumes/persistent-volumes` | covered: cluster-management |
| GET | `/api/v1/cluster/volumes/storage-classes` | covered: cluster-management |
| GET | `/api/v1/cluster/workloads` | covered: cluster-management |
| GET | `/api/v1/cluster/pods` | covered: cluster-management |
| GET | `/api/v1/cluster/autoscalers` | covered: cluster-management |
| GET | `/api/v1/cluster/events` | covered: cluster-management |
| GET | `/api/v1/cluster/apps/footprint` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}` | covered: cluster-management |
| PATCH | `/api/v1/clusters/{clusterId}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}` | covered: existing suite |
| POST | `/api/v1/clusters/{clusterId}/connect` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/health` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/version` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/capabilities` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/events` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/nodes` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/namespaces` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/namespaces` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/refresh` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/nodes/{nodeName}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/pods` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/metrics` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/events` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/cordon` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/uncordon` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/nodes/{nodeName}/drain` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/namespaces/{namespace}` | covered: cluster-management |
| PATCH | `/api/v1/clusters/{clusterId}/namespaces/{namespace}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}/namespaces/{namespace}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/namespaces/{namespace}/quotas` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/namespaces/{namespace}/limits` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/namespaces/{namespace}/events` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/workloads` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/workloads` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}` | covered: cluster-management |
| PATCH | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}/scale` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}/restart` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}/history` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}/status` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/workloads/{kind}/{namespace}/{name}/rollback` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/containers` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/logs` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/events` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/metrics` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/delete` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/exec` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/services` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/services` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/services/{namespace}/{name}` | covered: cluster-management |
| PATCH | `/api/v1/clusters/{clusterId}/services/{namespace}/{name}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}/services/{namespace}/{name}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/ingresses` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/ingresses/{namespace}/{name}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/network-policies` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/endpoints` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/storage/classes` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/storage/persistent-volumes` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/storage/persistent-volume-claims` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/storage/persistent-volume-claims` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/storage/persistent-volume-claims/{namespace}/{name}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}/storage/persistent-volume-claims/{namespace}/{name}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/config-maps` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/config-maps` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/config-maps/{namespace}/{name}` | covered: cluster-management |
| PATCH | `/api/v1/clusters/{clusterId}/config-maps/{namespace}/{name}` | covered: cluster-management |
| DELETE | `/api/v1/clusters/{clusterId}/config-maps/{namespace}/{name}` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/secrets` | covered: cluster-management |
| POST | `/api/v1/clusters/{clusterId}/secrets` | covered: cluster-management |
| GET | `/api/v1/clusters/{clusterId}/secrets/{namespace}/{name}` | covered: cluster-management |
| POST | `/api/v1/docker/hosts` | backend not implemented |
| GET | `/api/v1/docker/hosts` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}` | backend not implemented |
| PATCH | `/api/v1/docker/hosts/{hostId}` | backend not implemented |
| DELETE | `/api/v1/docker/hosts/{hostId}` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/connect` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/info` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/version` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/stats` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/events` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers/{containerId}` | backend not implemented |
| DELETE | `/api/v1/docker/hosts/{hostId}/containers/{containerId}` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/start` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/stop` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/restart` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/kill` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/rename` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/logs` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/stats` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/top` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/containers/{containerId}/inspect` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/networks` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/networks` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/networks/{networkId}` | backend not implemented |
| DELETE | `/api/v1/docker/hosts/{hostId}/networks/{networkId}` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/networks/{networkId}/connect` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/networks/{networkId}/disconnect` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/volumes` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/volumes` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/volumes/{volumeId}` | backend not implemented |
| DELETE | `/api/v1/docker/hosts/{hostId}/volumes/{volumeId}` | backend not implemented |
| GET | `/api/v1/docker/hosts/{hostId}/images` | backend not implemented |
| POST | `/api/v1/docker/hosts/{hostId}/images/pull` | backend not implemented |
| DELETE | `/api/v1/docker/hosts/{hostId}/images/{imageId}` | backend not implemented |

### platform-audit-trail

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/audit/events` | covered: platform-audit-trail |

### platform-regime

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/regimes` | covered: existing suite |
| GET | `/api/v1/regimes/active` | covered: existing suite |

### policy-as-code

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/policies` | covered: existing suite |
| POST | `/api/v1/policies` | covered: existing suite |
| GET | `/api/v1/policies/{id}` | covered: existing suite |
| PATCH | `/api/v1/policies/{id}` | covered: existing suite |
| POST | `/api/v1/policies/{id}/lifecycle` | covered: existing suite |
| POST | `/api/v1/policies/{id}/exceptions` | covered: existing suite |
| GET | `/api/v1/policies/{id}/violations` | covered: existing suite |
| POST | `/api/v1/policies/{id}/violations/{violationId}/resolve` | covered: existing suite |
| POST | `/api/v1/policies/admission/evaluate` | covered: existing suite |
| POST | `/api/v1/policies/audit-scan` | covered: existing suite |
| POST | `/api/v1/policies/exceptions/reconcile` | covered: existing suite |
| POST | `/api/v1/terraform/plans/{planId}/policy-check` | backend not implemented |

### role-based-access-control

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/auth/token` | covered: existing suite |
| GET | `/api/v1/auth/me` | covered: centralized-observability |
| POST | `/api/v1/auth/revoke` | covered: existing suite |
| POST | `/api/v1/auth/evaluate` | covered: existing suite |
| POST | `/api/v1/rbac/sidecar/evaluate` | covered: existing suite |
| POST | `/api/v1/rbac/least-privilege/analyze` | covered: existing suite |
| POST | `/api/v1/rbac/least-privilege/prune` | covered: existing suite |
| POST | `/api/v1/rbac/ebpf/enforce` | covered: existing suite |
| POST | `/api/v1/rbac/leases/evaluate` | covered: existing suite |
| POST | `/api/v1/rbac/jobs/evaluate-drift` | covered: existing suite |
| GET | `/api/v1/rbac/sessions/stream` | covered: existing suite |
| POST | `/api/v1/rbac/authorize` | covered: existing suite |
| POST | `/api/v1/rbac/roles/validate-hierarchy` | covered: existing suite |
| POST | `/api/v1/auth/jit/grants` | covered: contract-gap-fill |
| GET | `/api/v1/auth/jit/grants` | covered: contract-gap-fill |
| POST | `/api/v1/auth/jit/grants/{id}/revoke` | covered: contract-gap-fill |
| GET | `/api/v1/auth/bindings` | covered: existing suite |
| POST | `/api/v1/auth/bindings` | covered: existing suite |
| DELETE | `/api/v1/auth/bindings` | covered: existing suite |
| POST | `/api/v1/auth/bindings/claim` | covered: existing suite |
| GET | `/api/v1/auth/bindings/{subjectId}` | covered: existing suite |

### secrets-management

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/secrets` | covered: secrets-management |
| POST | `/api/v1/secrets` | covered: platform-audit-trail, source-control-integration, secrets-management |
| POST | `/api/v1/secrets:put-version` | covered: secrets-management |
| POST | `/api/v1/secrets:revoke` | covered: source-control-integration, secrets-management |
| POST | `/api/v1/secrets/tenant-key` | covered: platform-audit-trail, secrets-management |
| POST | `/api/v1/secrets/database-roles` | covered: existing suite |
| GET | `/api/v1/secrets/leases` | covered: existing suite |
| POST | `/api/v1/secrets/leases` | covered: existing suite |
| POST | `/api/v1/secrets/leases:renew` | covered: existing suite |
| POST | `/api/v1/secrets/leases:retrieve` | covered: existing suite |
| POST | `/api/v1/secrets/leases:revoke` | covered: existing suite |

### self-service-provisioning

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/clusters` | covered: existing suite |
| GET | `/api/v1/clusters` | covered: existing suite |
| PUT | `/api/v1/clusters/gcp-connection` | covered: contract-gap-fill |
| GET | `/api/v1/clusters/gcp-connection` | covered: contract-gap-fill |
| GET | `/api/v1/clusters/{id}` | covered: cluster-management |
| POST | `/api/v1/clusters/posture` | covered: existing suite |
| GET | `/api/v1/clusters/posture` | covered: existing suite |
| POST | `/api/v1/cloud-resources` | backend not implemented |
| GET | `/api/v1/cloud-resources` | backend not implemented |
| GET | `/api/v1/cloud-resources/{id}` | backend not implemented |
| DELETE | `/api/v1/cloud-resources/{id}` | backend not implemented |
| POST | `/api/v1/cloud-resources/reconcile` | backend not implemented |
| GET | `/api/v1/cloud-resources/{resourceId}/relationships` | backend not implemented |
| GET | `/api/v1/cloud-resources/{resourceId}/history` | backend not implemented |
| GET | `/api/v1/cloud-resources/{resourceId}/tags` | backend not implemented |
| GET | `/api/v1/cloud-resources/{resourceId}/metrics` | backend not implemented |
| GET | `/api/v1/cloud-resources/{resourceId}/terraform` | backend not implemented |
| POST | `/api/v1/cloud-resources/{resourceId}/refresh` | backend not implemented |
| GET | `/api/v1/cloud-operations/{operationId}` | backend not implemented |
| GET | `/api/v1/cloud/aws/accounts` | backend not implemented |
| GET | `/api/v1/cloud/aws/regions` | backend not implemented |
| GET | `/api/v1/cloud/aws/ec2/instances` | backend not implemented |
| GET | `/api/v1/cloud/aws/ecs/clusters` | backend not implemented |
| GET | `/api/v1/cloud/aws/eks/clusters` | backend not implemented |
| GET | `/api/v1/cloud/aws/rds/instances` | backend not implemented |
| GET | `/api/v1/cloud/aws/s3/buckets` | backend not implemented |
| GET | `/api/v1/cloud/aws/ecr/repositories` | backend not implemented |
| GET | `/api/v1/cloud/aws/vpcs` | backend not implemented |
| GET | `/api/v1/cloud/aws/load-balancers` | backend not implemented |
| GET | `/api/v1/cloud/aws/ec2/instances/{instanceId}` | backend not implemented |
| GET | `/api/v1/cloud/aws/ecs/clusters/{clusterId}/services` | backend not implemented |
| POST | `/api/v1/cloud/aws/ec2/instances/{instanceId}/start` | backend not implemented |
| POST | `/api/v1/cloud/aws/ec2/instances/{instanceId}/stop` | backend not implemented |
| GET | `/api/v1/cloud/gcp/projects` | backend not implemented |
| GET | `/api/v1/cloud/gcp/regions` | backend not implemented |
| GET | `/api/v1/cloud/gcp/compute/instances` | backend not implemented |
| GET | `/api/v1/cloud/gcp/gke/clusters` | backend not implemented |
| GET | `/api/v1/cloud/gcp/cloud-run/services` | backend not implemented |
| GET | `/api/v1/cloud/gcp/cloud-sql/instances` | backend not implemented |
| GET | `/api/v1/cloud/gcp/storage/buckets` | backend not implemented |
| GET | `/api/v1/cloud/gcp/artifact-registry/repositories` | backend not implemented |
| GET | `/api/v1/cloud/gcp/networks` | backend not implemented |
| GET | `/api/v1/cloud/gcp/load-balancers` | backend not implemented |
| GET | `/api/v1/cloud/gcp/compute/instances/{instanceId}` | backend not implemented |
| POST | `/api/v1/cloud/gcp/compute/instances/{instanceId}/start` | backend not implemented |
| POST | `/api/v1/cloud/gcp/compute/instances/{instanceId}/stop` | backend not implemented |
| POST | `/api/v1/clusters/register-from-infrastructure` | backend not implemented |
| GET | `/api/v1/clusters/{clusterId}/infrastructure` | backend not implemented |
| POST | `/api/v1/clusters/{clusterId}/reconnect` | backend not implemented |
| GET | `/api/v1/clusters/{clusterId}/connection-status` | backend not implemented |

### service-catalog

| Method | Path | Status |
|---|---|---|
| POST | `/api/v1/services` | covered: existing suite |
| GET | `/api/v1/apps/{appId}/domains` | backend not implemented |
| POST | `/api/v1/apps/{appId}/domains` | backend not implemented |
| PATCH | `/api/v1/apps/{appId}/domains/{domainId}` | backend not implemented |
| DELETE | `/api/v1/apps/{appId}/domains/{domainId}` | backend not implemented |
| POST | `/api/v1/apps/{appId}/domains/{domainId}/verify` | backend not implemented |
| POST | `/api/v1/apps/{appId}/domains/{domainId}/ssl/issue` | backend not implemented |
| GET | `/api/v1/apps/{appId}/domains/{domainId}/ssl` | backend not implemented |
| POST | `/api/v1/apps/{appId}/domains/{domainId}/ssl/renew` | backend not implemented |

### service-templates

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/service-templates` | covered: service-templates |
| POST | `/api/v1/service-templates` | covered: service-templates |
| GET | `/api/v1/service-templates/{id}` | covered: service-templates |
| POST | `/api/v1/service-templates/{id}:lifecycle` | covered: service-templates |
| POST | `/api/v1/service-templates/{id}:instantiate` | covered: service-templates |
| GET | `/api/v1/service-templates/instantiations/{id}` | covered: service-templates |
| POST | `/api/v1/service-templates/instantiations/{id}:workload-status` | covered: service-templates |
| GET | `/api/v1/service-templates/lineage` | covered: service-templates |
| POST | `/api/v1/service-templates/{id}:upgrade-fleet` | covered: service-templates |
| GET | `/api/v1/service-templates/upgrades/{id}` | covered: service-templates |
| POST | `/api/v1/service-templates/upgrades/{id}:resolve` | covered: service-templates |

### slo-management

| Method | Path | Status |
|---|---|---|
| GET | `/api/v1/slo-management/slos` | covered: slo-management |
| POST | `/api/v1/slo-management/slos` | covered: slo-management |
| GET | `/api/v1/slo-management/slos/{sloId}` | covered: slo-management |
| POST | `/api/v1/slo-management/slos/{sloId}:lifecycle` | covered: slo-management |
| POST | `/api/v1/slo-management/slos/{sloId}:evaluate` | covered: slo-management |
| GET | `/api/v1/slo-management/slos/{sloId}:crd` | covered: slo-management |
| GET | `/api/v1/slo-management/budget-gate` | covered: slo-management |
| POST | `/api/v1/slo-management/budget-gate:enforce` | covered: slo-management |
| POST | `/api/v1/slo-management/overrides` | covered: slo-management |
| POST | `/api/v1/slo-management/overrides/{overrideId}:revoke` | covered: slo-management |
| GET | `/api/v1/slo-management/scorecards` | covered: slo-management |
| POST | `/api/v1/slo-management/scorecards` | covered: slo-management |

### source-control-integration

| Method | Path | Status |
|---|---|---|
| POST | `/webhooks/github/v1` | covered: source-control-integration |
| GET | `/api/v1/source-control/providers` | covered: source-control-integration |
| POST | `/api/v1/source-control/detect` | covered: source-control-integration |
| POST | `/api/v1/source-control/github/oauth/exchange` | covered: source-control-integration |
| GET | `/api/v1/source-control/connections` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections` | covered: source-control-integration |
| GET | `/api/v1/source-control/connections/{id}` | covered: source-control-integration |
| PATCH | `/api/v1/source-control/connections/{id}` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections/{id}/verify` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections/{id}/suspend` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections/{id}/resume` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections/{id}/revoke` | covered: source-control-integration |
| GET | `/api/v1/source-control/connections/{id}/orgs` | covered: source-control-integration |
| GET | `/api/v1/source-control/connections/{id}/remote-repositories` | covered: source-control-integration |
| POST | `/api/v1/source-control/connections/{id}/repositories:sync` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}` | covered: source-control-integration |
| DELETE | `/api/v1/source-control/repositories/{id}` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/webhook-secret/rotate` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/branches` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/branches/{branch}` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/branches/{branch}/protection` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits/{sha}` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits/{sha}/files` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/dockerfiles` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/dockerfiles/inspect` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/services` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits/{sha}/diff` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits/{sha}/workflows` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/commits/{sha}/pull-requests` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/compare` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/ci-bindings` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/ci-bindings` | covered: source-control-integration |
| GET | `/api/v1/source-control/ci-bindings/{id}/runs` | covered: source-control-integration |
| POST | `/api/v1/source-control/ci-bindings/{id}/runs` | covered: source-control-integration |
| GET | `/api/v1/source-control/ci-runs/{id}` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflows` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/workflows/{workflowId}/dispatch` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflow-runs` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/jobs` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/logs` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/artifacts` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/rerun` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/rerun-failed` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/build-workflow/proposal` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/workflow-runs/{runId}/cancel` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/clone` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/fetch` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/checkout` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/pull` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/commit` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/push` | covered: source-control-integration |
| POST | `/api/v1/source-control/repositories/{id}/local/compare` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/local/status` | covered: source-control-integration |
| GET | `/api/v1/source-control/repositories/{id}/local/jobs` | covered: source-control-integration |
| GET | `/api/v1/source-control/local/jobs/{jobId}` | covered: source-control-integration |
| GET | `/api/v1/source-control/webhooks/dead-letter` | covered: source-control-integration |
| POST | `/api/v1/source-control/webhooks/dead-letter/{id}/replay` | covered: source-control-integration |
