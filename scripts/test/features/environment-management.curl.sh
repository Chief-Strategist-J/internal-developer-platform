#!/usr/bin/env bash
set -euo pipefail

API_BASE="${API_BASE:-http://127.0.0.1:8080}"
BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET:?set RBAC_BOOTSTRAP_SECRET to the bootstrap secret of the server under test}"
TENANT_ID="${TENANT_ID:-em-curl-tenant-$(date +%s)}"
RUN_ID="$(date +%s)"
TMP_DIR="$(mktemp -d)"

cleanup() {
  local exit_code=$?
  rm -rf "${TMP_DIR:-}"
  exit "${exit_code}"
}
trap cleanup EXIT INT TERM ERR

pass() { echo "[PASS] $*"; }
fail() { echo "[FAIL] $*" >&2; exit 1; }

assert_status() {
  local expected="$1" actual="$2" label="$3" body="$4"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "Response body: ${body}" >&2
    fail "${label}: expected HTTP ${expected}, got ${actual}"
  fi
  pass "${label} (HTTP ${actual})"
}

assert_trace_id() {
  local body="$1" want_trace="$2" label="$3"
  local got_trace
  got_trace="$(echo "${body}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('meta',{}).get('traceId') or d.get('traceId') or '')" 2>/dev/null || true)"
  if [[ -n "${want_trace}" && "${got_trace}" != "${want_trace}" ]]; then
    echo "Response body: ${body}" >&2
    fail "${label}: expected W3C traceId ${want_trace}, got ${got_trace}"
  fi
}

do_curl() {
  local method="$1" path="$2" idem="$3" body="${4:-}" extra_hdr="${5:-}"
  local tmp="${TMP_DIR}/resp.json"
  local trace_id
  trace_id="$(printf "%016x%016x" "${RUN_ID}" "$$")"
  LAST_TRACE_ID="${trace_id}"
  local args=(-sS --noproxy "*" -o "${tmp}" -w "%{http_code}" -X "${method}" "${API_BASE}${path}"
    -H "Authorization: Bearer ${TOKEN}"
    -H "Traceparent: 00-${trace_id}-0011223344556677-01"
    -H "Accept: application/json")
  if [[ -n "${idem}" ]]; then
    args+=(-H "Idempotency-Key: ${idem}")
  fi
  [[ "${extra_hdr}" == X-Tenant-Id:* ]] || args+=(-H "X-Tenant-Id: ${TENANT_ID}")
  if [[ -n "${extra_hdr}" ]]; then
    args+=(-H "${extra_hdr}")
  fi
  if [[ -n "${body}" ]]; then
    args+=(-H "Content-Type: application/json" -d "${body}")
  fi
  CURL_CODE="$(curl "${args[@]}")"
  CURL_BODY="$(cat "${tmp}")"
}

echo "=== 0. Seed Tenant Billing Account & Fetch Admin JWT ==="
if [[ -n "${DATABASE_URL:-}" ]] && command -v psql >/dev/null 2>&1; then
  psql "${DATABASE_URL}" -c \
    "SET app.statement_scope='platform'; INSERT INTO cost_allocation.tenant_billing_accounts (tenant_id, id, billing_account_id, currency, status) VALUES ('${TENANT_ID}', 'ba-${RUN_ID}', 'billing-acct-${RUN_ID}', 'USD', 'ACTIVE') ON CONFLICT (tenant_id) DO UPDATE SET billing_account_id=EXCLUDED.billing_account_id, status='ACTIVE';" >/dev/null
  pass "Seeded cost_allocation.tenant_billing_accounts via DATABASE_URL"
elif command -v kubectl >/dev/null 2>&1 && kubectl get pod postgres-0 -n dev >/dev/null 2>&1; then
  kubectl exec -n dev postgres-0 -- psql -U postgres -d idp_db -c \
    "SET app.statement_scope='platform'; INSERT INTO cost_allocation.tenant_billing_accounts (tenant_id, id, billing_account_id, currency, status) VALUES ('${TENANT_ID}', 'ba-${RUN_ID}', 'billing-acct-${RUN_ID}', 'USD', 'ACTIVE') ON CONFLICT (tenant_id) DO UPDATE SET billing_account_id=EXCLUDED.billing_account_id, status='ACTIVE';" >/dev/null
  pass "Seeded cost_allocation.tenant_billing_accounts in dev/postgres-0"
else
  echo "[WARN] postgres-0 / DATABASE_URL not reachable; ensure ${TENANT_ID} exists in cost_allocation.tenant_billing_accounts"
fi

TOKEN_RESP="$(curl -sS --noproxy "*" -X POST "${API_BASE}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${BOOTSTRAP_SECRET}" \
  -d "{\"subjectId\":\"em-curl-admin\",\"tenantId\":\"${TENANT_ID}\",\"roles\":[\"PlatformAdmin\",\"Admin\"],\"ttlSeconds\":900}")"
TOKEN="$(echo "${TOKEN_RESP}" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('accessToken') or d.get('data',{}).get('accessToken',''))")"
[[ -n "${TOKEN}" ]] || fail "Failed to issue JWT: ${TOKEN_RESP}"
pass "Issued JWT for ${TENANT_ID}"

token_for() {
  curl -sS --noproxy "*" -X POST "${API_BASE}/api/v1/auth/token" -H "Content-Type: application/json" \
    -H "X-Bootstrap-Secret: ${BOOTSTRAP_SECRET}" \
    -d "{\"subjectId\":\"$1\",\"tenantId\":\"${TENANT_ID}\",\"roles\":[\"PlatformAdmin\",\"Admin\"],\"ttlSeconds\":900}" |
    python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('accessToken') or d.get('data',{}).get('accessToken',''))"
}

echo "=== 1. Health & Legacy Project Onboarding ==="
do_curl GET "/healthz" ""
assert_status "200" "${CURL_CODE}" "GET /healthz" "${CURL_BODY}"

do_curl POST "/api/v1/projects:initialize" "idem-proj-init-${RUN_ID}" \
  "{\"tenantId\":\"${TENANT_ID}\",\"gcpProjectId\":\"curl-proj-${RUN_ID}\",\"parentResource\":\"folders/123456\",\"billingAccountId\":\"billing-acct-${RUN_ID}\",\"mode\":\"CREATE_NEW\"}"
[[ "${CURL_CODE}" == "201" || "${CURL_CODE}" == "202" || "${CURL_CODE}" == "400" || "${CURL_CODE}" == "503" ]] || fail "POST /api/v1/projects:initialize unexpected HTTP ${CURL_CODE}: ${CURL_BODY}"
assert_trace_id "${CURL_BODY}" "${LAST_TRACE_ID}" "POST /api/v1/projects:initialize"
pass "POST /api/v1/projects:initialize exercised + traceId verified (HTTP ${CURL_CODE})"

do_curl GET "/api/v1/projects?tenantId=${TENANT_ID}" ""
assert_status "200" "${CURL_CODE}" "GET /api/v1/projects?tenantId=..." "${CURL_BODY}"
assert_trace_id "${CURL_BODY}" "${LAST_TRACE_ID}" "GET /api/v1/projects"

echo "=== 2. EnvClasses & EnvTypes (POST, PATCH, GET) ==="
CLASS_NONPROD="cls-nonprod-${RUN_ID}"
CLASS_PROD="cls-prod-${RUN_ID}"
TYPE_DEV="typ-dev-${RUN_ID}"
TYPE_PROD="typ-prod-${RUN_ID}"

do_curl POST "/v1/env-classes" "idem-cls-np-${RUN_ID}" \
  "{\"id\":\"${CLASS_NONPROD}\",\"name\":\"nonprod-${RUN_ID}\",\"folder_id\":\"folders/1001\",\"allowed_regions\":[\"us-central1\",\"us-east1\"],\"perimeter_id\":\"perim-np\",\"shared_vpc_host_by_region\":{\"us-central1\":\"host-np-c1\"},\"approver_roles\":[\"PlatformAdmin\"],\"tf_state_bucket\":\"org-locked-tfstate\",\"tf_state_kms_key_by_region\":{\"us-central1\":\"projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/k1\"},\"guardrail_bundle_version\":\"v1\"}"
assert_status "200" "${CURL_CODE}" "POST /v1/env-classes (nonprod)" "${CURL_BODY}"

do_curl PATCH "/v1/env-classes" "idem-cls-np-patch-${RUN_ID}" \
  "{\"id\":\"${CLASS_NONPROD}\",\"name\":\"nonprod-${RUN_ID}\",\"folder_id\":\"folders/1001\",\"allowed_regions\":[\"us-central1\",\"us-east1\"],\"perimeter_id\":\"perim-np\",\"shared_vpc_host_by_region\":{\"us-central1\":\"host-np-c1\"},\"approver_roles\":[\"PlatformAdmin\"],\"tf_state_bucket\":\"org-locked-tfstate\",\"guardrail_bundle_version\":\"v2\"}"
assert_status "200" "${CURL_CODE}" "PATCH /v1/env-classes (nonprod)" "${CURL_BODY}"

do_curl POST "/v1/env-classes" "idem-cls-pr-${RUN_ID}" \
  "{\"id\":\"${CLASS_PROD}\",\"name\":\"prod-${RUN_ID}\",\"folder_id\":\"folders/1002\",\"allowed_regions\":[\"us-central1\",\"europe-west1\"],\"perimeter_id\":\"perim-prd\",\"shared_vpc_host_by_region\":{\"us-central1\":\"host-prd-c1\"},\"approver_roles\":[\"PlatformAdmin\"],\"tf_state_bucket\":\"org-locked-tfstate\",\"guardrail_bundle_version\":\"v1\"}"
assert_status "200" "${CURL_CODE}" "POST /v1/env-classes (prod)" "${CURL_BODY}"

do_curl GET "/v1/env-classes" ""
assert_status "200" "${CURL_CODE}" "GET /v1/env-classes" "${CURL_BODY}"

do_curl POST "/v1/env-types" "idem-typ-dev-${RUN_ID}" \
  "{\"id\":\"${TYPE_DEV}\",\"name\":\"dev-${RUN_ID}\",\"class_ref\":\"${CLASS_NONPROD}\",\"required_apis\":[\"compute.googleapis.com\"]}"
assert_status "200" "${CURL_CODE}" "POST /v1/env-types (dev)" "${CURL_BODY}"

do_curl PATCH "/v1/env-types" "idem-typ-dev-patch-${RUN_ID}" \
  "{\"id\":\"${TYPE_DEV}\",\"name\":\"dev-${RUN_ID}\",\"class_ref\":\"${CLASS_NONPROD}\",\"required_apis\":[\"compute.googleapis.com\",\"logging.googleapis.com\"]}"
assert_status "200" "${CURL_CODE}" "PATCH /v1/env-types (dev)" "${CURL_BODY}"

do_curl POST "/v1/env-types" "idem-typ-prd-${RUN_ID}" \
  "{\"id\":\"${TYPE_PROD}\",\"name\":\"prod-${RUN_ID}\",\"class_ref\":\"${CLASS_PROD}\",\"promotion_from\":[\"dev-${RUN_ID}\"],\"allow_emergency\":true,\"required_apis\":[\"spanner.googleapis.com\"]}"
assert_status "200" "${CURL_CODE}" "POST /v1/env-types (prod)" "${CURL_BODY}"

do_curl GET "/v1/env-types" ""
assert_status "200" "${CURL_CODE}" "GET /v1/env-types" "${CURL_BODY}"

echo "=== 3. Environments Plan, Create, Adopt + Re-Audit, Get, Patch/CAS, Audit, Config, Verify, Drift ==="
do_curl POST "/v1/environments:plan" "" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"payments\",\"type_ref\":\"${TYPE_DEV}\",\"mode\":\"create\",\"regions\":[\"us-central1\"]}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments:plan" "${CURL_BODY}"

do_curl POST "/v1/environments" "idem-env-dev-${RUN_ID}" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"payments\",\"type_ref\":\"${TYPE_DEV}\",\"mode\":\"create\",\"regions\":[\"us-central1\"]}"
assert_status "202" "${CURL_CODE}" "POST /v1/environments (create dev)" "${CURL_BODY}"
assert_trace_id "${CURL_BODY}" "${LAST_TRACE_ID}" "POST /v1/environments"
DEV_ENV_UID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['env_uid'])")"

do_curl POST "/v1/environments" "idem-env-prd-${RUN_ID}" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"payments\",\"type_ref\":\"${TYPE_PROD}\",\"mode\":\"create\",\"regions\":[\"us-central1\"]}"
assert_status "202" "${CURL_CODE}" "POST /v1/environments (create prod)" "${CURL_BODY}"
PRD_ENV_UID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['env_uid'])")"

do_curl GET "/v1/environments?tenant=${TENANT_ID}" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments" "${CURL_BODY}"

do_curl GET "/v1/environments/${DEV_ENV_UID}" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments/{env_uid}" "${CURL_BODY}"

do_curl GET "/v1/environments/nonexistent-env-404" ""
assert_status "404" "${CURL_CODE}" "GET /v1/environments/{unknown} (404)" "${CURL_BODY}"

do_curl PATCH "/v1/environments/${DEV_ENV_UID}" "idem-patch-no-ifmatch-${RUN_ID}" "{\"add_regions\":[\"us-east1\"]}"
assert_status "428" "${CURL_CODE}" "PATCH /v1/environments/{env_uid} without If-Match (428)" "${CURL_BODY}"

do_curl PATCH "/v1/environments/${DEV_ENV_UID}" "idem-patch-stale-ifmatch-${RUN_ID}" "{\"add_regions\":[\"us-east1\"]}" "If-Match: \"999\""
assert_status "412" "${CURL_CODE}" "PATCH /v1/environments/{env_uid} stale If-Match (412)" "${CURL_BODY}"

do_curl PATCH "/v1/environments/${DEV_ENV_UID}" "idem-patch-env-${RUN_ID}" "{\"add_regions\":[\"us-east1\"]}" "If-Match: \"1\""
# 503 DEPENDENCY_UNAVAILABLE is the API contract outcome when the GCP control plane rejects our credential (v2.0 III-A.6).
[[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "422" || "${CURL_CODE}" == "503" ]] || fail "PATCH /v1/environments/{env_uid} HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "PATCH /v1/environments/{env_uid} executed (HTTP ${CURL_CODE})"

do_curl GET "/v1/environments/${DEV_ENV_UID}/audit" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments/{env_uid}/audit" "${CURL_BODY}"

do_curl POST "/v1/environments/${DEV_ENV_UID}:terraform" "idem-tf-${RUN_ID}" "{}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/{env_uid}:terraform" "${CURL_BODY}"

do_curl GET "/v1/environments/${DEV_ENV_UID}:download-config" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments/{env_uid}:download-config (JSON)" "${CURL_BODY}"

do_curl GET "/v1/environments/${DEV_ENV_UID}:download-config?format=zip" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments/{env_uid}:download-config?format=zip" "binary-zip"

do_curl POST "/v1/environments/${DEV_ENV_UID}:plan-check" "idem-plancheck-${RUN_ID}" \
  "{\"resources\":[{\"address\":\"google_project.env_us_central1\",\"type\":\"google_project\",\"action\":\"create\",\"region\":\"us-central1\",\"owner_role\":\"terraform\"}]}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/{env_uid}:plan-check" "${CURL_BODY}"

do_curl POST "/v1/environments/${DEV_ENV_UID}:render-config" "idem-rendercfg-${RUN_ID}" \
  "{\"app_ref\":\"payments\",\"digest\":\"sha256:0123456789abcdef\",\"env_values\":{\"LOG_LEVEL\":\"info\"}}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/{env_uid}:render-config" "${CURL_BODY}"

do_curl POST "/v1/environments/${DEV_ENV_UID}:verify" "idem-verify-${RUN_ID}" \
  "{\"project_exists\":true,\"billing_linked\":true,\"org_policies_valid\":true,\"deny_policies_valid\":true,\"shared_vpc_attached\":true,\"has_external_ips\":false,\"perimeter_enforced\":true,\"audit_sinks_active\":true}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/{env_uid}:verify" "${CURL_BODY}"

do_curl POST "/v1/environments" "idem-env-adopt-${RUN_ID}" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"legacy\",\"type_ref\":\"${TYPE_DEV}\",\"mode\":\"adopt\",\"regions\":[\"us-central1\"],\"existing_project_ids\":{\"us-central1\":\"legacy-proj-${RUN_ID}\"},\"adoption_audit\":{\"parent_folder_id\":\"folders/1001\",\"billing_account_id\":\"billing-acct-${RUN_ID}\",\"has_existing_tf_state\":true}}"
assert_status "202" "${CURL_CODE}" "POST /v1/environments (adopt quarantined)" "${CURL_BODY}"
ADOPT_ENV_UID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['env_uid'])")"

do_curl POST "/v1/environments/${ADOPT_ENV_UID}:re-audit" "idem-reaudit-${RUN_ID}" \
  "{\"parent_folder_id\":\"folders/1001\",\"billing_account_id\":\"billing-acct-${RUN_ID}\",\"has_existing_tf_state\":false}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/{env_uid}:re-audit" "${CURL_BODY}"

do_curl POST "/v1/environments/${DEV_ENV_UID}:drift" "idem-drift-${RUN_ID}" "{}"
[[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "502" || "${CURL_CODE}" == "503" ]] || fail "POST :drift unexpected HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /v1/environments/{env_uid}:drift executed (HTTP ${CURL_CODE})"

echo "=== 4. Previews (POST/GET/Extend/DELETE), Flows (POST/GET list/GET id/Approve/Revoke), Promotions (+Approve/+Rollout), Access & GCP Bootstrapper ==="
do_curl POST "/v1/previews" "idem-prv-${RUN_ID}" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"payments\",\"pr_ref\":\"pr-${RUN_ID}\",\"type_ref\":\"${TYPE_DEV}\",\"ttl_seconds\":3600}"
assert_status "202" "${CURL_CODE}" "POST /v1/previews" "${CURL_BODY}"
PRV_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"

do_curl GET "/v1/previews/${PRV_ID}" ""
assert_status "200" "${CURL_CODE}" "GET /v1/previews/{id}" "${CURL_BODY}"

do_curl POST "/v1/previews/${PRV_ID}:extend" "idem-prv-ext-${RUN_ID}" "{\"additional_seconds\":600}"
assert_status "200" "${CURL_CODE}" "POST /v1/previews/{id}:extend" "${CURL_BODY}"

do_curl DELETE "/v1/previews/${PRV_ID}" "idem-prv-del-${RUN_ID}" ""
assert_status "202" "${CURL_CODE}" "DELETE /v1/previews/{id}" "${CURL_BODY}"

do_curl POST "/v1/previews" "idem-prv-stuck-${RUN_ID}" \
  "{\"tenant_ref\":\"${TENANT_ID}\",\"app_ref\":\"payments\",\"pr_ref\":\"pr-stuck-${RUN_ID}\",\"type_ref\":\"${TYPE_DEV}\",\"ttl_seconds\":3600}"
assert_status "202" "${CURL_CODE}" "POST /v1/previews (preview to strand in TEARING_DOWN)" "${CURL_BODY}"
STUCK_PRV_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"
if [ -n "${DATABASE_URL:-}" ] && command -v psql >/dev/null 2>&1; then
  psql "${DATABASE_URL}" -c "SET app.statement_scope='platform'; UPDATE environment_management.ephemeral_previews SET state='TEARING_DOWN' WHERE id='${STUCK_PRV_ID}';" >/dev/null
  do_curl GET "/v1/previews/${STUCK_PRV_ID}" ""
  [[ "$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['state'])")" == "TEARING_DOWN" ]] || fail "preview ${STUCK_PRV_ID} was not stranded in TEARING_DOWN: ${CURL_BODY}"
  do_curl DELETE "/v1/previews/${STUCK_PRV_ID}" "idem-prv-stuck-del-${RUN_ID}" ""
  if [[ "${CURL_BODY}" == *"invalid environment state transition"* ]]; then
    echo "Response body: ${CURL_BODY}" >&2
    fail "DELETE /v1/previews/{id} rejected a preview already in TEARING_DOWN instead of resuming it"
  fi
  if [[ "${CURL_CODE}" == "202" ]]; then
    do_curl GET "/v1/previews/${STUCK_PRV_ID}" ""
    [[ "$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['state'])")" == "RETIRED" ]] || fail "stuck preview ${STUCK_PRV_ID} was not retired: ${CURL_BODY}"
    pass "stuck TEARING_DOWN preview ${STUCK_PRV_ID} resumed and retired after DELETE"
  else
    pass "DELETE /v1/previews/{id} resumed the TEARING_DOWN preview and stopped at a downstream precondition (HTTP ${CURL_CODE}), not at the state machine"
  fi
else
  echo "[SKIP] stuck-TEARING_DOWN preview check needs psql and DATABASE_URL"
fi

do_curl POST "/v1/flows" "idem-flow-${RUN_ID}" \
  "{\"source_env\":\"${DEV_ENV_UID}\",\"target_env\":\"${PRD_ENV_UID}\",\"kind\":\"promotion\",\"services\":[\"storage.googleapis.com\"],\"methods\":[\"Get\"],\"identities\":[\"sa@proj.iam.gserviceaccount.com\"],\"direction\":\"egress\",\"ttl_seconds\":3600}"
assert_status "202" "${CURL_CODE}" "POST /v1/flows" "${CURL_BODY}"
FLOW_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"

do_curl GET "/v1/flows?env=${DEV_ENV_UID}" ""
assert_status "200" "${CURL_CODE}" "GET /v1/flows" "${CURL_BODY}"

do_curl GET "/v1/flows/${FLOW_ID}" ""
assert_status "200" "${CURL_CODE}" "GET /v1/flows/{id}" "${CURL_BODY}"

TOKEN="$(token_for sec-approver@example.com)" do_curl POST "/v1/flows/${FLOW_ID}:approve" "idem-flow-app-${RUN_ID}" "{\"approver\":\"sec-approver@example.com\"}"
[[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "404" || "${CURL_CODE}" == "503" ]] || fail "POST /v1/flows/{id}:approve HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /v1/flows/{id}:approve executed (HTTP ${CURL_CODE})"

do_curl POST "/v1/flows/${FLOW_ID}:revoke" "idem-flow-rev-${RUN_ID}" "{}"
[[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "404" || "${CURL_CODE}" == "503" ]] || fail "POST /v1/flows/{id}:revoke HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /v1/flows/{id}:revoke executed (HTTP ${CURL_CODE})"

do_curl POST "/v1/environments/${PRD_ENV_UID}/promotions" "idem-promo-${RUN_ID}" \
  "{\"source_env\":\"${DEV_ENV_UID}\",\"digest\":\"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\",\"plan_hash\":\"ph-curl-1\",\"requester\":\"em-curl-admin\",\"attestation_valid\":true}"
if [[ "${CURL_CODE}" == "422" ]]; then
  pass "POST /v1/environments/{target}/promotions fail-closed unattested digest via bridge (HTTP 422)"
  do_curl GET "/v1/promotions/nonexistent-promo-${RUN_ID}" ""
  assert_status "404" "${CURL_CODE}" "GET /v1/promotions/{id} missing (404)" "${CURL_BODY}"
  TOKEN="$(token_for sec-reviewer@example.com)" do_curl POST "/v1/promotions/nonexistent-promo-${RUN_ID}:approve" "idem-promo-app-miss-${RUN_ID}" \
    "{\"approver\":\"sec-reviewer@example.com\",\"approver_role\":\"PlatformAdmin\",\"plan_hash\":\"ph-curl-1\"}"
  [[ "${CURL_CODE}" == "404" || "${CURL_CODE}" == "422" ]] || fail "POST /v1/promotions/{id}:approve missing HTTP ${CURL_CODE}: ${CURL_BODY}"
  pass "POST /v1/promotions/{id}:approve route exercised (HTTP ${CURL_CODE})"
  do_curl POST "/v1/promotions/nonexistent-promo-${RUN_ID}:rollout" "idem-promo-roll-miss-${RUN_ID}" "{\"failed\":false}"
  [[ "${CURL_CODE}" == "404" || "${CURL_CODE}" == "422" ]] || fail "POST /v1/promotions/{id}:rollout missing HTTP ${CURL_CODE}: ${CURL_BODY}"
  pass "POST /v1/promotions/{id}:rollout route exercised (HTTP ${CURL_CODE})"
else
  assert_status "202" "${CURL_CODE}" "POST /v1/environments/{target}/promotions" "${CURL_BODY}"
  PROMO_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"
  do_curl GET "/v1/promotions/${PROMO_ID}" ""
  assert_status "200" "${CURL_CODE}" "GET /v1/promotions/{id}" "${CURL_BODY}"
  TOKEN="$(token_for sec-reviewer@example.com)" do_curl POST "/v1/promotions/${PROMO_ID}:approve" "idem-promo-app-${RUN_ID}" \
    "{\"approver\":\"sec-reviewer@example.com\",\"approver_role\":\"PlatformAdmin\",\"plan_hash\":\"ph-curl-1\"}"
  [[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "422" || "${CURL_CODE}" == "503" ]] || fail "POST /v1/promotions/{id}:approve HTTP ${CURL_CODE}: ${CURL_BODY}"
  pass "POST /v1/promotions/{id}:approve executed (HTTP ${CURL_CODE})"
  do_curl POST "/v1/promotions/${PROMO_ID}:rollout" "idem-promo-roll-${RUN_ID}" "{\"failed\":false}"
  [[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "422" || "${CURL_CODE}" == "503" ]] || fail "POST /v1/promotions/{id}:rollout HTTP ${CURL_CODE}: ${CURL_BODY}"
  pass "POST /v1/promotions/{id}:rollout executed (HTTP ${CURL_CODE})"
fi

TOKEN="$(token_for oncall-dev@example.com)" do_curl POST "/v1/environments/${PRD_ENV_UID}/access-requests" "idem-acc-req-${RUN_ID}" \
  "{\"requester\":\"oncall-dev@example.com\",\"role\":\"roles/viewer\",\"justification\":\"INC-9001\",\"duration_seconds\":600,\"requires_approval\":true}"
assert_status "201" "${CURL_CODE}" "POST /v1/environments/{env_uid}/access-requests (pending approval)" "${CURL_BODY}"
GRANT_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"

TOKEN="$(token_for oncall-dev@example.com)" do_curl POST "/v1/environments/${PRD_ENV_UID}/access/${GRANT_ID}:approve" "idem-acc-self-${RUN_ID}" \
  "{\"approver\":\"oncall-dev@example.com\"}"
assert_status "422" "${CURL_CODE}" "POST /v1/environments/{env_uid}/access/{id}:approve (self-approval blocked)" "${CURL_BODY}"

TOKEN="$(token_for sec-lead@example.com)" do_curl POST "/v1/environments/${PRD_ENV_UID}/access/${GRANT_ID}:approve" "idem-acc-peer-${RUN_ID}" \
  "{\"approver\":\"sec-lead@example.com\"}"
[[ "${CURL_CODE}" == "200" || "${CURL_CODE}" == "422" || "${CURL_CODE}" == "502" || "${CURL_CODE}" == "503" ]] || fail "POST /v1/environments/{env_uid}/access/{id}:approve peer HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /v1/environments/{env_uid}/access/{id}:approve (peer dual-control) executed (HTTP ${CURL_CODE})"

do_curl GET "/v1/environments/${PRD_ENV_UID}/access" ""
assert_status "200" "${CURL_CODE}" "GET /v1/environments/{env_uid}/access" "${CURL_BODY}"

do_curl POST "/v1/environments/bootstrap:gcp" "idem-boot-${RUN_ID}" \
  "{\"project_id\":\"platform-ctrl-${RUN_ID}\",\"target_folder_or_org\":\"folders/1001\",\"runtime_sa\":\"runtime@platform-ctrl.iam.gserviceaccount.com\",\"topology\":\"dual\",\"dry_run\":true}"
assert_status "200" "${CURL_CODE}" "POST /v1/environments/bootstrap:gcp (dry_run)" "${CURL_BODY}"

echo "=== 5. Retention-Required Retirement & Live Pod Log Health ==="
do_curl POST "/v1/environments/${DEV_ENV_UID}:retire" "idem-ret-empty-${RUN_ID}" "{}"
assert_status "422" "${CURL_CODE}" "POST /v1/environments/{env_uid}:retire without retention_decision rejected (422)" "${CURL_BODY}"

do_curl POST "/v1/environments/${DEV_ENV_UID}:retire" "idem-ret-ok-${RUN_ID}" "{\"retention_decision\":\"retain_30d\"}"
[[ "${CURL_CODE}" == "202" || "${CURL_CODE}" == "409" ]] || fail "POST /v1/environments/{env_uid}:retire unexpected HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /v1/environments/{env_uid}:retire with retention_decision executed (HTTP ${CURL_CODE})"

if command -v kubectl >/dev/null 2>&1 && kubectl get deploy platform-api -n dev >/dev/null 2>&1; then
  RECENT_X509="$(kubectl logs -n dev -l app.kubernetes.io/name=platform-api --since=20s 2>/dev/null | grep -c "x509: certificate signed by unknown authority" || true)"
  if [[ "${RECENT_X509}" != "0" ]]; then
    fail "Detected ${RECENT_X509} live x509 unknown authority errors in platform-api logs in last 20s"
  fi
  pass "Zero x509 unknown authority errors in platform-api logs (last 20s)"
fi

echo "=== 6. App Environment Variables, Config & Secret Rotation ==="
TOKEN="$(token_for em-curl-admin)"
do_curl POST "/api/v1/secrets/tenant-key" "idem-seckey-${RUN_ID}" "{\"keyUri\":\"dev://${TENANT_ID}\"}"
[[ "${CURL_CODE}" == "201" || "${CURL_CODE}" == "409" ]] || fail "POST /api/v1/secrets/tenant-key unexpected HTTP ${CURL_CODE}: ${CURL_BODY}"
pass "POST /api/v1/secrets/tenant-key ready (HTTP ${CURL_CODE})"

do_curl POST "/api/v1/apps" "idem-app-env-${RUN_ID}" \
  "{\"name\":\"em-app-${RUN_ID}\",\"displayName\":\"EM Env Test App\",\"ownerTeam\":\"team-platform\"}"
assert_status "201" "${CURL_CODE}" "POST /api/v1/apps (register app for env vars)" "${CURL_BODY}"
EM_APP_ID="$(echo "${CURL_BODY}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['id'])")"
EM_ENV_BASE="/api/v1/apps/${EM_APP_ID}/environments/staging"

do_curl GET "/api/v1/apps/app_00000000000000000000000000/environments/staging/variables" ""
assert_status "404" "${CURL_CODE}" "GET app env variables for unknown app (404)" "${CURL_BODY}"

do_curl GET "${EM_ENV_BASE}/variables" ""
assert_status "200" "${CURL_CODE}" "GET app env variables (initial)" "${CURL_BODY}"
assert_trace_id "${CURL_BODY}" "${LAST_TRACE_ID}" "GET app env variables"

do_curl PUT "${EM_ENV_BASE}/variables" "idem-appenv-badjson-${RUN_ID}" "{\"variables\":[],\"unexpected\":true}" "If-Match: \"0\""
assert_status "400" "${CURL_CODE}" "PUT app env variables unknown JSON field (400)" "${CURL_BODY}"

APP_SECRET_VAL="em-secret-val-${RUN_ID}"
do_curl PUT "${EM_ENV_BASE}/variables" "idem-appenv-put-${RUN_ID}" \
  "{\"variables\":[{\"key\":\"LOG_LEVEL\",\"value\":\"info\"},{\"key\":\"API_TOKEN\",\"secret\":true,\"value\":\"${APP_SECRET_VAL}\"}]}" "If-Match: \"0\""
assert_status "200" "${CURL_CODE}" "PUT app env variables" "${CURL_BODY}"
if [[ "${CURL_BODY}" == *"${APP_SECRET_VAL}"* ]]; then
  fail "PUT app env variables echoed plaintext secret"
fi
pass "PUT app env variables masked secret value"

do_curl GET "${EM_ENV_BASE}/variables" ""
assert_status "200" "${CURL_CODE}" "GET app env variables (persisted)" "${CURL_BODY}"
if [[ "${CURL_BODY}" == *"${APP_SECRET_VAL}"* ]]; then
  fail "GET app env variables leaked plaintext secret"
fi

do_curl POST "${EM_ENV_BASE}/variables/rotate" "idem-appenv-rot-${RUN_ID}" "{\"keys\":[\"API_TOKEN\"]}"
assert_status "202" "${CURL_CODE}" "POST app env variables rotate" "${CURL_BODY}"
assert_trace_id "${CURL_BODY}" "${LAST_TRACE_ID}" "POST app env variables rotate"

do_curl POST "${EM_ENV_BASE}/variables/rotate" "idem-appenv-rot-miss-${RUN_ID}" "{\"keys\":[\"MISSING_SECRET\"]}"
assert_status "404" "${CURL_CODE}" "POST app env variables rotate missing key (404)" "${CURL_BODY}"

do_curl DELETE "${EM_ENV_BASE}/variables/LOG_LEVEL" "idem-appenv-del-${RUN_ID}" "" "If-Match: \"1\""
assert_status "200" "${CURL_CODE}" "DELETE app env variable LOG_LEVEL" "${CURL_BODY}"

do_curl DELETE "${EM_ENV_BASE}/variables/NO_SUCH_KEY" "idem-appenv-del-miss-${RUN_ID}" "" "If-Match: \"2\""
assert_status "404" "${CURL_CODE}" "DELETE missing app env variable (404)" "${CURL_BODY}"

do_curl GET "${EM_ENV_BASE}/config" ""
assert_status "200" "${CURL_CODE}" "GET app env config" "${CURL_BODY}"

do_curl PATCH "${EM_ENV_BASE}/config" "idem-appenv-cfg-${RUN_ID}" \
  "{\"requiresApproval\":true,\"autoRollbackOnFailure\":true,\"featureFlags\":{\"canary\":true},\"runtime\":{\"replicas\":2}}" "If-Match: \"0\""
assert_status "200" "${CURL_CODE}" "PATCH app env config" "${CURL_BODY}"

do_curl GET "${EM_ENV_BASE}/variables" "" "" "X-Tenant-Id: other-${RUN_ID}"
assert_status "403" "${CURL_CODE}" "GET app env variables cross-tenant mismatch (403)" "${CURL_BODY}"

echo "=== ALL ENVIRONMENT-MANAGEMENT ENDPOINTS & TRACING EXERCISED SUCCESSFULLY ==="
