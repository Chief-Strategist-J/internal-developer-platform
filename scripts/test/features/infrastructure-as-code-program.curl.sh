#!/usr/bin/env bash
# Every operation of src/api/contracts/openapi/infrastructure-as-code/v1/openapi.yaml with one exact status each
# and a create -> read -> update -> delete chain in a fresh per-run tenant.
# Assumes the default config (no iac.runner.url): plan and action runs are queued with an empty plan.
# Deletes are soft; environments, templates, plans and runs have no delete operation and stay in the run's tenant.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init infrastructure-as-code-program
# A requester cannot approve their own plan.
mint approver "approver-${FEATURE}" '"PlatformAdmin","Admin"'

CC=/api/v1/cloud-connections
IT=/api/v1/infrastructure-templates
TM=/api/v1/terraform-modules
IP=/api/v1/infrastructure-projects
WS=/api/v1/terraform/workspaces
PL=/api/v1/terraform/plans
RN=/api/v1/terraform/runs
DR=/api/v1/terraform/drift-reports
REGION="${IAC_REGION:-us-central1}"

# has <array path> <key> <value> <label>: the array holds an element with key == value.
has() { expect "$1 | any(.$2 == \"$3\")" "$4"; }

echo "== guards"
unauth GET "${CC}"
forbidden POST "${IP}" "{\"name\":\"Payments\",\"slug\":\"nope-${RUN}\",\"ownerTeam\":\"team-pay\"}"

echo "== regions, cloud connection"
call 200 GET /api/v1/iac/regions
expect '.data.regions | length >= 1' "regions listed"
call 400 POST "${CC}" '{"provider":"GCP"}'
expect_problem
call 201 POST "${CC}" "{\"name\":\"gcp-conn-${RUN}\",\"provider\":\"GCP\",\"authType\":\"WORKLOAD_IDENTITY_FEDERATION\",\"projectId\":\"acme-orders-staging\",\"serviceAccount\":\"terraform@acme-orders-staging.iam.gserviceaccount.com\",\"credentialReference\":\"projects/1/locations/global/workloadIdentityPools/idp/providers/idp\",\"defaultRegion\":\"${REGION}\",\"allowedRegions\":[\"${REGION}\"]}"
expect '.data.status == "PENDING_VALIDATION"' "new connection is pending"
CONN_ID="$(field '.data.connectionId')"
call 200 GET "${CC}"
has .data.items connectionId "${CONN_ID}" "connection listed"
call 200 GET "${CC}/${CONN_ID}"
expect ".data.connectionId == \"${CONN_ID}\"" "connection read"
CONN_ETAG="$(hdr ETag)"
call 200 PATCH "${CC}/${CONN_ID}" "{\"name\":\"gcp-conn-upd-${RUN}\"}" "${CONN_ETAG}"
expect ".data.name == \"gcp-conn-upd-${RUN}\"" "connection renamed"
CONN_ETAG="$(hdr ETag)"
# The verifier calls environment_management.resource_manager_base_url without credentials, so it can only fail closed.
call 503 POST "${CC}/${CONN_ID}/validate"
expect_problem
call 200 GET "${CC}/${CONN_ID}/identity"
expect ".data.connectionId == \"${CONN_ID}\" and .data.verified == false" "identity is unverified"
call 200 GET "${CC}/${CONN_ID}/regions"
has .data region "${REGION}" "allowed region listed"
call 503 GET "${CC}/${CONN_ID}/quotas"
expect_problem
call 503 GET "${CC}/${CONN_ID}/services"
expect_problem

echo "== terraform modules (no API creates modules, so a fresh tenant has none)"
call 200 GET "${TM}"
expect '.data.items | type == "array"' "modules listed"
call 404 GET "${TM}/mod_missing_${RUN}"
expect_problem
call 404 GET "${TM}/mod_missing_${RUN}/versions"
expect_problem

echo "== infrastructure templates"
call 201 POST "${IT}" "{\"name\":\"gke-tpl-${RUN}\",\"displayName\":\"GKE Base\",\"description\":\"Standard GKE cluster\",\"provider\":\"GCP\",\"kind\":\"GCP_GKE\",\"moduleId\":\"mod_gke_${RUN}\",\"moduleVersion\":\"1.0.0\",\"labels\":[\"gke\"]}"
expect '.data.status == "ACTIVE"' "template active"
TPL_ID="$(field '.data.templateId')"
call 200 GET "${IT}"
has .data.items templateId "${TPL_ID}" "template listed"
call 200 GET "${IT}/${TPL_ID}"
expect ".data.templateId == \"${TPL_ID}\"" "template read"
TPL_ETAG="$(hdr ETag)"
call 200 PATCH "${IT}/${TPL_ID}" '{"displayName":"GKE Base v2"}' "${TPL_ETAG}"
expect '.data.displayName == "GKE Base v2"' "template updated"
call 200 GET "${IT}/${TPL_ID}/versions"
has .data version 1.0.0 "template version listed"
call 200 GET "${IT}/${TPL_ID}/schema?version=1.0.0"
expect ".data.templateId == \"${TPL_ID}\" and .data.version == \"1.0.0\"" "template schema"
call 200 POST "${IT}/${TPL_ID}/validate" '{"version":"1.0.0","variables":{"cluster_name":"orders-staging"}}'
expect '.data.valid == true' "inputs valid"

echo "== projects and environments"
PROJ_BODY="{\"name\":\"Orders Platform\",\"slug\":\"orders-${RUN}\",\"description\":\"Orders infrastructure\",\"ownerTeam\":\"team-orders\",\"costCenter\":\"cc-101\",\"labels\":[\"tier1\"]}"
call 201 POST "${IP}" "${PROJ_BODY}"
expect ".data.slug == \"orders-${RUN}\"" "project created"
PROJ_ID="$(field '.data.projectId')"
call 409 POST "${IP}" "${PROJ_BODY}"
expect_problem
call 200 GET "${IP}?status=ACTIVE"
has .data.items projectId "${PROJ_ID}" "project listed"
call 200 GET "${IP}/${PROJ_ID}"
expect ".data.projectId == \"${PROJ_ID}\"" "project read"
PROJ_ETAG="$(hdr ETag)"
call 200 PATCH "${IP}/${PROJ_ID}" '{"description":"Orders infrastructure, staging"}' "${PROJ_ETAG}"
expect '.data.description == "Orders infrastructure, staging"' "project updated"
PROJ_ETAG="$(hdr ETag)"
call 201 POST "${IP}/${PROJ_ID}/environments" "{\"name\":\"staging\",\"tier\":\"STAGING\",\"connectionId\":\"${CONN_ID}\",\"defaultRegion\":\"${REGION}\",\"approvalsRequired\":false}"
expect ".data.projectId == \"${PROJ_ID}\"" "environment created"
ENV_ID="$(field '.data.environmentId')"
call 200 GET "${IP}/${PROJ_ID}/environments"
has .data.items environmentId "${ENV_ID}" "environment listed"

echo "== workspaces, variables, state"
call 201 POST "${WS}" "{\"projectId\":\"${PROJ_ID}\",\"environmentId\":\"${ENV_ID}\",\"name\":\"ws-orders-${RUN}\",\"templateId\":\"${TPL_ID}\",\"templateVersion\":\"1.0.0\",\"region\":\"${REGION}\",\"labels\":[\"catalog\"]}"
expect '.data.status == "READY"' "workspace ready"
WS_ID="$(field '.data.workspaceId')"
call 200 GET "${WS}?projectId=${PROJ_ID}"
has .data.items workspaceId "${WS_ID}" "workspace listed"
call 200 GET "${WS}/${WS_ID}"
expect ".data.workspaceId == \"${WS_ID}\"" "workspace read"
WS_ETAG="$(hdr ETag)"
call 200 PATCH "${WS}/${WS_ID}" '{"workingDir":"infra/staging","labels":["catalog","orders"]}' "${WS_ETAG}"
expect '.data.workingDir == "infra/staging"' "workspace updated"
WS_ETAG="$(hdr ETag)"
call 200 PUT "${WS}/${WS_ID}/variables" "{\"variables\":[{\"key\":\"env_name\",\"valueType\":\"STRING\",\"sensitive\":false,\"value\":\"staging\"},{\"key\":\"db_password\",\"valueType\":\"STRING\",\"sensitive\":true,\"secretRef\":\"vault://iac/db/password\",\"value\":\"not-echoed-${RUN}\"}]}"
has .data.items key env_name "variables stored"
expect "[.. | strings | select(. == \"not-echoed-${RUN}\")] | length == 0" "sensitive value not echoed on write"
call 200 GET "${WS}/${WS_ID}/variables"
expect '.data | any(.key == "db_password" and .sensitive == true and (has("value") | not))' "sensitive value redacted on read"
call 204 DELETE "${WS}/${WS_ID}/variables/env_name"
call 200 GET "${WS}/${WS_ID}/variables"
expect '.data | any(.key == "env_name") | not' "variable removed"
call 200 GET "${WS}/${WS_ID}/state"
expect ".data.workspaceId == \"${WS_ID}\" and .data.stateVersion == 0" "state metadata"
call 200 GET "${WS}/${WS_ID}/state/versions"
has .data workspaceId "${WS_ID}" "state versions"

echo "== workspace actions"
for act in init:INIT validate:VALIDATE refresh:REFRESH drift-detection:DRIFT_DETECTION; do
  call 202 POST "${WS}/${WS_ID}/${act%%:*}"
  expect ".data.type == \"${act##*:}\" and .data.status == \"QUEUED\"" "${act%%:*} queued"
  RUN_ID="$(field '.data.runId')"
done

echo "== plan, approve, apply"
call 202 POST "${WS}/${WS_ID}/plan" '{"message":"staging rollout"}'
expect '.data.kind == "PLAN" and .data.status == "GENERATED"' "plan generated"
PLAN_ID="$(field '.data.planId')"
call 200 GET "${PL}/${PLAN_ID}"
expect ".data.planId == \"${PLAN_ID}\"" "plan read"
PLAN_ETAG="$(hdr ETag)"
call 200 GET "${PL}/${PLAN_ID}/changes"
expect_page
call 422 POST "${PL}/${PLAN_ID}/approve" '{"comment":"self"}' "${PLAN_ETAG}"
expect_problem
call 200 POST "${PL}/${PLAN_ID}/approve" '{"comment":"reviewed"}' "${PLAN_ETAG}" approver
expect '.data.status == "APPROVED"' "plan approved"
PLAN_ETAG="$(hdr ETag)"
call 503 POST "${PL}/${PLAN_ID}/apply" '{"reason":"staging rollout"}' "${PLAN_ETAG}"
expect_problem

echo "== runs"
call 200 GET "${RN}/${RUN_ID}"
expect ".data.runId == \"${RUN_ID}\"" "run read"
call 200 GET "${RN}/${RUN_ID}/logs"
expect_page
call 200 GET "${RN}/${RUN_ID}/events"
has .data runId "${RUN_ID}" "run events"
call 202 POST "${RN}/${RUN_ID}/cancel"
expect '.data.status == "CANCELLED"' "run cancelled"
call 202 POST "${RN}/${RUN_ID}/retry"
expect ".data.retryOfRunId == \"${RUN_ID}\" and .data.attempt == 2" "run retried"

echo "== reject, destroy"
call 202 POST "${WS}/${WS_ID}/plan"
REJ_ID="$(field '.data.planId')"
REJ_ETAG="$(hdr ETag)"
call 200 POST "${PL}/${REJ_ID}/reject" '{"reason":"change freeze"}' "${REJ_ETAG}"
expect '.data.status == "REJECTED"' "plan rejected"
call 422 POST "${PL}/${REJ_ID}/apply" '{"reason":"rejected"}' "$(hdr ETag)"
expect_problem
call 202 POST "${WS}/${WS_ID}/destroy-plan" '{"message":"tear down rehearsal"}'
expect '.data.kind == "DESTROY_PLAN" and .data.destructive == true' "destroy plan generated"
DES_ID="$(field '.data.planId')"
DES_ETAG="$(hdr ETag)"
call 200 POST "${PL}/${DES_ID}/approve" '{"comment":"rehearsal teardown"}' "${DES_ETAG}" approver
DES_ETAG="$(hdr ETag)"
call 503 POST "${PL}/${DES_ID}/destroy-apply" '{"reason":"rehearsal teardown"}' "${DES_ETAG}"
expect_problem

echo "== project resources, outputs, history"
call 200 GET "${IP}/${PROJ_ID}/resources"
expect_page
call 200 GET "${IP}/${PROJ_ID}/outputs"
expect_page
call 200 GET "${IP}/${PROJ_ID}/history"
has .data runId "${RUN_ID}" "run in history"

echo "== drift reports (only a drift scan writes reports and no runner produces one)"
call 200 GET "${DR}"
expect '.data.items | type == "array"' "drift reports listed"
call 404 GET "${DR}/drf_missing_${RUN}"
expect_problem
call 404 POST "${DR}/drf_missing_${RUN}/reconcile" '{"strategy":"REAPPLY_CONFIGURATION"}'
expect_problem

echo "== app infrastructure targets"
APP_ID="app_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
TG="/api/v1/apps/${APP_ID}/infrastructure-targets"
call 201 POST "${TG}" "{\"environmentId\":\"${ENV_ID}\",\"resourceId\":\"gke-orders-staging\",\"targetType\":\"GKE_CLUSTER\",\"namespace\":\"orders\",\"isDefault\":true}"
expect ".data.appId == \"${APP_ID}\" and .data.provider == \"GCP\"" "target created"
TGT_ID="$(field '.data.targetId')"
call 200 GET "${TG}"
has .data.items targetId "${TGT_ID}" "target listed"
call 200 GET "${TG}/${TGT_ID}"
expect ".data.targetId == \"${TGT_ID}\"" "target read"
TGT_ETAG="$(hdr ETag)"

echo "== delete what this run created"
call 204 DELETE "${TG}/${TGT_ID}" "" "${TGT_ETAG}"
call 404 GET "${TG}/${TGT_ID}"
call 200 DELETE "${WS}/${WS_ID}" "" "${WS_ETAG}"
expect '.data.status == "ARCHIVED"' "workspace archived"
call 200 DELETE "${IP}/${PROJ_ID}" "" "${PROJ_ETAG}"
expect '.data.status == "ARCHIVED"' "project archived"
call 200 DELETE "${CC}/${CONN_ID}" "" "${CONN_ETAG}"
expect '.data.status == "DISCONNECTED"' "connection disconnected"

cc_finish
