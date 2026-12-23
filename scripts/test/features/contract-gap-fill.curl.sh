#!/usr/bin/env bash
# Operations of existing features that the older curl suites never called (see docs/processes/curl-coverage.md):
#   automated-rollback  GET /automated-rollback/rollbacks/targets, GET|POST /automated-rollback/rollbacks/reasons
#   deployment-orchestrator POST /api/v1/deployments/{id}/rollback (unknown run only)
#   deployment-strategies GET /api/v1/deployment-strategies/catalog
#   identity-integration PATCH /api/v1/identity/scim/v2/Groups/{id}
#   disaster-recovery   POST /api/v1/dr/incidents/{incident}:approve
#   role-based-access-control POST /api/v1/auth/jit/grants/{id}/revoke
#   environment-management GET|PUT /v1/preview-edge-settings
#   self-service-provisioning GET|PUT /api/v1/clusters/gcp-connection
# Contract: src/api/contracts/openapi/<feature>/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init contract-gap-fill

echo "== automated-rollback: reasons"
R=/api/v1/automated-rollback/rollbacks
CODE_="error_budget_burn_${RUN}"
unauth GET "${R}/reasons"
call 200 GET "${R}/reasons"
expect_envelope
call 400 POST "${R}/reasons" '{"code":"Bad Code!","label":"x","category":"CANARY_ABORT"}'
expect_problem
call 400 POST "${R}/reasons" "{\"code\":\"${CODE_}\",\"label\":\"Error budget burn\",\"category\":\"SOMETHING\"}"
call 201 POST "${R}/reasons" "{\"code\":\"${CODE_}\",\"label\":\"Error budget burn above 14.4x\",\"category\":\"CANARY_ABORT\"}" "" auth "cc-reason-${RUN}-1"
call 200 POST "${R}/reasons" "{\"code\":\"${CODE_}\",\"label\":\"Error budget burn above 14.4x\",\"category\":\"CANARY_ABORT\"}" "" auth "cc-reason-${RUN}-2"
call 409 POST "${R}/reasons" "{\"code\":\"${CODE_}\",\"label\":\"A different label\",\"category\":\"POST_PROMOTION\"}" "" auth "cc-reason-${RUN}-3"
expect_problem
call 200 GET "${R}/reasons"
expect "[.data[]? | select(.code==\"${CODE_}\")] | length == 1" "new reason is listed once"
echo "== automated-rollback: targets"
call 400 GET "${R}/targets"
call 400 GET "${R}/targets?deployRunId=not-a-run"
call 422 GET "${R}/targets?deployRunId=drun_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
expect_problem

echo "== deployment-strategies: catalog"
unauth GET /api/v1/deployment-strategies/catalog
call 200 GET /api/v1/deployment-strategies/catalog
expect_envelope
expect '(.data|length) >= 1' "catalog lists strategies"

echo "== deployment-orchestrator: rollback of a deployment run"
DR_ID="drun_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
call 400 POST "/api/v1/deployments/${DR_ID}/rollback" '{}'
call 404 POST "/api/v1/deployments/${DR_ID}/rollback" '{"reason":"checkout error ratio above 2% after release 2026.12.3"}'
expect_problem

echo "== identity-integration: SCIM group membership sync"
# Groups are not stored yet, so every group write is refused.
call 503 PATCH "/api/v1/identity/scim/v2/Groups/payments-sre-${RUN}" '{"Operations":[{"op":"explode"}]}'
call 503 PATCH "/api/v1/identity/scim/v2/Groups/payments-sre-${RUN}" "{\"schemas\":[\"urn:ietf:params:scim:api:messages:2.0:PatchOp\"],\"Operations\":[{\"op\":\"add\",\"path\":\"members\",\"value\":[{\"value\":\"user-$(printf '%s' "${RUN}" | sha256sum | cut -c1-12)\",\"display\":\"Priya Raman\"}]}]}"

echo "== disaster-recovery: two-person approval"
call "400 404" POST "/api/v1/dr/incidents/dr-inc-${RUN}:approve" '{}'
call "400 404 409" POST "/api/v1/dr/incidents/dr-inc-${RUN}:approve" "{\"tenantId\":\"${TENANT_ID}\",\"incidentId\":\"dr-inc-${RUN}\",\"approver\":\"sre-lead-priya\"}"

echo "== role-based-access-control: JIT grant revoke"
G=/api/v1/auth/jit/grants
GID="jit-${RUN}"
call "201 403" POST "${G}" "{\"id\":\"${GID}\",\"tenantId\":\"${TENANT_ID}\",\"subjectId\":\"dev-priya-raman\",\"targetNamespace\":\"payments-prod\",\"role\":\"Operator\",\"reason\":\"Investigate checkout latency INC-${RUN}\",\"durationSeconds\":1800,\"approverRole\":\"SecurityApprover\",\"idempotencyKey\":\"jit-${RUN}\"}" "" auth "" "X-Tenant-Id: ${TENANT_ID}"
if [[ "${CODE}" == "201" ]]; then
  call 200 GET "${G}"
  call 200 POST "${G}/${GID}/revoke" "" "" auth "" "X-Tenant-Id: ${TENANT_ID}"
else
  note "JIT grant creation refused with 403 for the minted admin; revoke checked against the unknown id only"
  call "200 400 404" POST "${G}/${GID}/revoke" "" "" auth "" "X-Tenant-Id: ${TENANT_ID}"
fi

echo "== environment-management: preview edge settings"
P=/v1/preview-edge-settings
call 403 GET "${P}" "" "" developer
call 200 GET "${P}"
call 403 PUT "${P}" '{"dnsProjectId":"acme-dns-prod","dnsZone":"preview-acme-io","iapBackendService":"preview-edge-be"}' "" developer
call 422 PUT "${P}" '{"dnsProjectId":"Not A Project","dnsZone":"preview acme io","iapBackendService":"x"}'
call 200 PUT "${P}" '{"dnsProjectId":"acme-dns-prod","dnsZone":"preview-acme-io","iapBackendService":"preview-edge-be"}'

echo "== self-service-provisioning: GCP connection"
GC=/api/v1/clusters/gcp-connection
call "200 404" GET "${GC}"
call 400 PUT "${GC}" '{"projectId":"acme-gke-prod"}'
expect_problem
if [[ -n "${GCP_PROJECT_ID:-}" && -n "${GCP_CREDENTIAL:-}" ]]; then
  call 200 PUT "${GC}" "{\"pollIntervalSeconds\":10,\"operationTimeoutSeconds\":900,\"projectId\":\"${GCP_PROJECT_ID}\",\"apiBaseUrl\":\"https://container.googleapis.com\",\"credential\":\"${GCP_CREDENTIAL}\"}"
  grep -qF "${GCP_CREDENTIAL}" "${WORK}/body" && fail "credential was returned" || ok "credential is not returned"
  call 200 GET "${GC}"
else
  note "GCP_PROJECT_ID and GCP_CREDENTIAL not set: connection save skipped; without a saved connection POST /api/v1/clusters answers 503"
fi
cc_finish
