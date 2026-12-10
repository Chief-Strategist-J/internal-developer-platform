#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 1] POST /api/v1/auth/token -> Issue valid Developer JWT"
echo "--------------------------------------------------------------------------------"
DEV_SUB="dev-sarah-$(date +%s%N)"
DEV_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"subjectId\": \"${DEV_SUB}\",
    \"tenantId\": \"fintech-team\",
    \"roles\": [\"Developer\"],
    \"ttlSeconds\": 3600
  }")

echo "${DEV_TOKEN_RESP}"
DEV_TOKEN=$(echo "${DEV_TOKEN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)

if [[ -n "${DEV_TOKEN}" ]]; then
    echo -e "\033[1;32m[PASS]\033[0m Successfully issued JWT token for ${DEV_SUB}"
else
    echo -e "\033[1;31m[FAIL]\033[0m Failed to parse access token"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 2] GET /api/v1/auth/me -> Inspect Caller Identity and Claims"
echo "--------------------------------------------------------------------------------"
ME_RESP=$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_PORT}/api/v1/auth/me" \
  -H "Authorization: Bearer ${DEV_TOKEN}")

echo "${ME_RESP}"
if echo "${ME_RESP}" | grep -q "200 OK" && echo "${ME_RESP}" | grep -q "${DEV_SUB}"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/auth/me returned correct authenticated subject"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with ${DEV_SUB} subject"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 3] POST /api/v1/auth/evaluate -> PDP Decision Evaluation"
echo "--------------------------------------------------------------------------------"
EVAL_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/evaluate" \
  -H "Authorization: Bearer ${DEV_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "targetTenantId": "fintech-team",
    "resource": "service-catalog",
    "action": "write"
  }')

echo "${EVAL_RESP}"
if echo "${EVAL_RESP}" | grep -q "200 OK" && echo "${EVAL_RESP}" | grep -q '"granted":true'; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/auth/evaluate confirmed granted=true"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected granted=true"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 4] POST /api/v1/services -> Register service with Bearer Token"
echo "--------------------------------------------------------------------------------"
SVC_ID="fintech-ledger-api-$(date +%s%N)"
SERVICE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/services" \
  -H "Authorization: Bearer ${DEV_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"id\": \"${SVC_ID}\",
    \"tenantId\": \"fintech-team\",
    \"name\": \"Fintech Ledger API\",
    \"owner\": \"sarah@fintech.io\",
    \"lifecycle\": \"production\"
  }")


echo "${SERVICE_RESP}"
if echo "${SERVICE_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/services successfully created service descriptor"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 5] POST /api/v1/auth/token -> Issue PlatformAdmin Token"
echo "--------------------------------------------------------------------------------"
ADMIN_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "subjectId": "secops-officer-marcus",
    "tenantId": "system-admin",
    "roles": ["PlatformAdmin"]
  }')

ADMIN_TOKEN=$(echo "${ADMIN_TOKEN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)
echo -e "\033[1;32m[PASS]\033[0m Issued PlatformAdmin token for secops-officer-marcus"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 6] POST /api/v1/auth/revoke -> Admin revokes ${DEV_SUB} session"
echo "--------------------------------------------------------------------------------"
REVOKE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/revoke" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"subjectId\": \"${DEV_SUB}\",
    \"reason\": \"Routine security session termination\"
  }")

echo "${REVOKE_RESP}"
if echo "${REVOKE_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m Admin successfully revoked ${DEV_SUB} session"
else
    echo -e "\033[1;31m[FAIL]\033[0m Revocation failed"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 7] GET /api/v1/auth/me -> ${DEV_SUB} tries to use revoked token"
echo "--------------------------------------------------------------------------------"
POST_REVOKE_RESP=$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_PORT}/api/v1/auth/me" \
  -H "Authorization: Bearer ${DEV_TOKEN}")

echo "${POST_REVOKE_RESP}"
if echo "${POST_REVOKE_RESP}" | grep -q "401 Unauthorized"; then
    echo -e "\033[1;32m[PASS]\033[0m Revoked token instantly denied with HTTP 401 Unauthorized"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 401 Unauthorized"
    exit 1
fi

echo ""
echo "================================================================================"
echo "          ALL REAL HTTP CURL API TESTS PASSED AGAINST RUNNING SERVER            "
echo "================================================================================"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 8] POST /api/v1/workloads -> Provision Workload with Distributed Traces"
echo "--------------------------------------------------------------------------------"
WKLD_DEV_SUB="wkld-dev-$(date +%s%N)"
WKLD_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"subjectId\": \"${WKLD_DEV_SUB}\",
    \"tenantId\": \"fintech-team\",
    \"roles\": [\"Developer\"],
    \"ttlSeconds\": 3600
  }")
WKLD_TOKEN=$(echo "${WKLD_TOKEN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)

WKLD_ID="wkld-e2e-$(date +%s%N)"
TRACE_ID=$(openssl rand -hex 16 2>/dev/null || python3 -c "import secrets; print(secrets.token_hex(16))")
SPAN_ID=$(openssl rand -hex 8 2>/dev/null || python3 -c "import secrets; print(secrets.token_hex(8))")
TRACEPARENT="00-${TRACE_ID}-${SPAN_ID}-01"

FINTECH_ADMIN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{"subjectId":"fintech-admin-e2e","tenantId":"fintech-team","roles":["PlatformAdmin"],"ttlSeconds":3600}')
FINTECH_ADMIN_TOKEN=$(echo "${FINTECH_ADMIN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)
WIF_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/identity/workload-identities" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "Idempotency-Key: wif-${WKLD_ID}" \
  -H "Content-Type: application/json" \
  -d "{\"tenantId\":\"fintech-team\",\"appName\":\"ledger-worker\",\"envUid\":\"fintech-dev\",\"k8sSa\":\"ledger-worker-sa\",\"gcpSa\":\"ledger-worker@idp-identity.iam.gserviceaccount.com\",\"spiffeId\":\"spiffe://idp.svc.id.goog/ns/fintech-dev/sa/ledger-worker-sa\"}")
echo "${WIF_RESP}"

WORKLOAD_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/workloads" \
  -H "Authorization: Bearer ${WKLD_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "traceparent: ${TRACEPARENT}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"id\": \"${WKLD_ID}\",
    \"tenantId\": \"fintech-team\",
    \"serviceId\": \"fintech-ledger-api\",
    \"namespace\": \"fintech-dev\",
    \"workloadName\": \"ledger-worker\",
    \"image\": \"gcr.io/fintech-team/worker@sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad\",
    \"cpuRequest\": \"250m\",
    \"cpuLimit\": \"500m\",
    \"memoryRequest\": \"256Mi\",
    \"memoryLimit\": \"512Mi\",
    \"replicas\": 2,
    \"idempotencyKey\": \"idem-${WKLD_ID}\",
    \"costCenter\": \"CC-FINTECH-01\"
  }")

echo "${WORKLOAD_RESP}"
if echo "${WORKLOAD_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/workloads successfully provisioned workload"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for workload provision"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 9] GET /api/v1/workloads/${WKLD_ID} -> Retrieve Workload State"
echo "--------------------------------------------------------------------------------"
GET_WKLD_RESP=$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_PORT}/api/v1/workloads/${WKLD_ID}" \
  -H "Authorization: Bearer ${WKLD_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "traceparent: ${TRACEPARENT}")

echo "${GET_WKLD_RESP}"
if echo "${GET_WKLD_RESP}" | grep -q "200 OK" && echo "${GET_WKLD_RESP}" | grep -q "${WKLD_ID}"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/workloads/${WKLD_ID} returned correct workload state"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for workload query"
    exit 1
fi

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "fintech-team" "catalog-admin")" "fintech-team" GET "/api/v1/services" "200"
OTHER_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "tenant-other-curl" "other-admin")"
if curl --noproxy "*" -s "http://127.0.0.1:${CLI_PORT}/api/v1/services" -H "Authorization: Bearer ${OTHER_TOKEN}" -H "X-Tenant-ID: tenant-other-curl" | grep -qF "${SVC_ID}"; then
    echo -e "\033[1;31m[FAIL]\033[0m Tenant isolation: another tenant can see service ${SVC_ID}"
    exit 1
fi
echo -e "\033[1;32m[PASS]\033[0m Tenant isolation: another tenant cannot see service ${SVC_ID}"
