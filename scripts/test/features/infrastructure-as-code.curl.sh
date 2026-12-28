#!/usr/bin/env bash
# Infrastructure as code (implemented API): /api/v1/iac/* and the 65-endpoint Terraform / cloud-connection program.
# Contract: src/api/contracts/openapi/v1.yaml and src/api/contracts/openapi/infrastructure-as-code/v1/openapi.yaml.
# Planning and applying need the engine, SCM and state adapters (iac.kill_switch.*); when they are not configured the API
# fails closed and the checks accept 503/424 and print a NOTE.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init infrastructure-as-code
mint admin "admin-${FEATURE}" '"PlatformAdmin","Admin","BudgetApprover"'
cp "${WORK}/admin" "${WORK}/auth"

TENANT_B="acme-iac-other-${RUN}"
ORIG_TENANT="${TENANT_ID}"
TENANT_ID="${TENANT_B}"
mint other_admin "other-admin-${FEATURE}" '"PlatformAdmin","Admin"'
TENANT_ID="${ORIG_TENANT}"

I=/api/v1/iac
MODULE="${IAC_MODULE:-postgres-database}"
MODVER="${IAC_MODULE_VERSION:-1.0.0}"
CLOUD="${IAC_CLOUD:-gcp}"
inputs() { printf '{"size_class":"small","data_class":"confidential","justification":"orders-ledger staging database for release rehearsal %s","schedule":"office-hours","backup_class":"standard"}' "${RUN}"; }
req() { printf '{"cloud":"%s","env":"%s","module":"%s","version":"%s","inputs":%s}' "${CLOUD}" "$1" "${MODULE}" "${MODVER}" "$2"; }

echo "== unauthenticated, forbidden"
for p in modules runs resources cost savings drift settings; do unauth GET "${I}/${p}"; done
unauth POST "${I}/requests:plan" "$(req staging "$(inputs)")"
call 403 POST "${I}/requests" "$(req staging "$(inputs)")" "" developer
call 403 PUT "${I}/settings" '{"budgetUsd":5000,"changeThresholdUsd":500}' '"1"' developer

echo "== catalogue and pricing"
call 200 GET "${I}/modules"
expect '.data | length >= 1' "module catalogue is not empty"
call 200 GET "${I}/modules/${MODULE}/versions/${MODVER}/price"
call 404 GET "${I}/modules/unknown-module-${RUN}/versions/${MODVER}/price"
call 400 GET "${I}/modules/${MODULE}/versions/not-semver/price"

echo "== plan preview and request validation"
call 400 POST "${I}/requests:plan" '{"cloud":"gcp"}'
expect_problem
call 422 POST "${I}/requests:plan" "$(req staging '{"size_class":"gigantic","data_class":"confidential"}')"
expect_problem
call 422 POST "${I}/requests:plan" "$(req staging '{"size_class":"small"}')"
call 422 POST "${I}/requests:plan" "$(req staging "$(inputs)" | sed 's/"module":"[^"]*"/"module":"no-such-module"/')"
call 422 POST "${I}/requests:plan" "$(req staging "$(inputs)" | sed 's/"cloud":"gcp"/"cloud":"azure"/')"
external "IaC engine" "iac.kill_switch.engine / runner not configured" POST "${I}/requests:plan" "200 409 422 424 503" "$(req staging "$(inputs)")"
[[ "${CODE}" != "200" ]] || expect 'has("data")' "plan preview carries data"

echo "== create run, replay, approve, cancel"
external "IaC engine, SCM and state adapters" "iac.kill_switch.* / runner not configured" POST "${I}/requests" "202 409 422 424 503" "$(req staging "$(inputs)")"
RUNID=""
if [[ "${CODE}" == "202" ]]; then
  expect 'has("data")' "run accepted with data"
  RUNID="$(field '.data.runId // .data.id // empty')"
  replay 202 POST "${I}/requests" "$(req staging "$(inputs)")"
fi
call 200 GET "${I}/runs"
if [[ -n "${RUNID}" ]]; then
  call 200 GET "${I}/runs/${RUNID}"
  call 400 POST "${I}/runs/${RUNID}:approve" '{}'
  call "200 409 422" POST "${I}/runs/${RUNID}:approve" "{\"planHash\":\"$(digest "${RUNID}")\"}"
  call "200 409 422" POST "${I}/runs/${RUNID}:cancel" '{"reason":"rehearsal finished"}'
  call 200 GET "${I}/runs/${RUNID}/events"
else
  call 404 GET "${I}/runs/run_missing${RUN}"
  call 404 POST "${I}/runs/run_missing${RUN}:approve" "{\"planHash\":\"$(digest missing)\"}"
  call 404 POST "${I}/runs/run_missing${RUN}:cancel" '{"reason":"cleanup"}'
  call 404 GET "${I}/runs/run_missing${RUN}/events"
fi

echo "== resources"
call 200 GET "${I}/resources"
call 400 GET "${I}/resources?env=moonbase"
call 404 PATCH "${I}/resources/res_missing${RUN}" '{"inputs":{"size_class":"medium"}}' '"1"'
call 428 PATCH "${I}/resources/res_missing${RUN}" '{"inputs":{"size_class":"medium"}}'
call 400 PATCH "${I}/resources/res_missing${RUN}" '{}' '"1"'
call 404 DELETE "${I}/resources/res_missing${RUN}" '{"retentionDecision":"snapshot-then-delete"}' '"1"'

echo "== cost, savings, drift, settings"
call 200 GET "${I}/cost"
call 200 GET "${I}/savings"
call 404 POST "${I}/savings/sav_missing${RUN}:accept"
call 200 GET "${I}/drift"
call 404 POST "${I}/drift/drift_missing${RUN}:resolve" '{"action":"codify"}'
call 400 POST "${I}/drift/drift_missing${RUN}:resolve" '{"action":"ignore"}'
call 200 GET "${I}/settings"
ET="$(hdr ETag)"
call 400 PUT "${I}/settings" '{"budgetUsd":"lots"}' "${ET:-1}"
call 428 PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}'
call 412 PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}' '"999"'
call "200 409" PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}' "${ET:-1}"

echo "== terraform program: regions and cloud connections"
unauth GET "${I}/regions?cloud=gcp"
call 200 GET "${I}/regions?cloud=gcp"
expect_envelope

CC=/api/v1/cloud-connections
unauth GET "${CC}"
call 403 POST "${CC}" "{\"name\":\"aws-${RUN}\",\"provider\":\"AWS\",\"authType\":\"WEB_IDENTITY_FEDERATION\",\"accountId\":\"123456789012\",\"roleArn\":\"arn:aws:iam::123456789012:role/tf-exec\",\"defaultRegion\":\"us-east-1\",\"allowedRegions\":[\"us-east-1\"]}" "" developer
call 400 POST "${CC}" '{"provider":"AWS"}'
expect_problem

AWS_CONN_BODY="{\"name\":\"aws-conn-${RUN}\",\"provider\":\"AWS\",\"authType\":\"WEB_IDENTITY_FEDERATION\",\"accountId\":\"123456789012\",\"roleArn\":\"arn:aws:iam::123456789012:role/tf-exec\",\"defaultRegion\":\"us-east-1\",\"allowedRegions\":[\"us-east-1\",\"us-west-2\"]}"
replay 201 POST "${CC}" "${AWS_CONN_BODY}"
expect_envelope
CONN_ID="$(field '.data.connectionId')"
CONN_ETAG="$(hdr ETag)"
mint conn_approver "conn-approver-${FEATURE}" '"PlatformAdmin","Admin"'
call 200 POST "${CC}/${CONN_ID}/approve" "{\"tenantId\":\"${TENANT_ID}\"}" "${CONN_ETAG}" conn_approver
CONN_ETAG="$(hdr ETag)"

GCP_CONN_BODY="{\"name\":\"gcp-conn-${RUN}\",\"provider\":\"GCP\",\"authType\":\"WORKLOAD_IDENTITY_FEDERATION\",\"projectId\":\"acme-prod-12345\",\"serviceAccount\":\"terraform@acme-prod-12345.iam.gserviceaccount.com\",\"credentialReference\":\"projects/123456789012/locations/global/workloadIdentityPools/curl-pool/providers/curl-provider\",\"defaultRegion\":\"us-central1\",\"allowedRegions\":[\"us-central1\"]}"
call 201 POST "${CC}" "${GCP_CONN_BODY}"
GCP_CONN_ID="$(field '.data.connectionId')"
GCP_ETAG="$(hdr ETag)"

call 200 GET "${CC}?limit=10"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged cloud-connections"
call 400 GET "${CC}?limit=201"
expect_problem
call 200 GET "${CC}/${CONN_ID}"
call 404 GET "${CC}/${CONN_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
call 428 PATCH "${CC}/${CONN_ID}" "{\"name\":\"aws-upd-${RUN}\"}"
call 412 PATCH "${CC}/${CONN_ID}" "{\"name\":\"aws-upd-${RUN}\"}" '"999"'
call 200 PATCH "${CC}/${CONN_ID}" "{\"name\":\"aws-upd-${RUN}\"}" "${CONN_ETAG}"
external "Cloud STS/CRM verifier" "AWS.STSEndpoint / ResourceManagerBaseURL not configured" POST "${CC}/${CONN_ID}/validate" "200 503"
call 200 GET "${CC}/${CONN_ID}/identity"
call 200 GET "${CC}/${CONN_ID}/regions"
expect_page
external "Cloud quotas verifier" "ConnVerifier" GET "${CC}/${CONN_ID}/quotas" "200 503"
external "Cloud services verifier" "ConnVerifier" GET "${CC}/${CONN_ID}/services" "200 503"
call 428 DELETE "${CC}/${GCP_CONN_ID}"
call 412 DELETE "${CC}/${GCP_CONN_ID}" "" '"999"'
call 200 DELETE "${CC}/${GCP_CONN_ID}" "" "${GCP_ETAG}"

echo "== terraform program: modules and infrastructure templates"
TM=/api/v1/terraform-modules
unauth GET "${TM}"
call 200 GET "${TM}"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged terraform-modules"
call 400 GET "${TM}?limit=201"
MOD_ID="$(field '.data.items[0].moduleId // empty')"
if [[ -n "${MOD_ID}" ]]; then
  call 200 GET "${TM}/${MOD_ID}"
  call 200 GET "${TM}/${MOD_ID}/versions"
  expect_page
else
  call 404 GET "${TM}/mod_missing_${RUN}"
  call 404 GET "${TM}/mod_missing_${RUN}/versions"
fi

IT=/api/v1/infrastructure-templates
unauth GET "${IT}"
call 403 POST "${IT}" "{\"name\":\"tpl-${RUN}\",\"displayName\":\"EKS Base\",\"description\":\"Standard EKS\",\"provider\":\"AWS\",\"kind\":\"AWS_EKS\",\"moduleId\":\"mod_eks\",\"moduleVersion\":\"1.0.0\"}" "" developer
TPL_BODY="{\"name\":\"eks-tpl-${RUN}\",\"displayName\":\"EKS Base\",\"description\":\"Standard EKS\",\"provider\":\"AWS\",\"kind\":\"AWS_EKS\",\"moduleId\":\"mod_eks_${RUN}\",\"moduleVersion\":\"1.0.0\",\"labels\":[\"eks\"]}"
replay 201 POST "${IT}" "${TPL_BODY}"
TPL_ID="$(field '.data.templateId')"
TPL_ETAG="$(hdr ETag)"
call 200 GET "${IT}"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged templates"
call 400 GET "${IT}?limit=201"
call 200 GET "${IT}/${TPL_ID}"
call 404 GET "${IT}/${TPL_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
call 428 PATCH "${IT}/${TPL_ID}" '{"displayName":"EKS Base V2"}'
call 412 PATCH "${IT}/${TPL_ID}" '{"displayName":"EKS Base V2"}' '"999"'
call 200 PATCH "${IT}/${TPL_ID}" '{"displayName":"EKS Base V2"}' "${TPL_ETAG}"
call 200 GET "${IT}/${TPL_ID}/versions"
expect_page
call 200 GET "${IT}/${TPL_ID}/schema?version=1.0.0"
call 404 GET "${IT}/${TPL_ID}/schema?version=9.9.9"
call 200 POST "${IT}/${TPL_ID}/validate" '{"version":"1.0.0","variables":{"cluster_name":"core"}}'

echo "== terraform program: projects and environments"
IP=/api/v1/infrastructure-projects
unauth GET "${IP}"
call 403 POST "${IP}" "{\"name\":\"Payments\",\"slug\":\"pay-${RUN}\",\"ownerTeam\":\"team-pay\"}" "" developer
replay 201 POST "${IP}" "{\"name\":\"Payments Core\",\"slug\":\"pay-${RUN}\",\"description\":\"Payments infra\",\"ownerTeam\":\"team-pay\",\"costCenter\":\"cc-101\",\"labels\":[\"tier1\"]}"
PROJ_ID="$(field '.data.projectId')"
PROJ_ETAG="$(hdr ETag)"

call 201 POST "${IP}" "{\"name\":\"Disposable\",\"slug\":\"disp-${RUN}\",\"ownerTeam\":\"team-pay\"}"
PROJ2_ID="$(field '.data.projectId')"
PROJ2_ETAG="$(hdr ETag)"

call 200 GET "${IP}?status=ACTIVE"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged projects"
call 400 GET "${IP}?limit=201"
call 200 GET "${IP}/${PROJ_ID}"
call 404 GET "${IP}/${PROJ_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
call 428 PATCH "${IP}/${PROJ_ID}" '{"description":"Updated"}'
call 412 PATCH "${IP}/${PROJ_ID}" '{"description":"Updated"}' '"999"'
call 200 PATCH "${IP}/${PROJ_ID}" '{"description":"Updated"}' "${PROJ_ETAG}"

call 428 DELETE "${IP}/${PROJ2_ID}"
call 412 DELETE "${IP}/${PROJ2_ID}" "" '"999"'
call 200 DELETE "${IP}/${PROJ2_ID}" "" "${PROJ2_ETAG}"

replay 201 POST "${IP}/${PROJ_ID}/environments" "{\"name\":\"staging\",\"tier\":\"STAGING\",\"connectionId\":\"${CONN_ID}\",\"defaultRegion\":\"us-east-1\",\"approvalsRequired\":false}"
ENV_ID="$(field '.data.environmentId')"
call 200 GET "${IP}/${PROJ_ID}/environments"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged project environments"
call 400 GET "${IP}/${PROJ_ID}/environments?limit=201"
call 200 GET "${IP}/${PROJ_ID}/resources"
expect_page
call 200 GET "${IP}/${PROJ_ID}/outputs"
expect_page
call 200 GET "${IP}/${PROJ_ID}/history"
expect_page

echo "== terraform program: dual-mode workspaces, variables, state, actions"
WS=/api/v1/terraform/workspaces
unauth GET "${WS}"
call 403 POST "${WS}" "{\"projectId\":\"${PROJ_ID}\",\"environmentId\":\"${ENV_ID}\",\"name\":\"ws-dev-${RUN}\",\"templateId\":\"${TPL_ID}\",\"templateVersion\":\"1.0.0\",\"region\":\"us-east-1\"}" "" developer
call 400 POST "${WS}" "{\"projectId\":\"${PROJ_ID}\",\"environmentId\":\"${ENV_ID}\",\"name\":\"ws-bad-${RUN}\",\"region\":\"us-east-1\"}"

replay 201 POST "${WS}" "{\"projectId\":\"${PROJ_ID}\",\"environmentId\":\"${ENV_ID}\",\"name\":\"ws-tpl-${RUN}\",\"templateId\":\"${TPL_ID}\",\"templateVersion\":\"1.0.0\",\"region\":\"us-east-1\",\"labels\":[\"catalog\"]}"
WS_TPL_ID="$(field '.data.workspaceId')"

replay 201 POST "${WS}" "{\"projectId\":\"${PROJ_ID}\",\"environmentId\":\"${ENV_ID}\",\"name\":\"ws-repo-${RUN}\",\"repositoryId\":\"repo_tf_uploads\",\"ref\":\"refs/heads/main\",\"workingDir\":\"infra/staging\",\"region\":\"us-east-1\",\"driftDetection\":{\"enabled\":true,\"intervalHours\":12},\"labels\":[\"repo\"]}"
WS_REPO_ID="$(field '.data.workspaceId')"
WS_REPO_ETAG="$(hdr ETag)"

call 200 GET "${WS}?projectId=${PROJ_ID}&environmentId=${ENV_ID}"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged workspaces"
call 400 GET "${WS}?limit=201"
call 200 GET "${WS}/${WS_TPL_ID}"
call 404 GET "${WS}/${WS_TPL_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
call 428 PATCH "${WS}/${WS_REPO_ID}" '{"ref":"refs/heads/release"}'
call 412 PATCH "${WS}/${WS_REPO_ID}" '{"ref":"refs/heads/release"}' '"999"'
call 200 PATCH "${WS}/${WS_REPO_ID}" '{"ref":"refs/heads/release","workingDir":"infra/prod"}' "${WS_REPO_ETAG}"
WS_REPO_ETAG="$(hdr ETag)"

call 200 PUT "${WS}/${WS_TPL_ID}/variables" '{"variables":[{"key":"env_name","valueType":"STRING","sensitive":false,"value":"staging","description":"env"},{"key":"db_password","valueType":"STRING","sensitive":true,"secretRef":"vault://iac/db/pw","value":"must_not_echo"}]}'
grep -qF "must_not_echo" "${WORK}/body" && fail "sensitive variable value echoed" || ok "sensitive variable value redacted"
call 200 GET "${WS}/${WS_TPL_ID}/variables"
expect_page
call 204 DELETE "${WS}/${WS_TPL_ID}/variables/env_name"
call 200 GET "${WS}/${WS_TPL_ID}/state"
call 200 GET "${WS}/${WS_TPL_ID}/state/versions"
expect_page

for act in init validate refresh drift-detection; do
  external "IaC runner (${act})" "iac.kill_switch.engine / runner" POST "${WS}/${WS_TPL_ID}/${act}" "202 409 422 424 503"
done

external "IaC runner (catalog plan)" "iac.kill_switch.engine / runner" POST "${WS}/${WS_TPL_ID}/plan" "202 409 422 424 503" '{"message":"catalog plan"}'
PLAN1_ID=""
[[ "${CODE}" != "202" ]] || PLAN1_ID="$(field '.data.planId // empty')"

external "IaC runner (repo plan)" "iac.kill_switch.engine / runner" POST "${WS}/${WS_REPO_ID}/plan" "202 409 422 424 503" '{"message":"repo plan"}'
PLAN2_ID=""
[[ "${CODE}" != "202" ]] || PLAN2_ID="$(field '.data.planId // empty')"

external "IaC runner (destroy plan)" "iac.kill_switch.engine / runner" POST "${WS}/${WS_TPL_ID}/destroy-plan" "202 409 422 424 503" '{"message":"destroy plan"}'
PLAN3_ID=""
[[ "${CODE}" != "202" ]] || PLAN3_ID="$(field '.data.planId // empty')"

echo "== terraform program: plans and runs"
PL=/api/v1/terraform/plans
RN=/api/v1/terraform/runs
unauth GET "${PL}/pln_missing_${RUN}"
unauth GET "${RN}/run_missing_${RUN}"
RUN_ID=""
if [[ -n "${PLAN1_ID}" ]]; then
  call 200 GET "${PL}/${PLAN1_ID}"
  P1_ETAG="$(hdr ETag)"
  call 404 GET "${PL}/${PLAN1_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
  call 200 GET "${PL}/${PLAN1_ID}/changes"
  expect_page
  call 428 POST "${PL}/${PLAN1_ID}/approve" '{"comment":"lgtm"}'
  mint approver "approver-${FEATURE}" '"PlatformAdmin","Admin"'
  call 412 POST "${PL}/${PLAN1_ID}/approve" '{"comment":"lgtm"}' '"999"' approver
  call 200 POST "${PL}/${PLAN1_ID}/approve" '{"comment":"lgtm"}' "${P1_ETAG}" approver
  P1_ETAG2="$(hdr ETag)"
  call 428 POST "${PL}/${PLAN1_ID}/apply" '{"reason":"ship"}'
  call 412 POST "${PL}/${PLAN1_ID}/apply" '{"reason":"ship"}' '"999"'
  call "202 422 503" POST "${PL}/${PLAN1_ID}/apply" '{"reason":"ship"}' "${P1_ETAG2}"
  [[ "${CODE}" != "202" ]] || RUN_ID="$(field '.data.runId // empty')"
else
  call 404 GET "${PL}/pln_missing_${RUN}"
  call 404 GET "${PL}/pln_missing_${RUN}/changes"
  call 404 POST "${PL}/pln_missing_${RUN}/approve" '{"comment":"lgtm"}' '"1"'
  call 404 POST "${PL}/pln_missing_${RUN}/apply" '{"reason":"ship"}' '"1"'
fi

if [[ -n "${PLAN2_ID}" ]]; then
  call 200 GET "${PL}/${PLAN2_ID}"
  P2_ETAG="$(hdr ETag)"
  call 428 POST "${PL}/${PLAN2_ID}/reject" '{"reason":"hold"}'
  call 200 POST "${PL}/${PLAN2_ID}/reject" '{"reason":"hold"}' "${P2_ETAG}"
else
  call 404 POST "${PL}/pln_missing_${RUN}/reject" '{"reason":"hold"}' '"1"'
fi

if [[ -n "${PLAN3_ID}" ]]; then
  call 200 GET "${PL}/${PLAN3_ID}"
  P3_ETAG="$(hdr ETag)"
  mint approver "approver-${FEATURE}" '"PlatformAdmin","Admin"'
  call 200 POST "${PL}/${PLAN3_ID}/approve" '{"comment":"destroy ok"}' "${P3_ETAG}" approver
  P3_ETAG2="$(hdr ETag)"
  call "202 422 503" POST "${PL}/${PLAN3_ID}/destroy-apply" '{"reason":"cleanup"}' "${P3_ETAG2}"
else
  call 404 POST "${PL}/pln_missing_${RUN}/destroy-apply" '{"reason":"cleanup"}' '"1"'
fi

if [[ -n "${RUN_ID}" ]]; then
  call 200 GET "${RN}/${RUN_ID}"
  call 404 GET "${RN}/${RUN_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
  call 200 GET "${RN}/${RUN_ID}/logs"
  expect_page
  call 200 GET "${RN}/${RUN_ID}/events"
  expect_page
  call 202 POST "${RN}/${RUN_ID}/cancel"
  call 202 POST "${RN}/${RUN_ID}/retry"
  call 200 GET "${IP}/${PROJ_ID}/history"
  expect_page
else
  call 404 GET "${RN}/run_missing_${RUN}"
  call 404 GET "${RN}/run_missing_${RUN}/logs"
  call 404 GET "${RN}/run_missing_${RUN}/events"
  call 404 POST "${RN}/run_missing_${RUN}/cancel"
  call 404 POST "${RN}/run_missing_${RUN}/retry"
fi

echo "== terraform program: drift reports, app infrastructure targets, workspace archive"
DR=/api/v1/terraform/drift-reports
unauth GET "${DR}"
call 200 GET "${DR}"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged drift reports"
call 400 GET "${DR}?limit=201"
DR_ID="$(field '.data.items[0].reportId // empty')"
if [[ -n "${DR_ID}" ]]; then
  call 200 GET "${DR}/${DR_ID}"
  call "202 409 422 503" POST "${DR}/${DR_ID}/reconcile" '{"strategy":"REAPPLY_CONFIGURATION"}'
else
  call 404 GET "${DR}/drf_missing_${RUN}"
  call 404 POST "${DR}/drf_missing_${RUN}/reconcile" '{"strategy":"REAPPLY_CONFIGURATION"}'
fi

APP_ID="app_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
TG="/api/v1/apps/${APP_ID}/infrastructure-targets"
unauth GET "${TG}"
call 403 POST "${TG}" "{\"environmentId\":\"${ENV_ID}\",\"resourceId\":\"res_eks_1\",\"targetType\":\"EKS_CLUSTER\"}" "" developer
replay 201 POST "${TG}" "{\"environmentId\":\"${ENV_ID}\",\"resourceId\":\"res_eks_1\",\"targetType\":\"EKS_CLUSTER\",\"clusterId\":\"cls_1\",\"namespace\":\"payments\",\"isDefault\":true}"
TGT_ID="$(field '.data.targetId')"
TGT_ETAG="$(hdr ETag)"
call 200 GET "${TG}"
expect '(.data.items|type=="array") and (.meta.page.hasMore|type=="boolean")' "paged infrastructure targets"
call 400 GET "${TG}?limit=201"
call 200 GET "${TG}/${TGT_ID}"
call 404 GET "${TG}/${TGT_ID}" "" "" other_admin "" "X-Tenant-Id: ${TENANT_B}"
call 428 DELETE "${TG}/${TGT_ID}"
call 412 DELETE "${TG}/${TGT_ID}" "" '"999"'
call 204 DELETE "${TG}/${TGT_ID}" "" "${TGT_ETAG}"

call 428 DELETE "${WS}/${WS_REPO_ID}"
call 412 DELETE "${WS}/${WS_REPO_ID}" "" '"999"'
call 200 DELETE "${WS}/${WS_REPO_ID}" "" "${WS_REPO_ETAG}"

cc_finish
