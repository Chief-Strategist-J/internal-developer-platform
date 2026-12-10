#!/usr/bin/env bash
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${ADMIN_TOKEN}" "system-admin" GET "/api/v1/cost-allocation/runs" "200"
echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 53] POST /api/v1/cost-allocation/runs -> Create Allocation Run"
echo "--------------------------------------------------------------------------------"
CA_RUN_ID="run-2026-10-$(date +%s%N)"
CA_CREATE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: system-admin" \
  -H "X-Request-Id: req-ca-create-${CA_RUN_ID}" \
  -H "X-Correlation-Id: corr-ca-${CA_RUN_ID}" \
  -d "{
    \"runId\": \"${CA_RUN_ID}\",
    \"invoiceMonth\": \"2026-10\",
    \"source\": \"EXPORT\",
    \"lines\": [
      {\"id\":\"l1\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-shared\",\"costType\":\"NODE_COMPUTE\",\"namespace\":\"orders-prod\",\"costMinor\":\"10000\",\"creditsMinor\":\"0\",\"currency\":\"USD\"},
      {\"id\":\"l2\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-shared\",\"costType\":\"NODE_COMPUTE\",\"namespace\":\"pay-prod\",\"costMinor\":\"5000\",\"creditsMinor\":\"0\",\"currency\":\"USD\"},
      {\"id\":\"l3\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-shared\",\"costType\":\"IDLE\",\"costMinor\":\"3000\",\"creditsMinor\":\"0\",\"currency\":\"USD\"},
      {\"id\":\"l4\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-shared\",\"costType\":\"SYSTEM_OVERHEAD\",\"costMinor\":\"1000\",\"creditsMinor\":\"0\",\"currency\":\"USD\"},
      {\"id\":\"l5\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-orders\",\"costType\":\"DEDICATED\",\"costMinor\":\"7000\",\"creditsMinor\":\"-700\",\"currency\":\"USD\"}
    ],
    \"requests\": [
      {\"namespace\":\"orders-prod\",\"tenantId\":\"t-orders\",\"serviceId\":\"orders\",\"costCenter\":\"cc-orders\",\"weight\":\"3\"},
      {\"namespace\":\"pay-prod\",\"tenantId\":\"t-pay\",\"serviceId\":\"pay\",\"costCenter\":\"cc-pay\",\"weight\":\"1\"}
    ],
    \"projects\": [
      {\"projectId\":\"p-orders\",\"tenantId\":\"t-orders\",\"costCenter\":\"cc-orders\"}
    ],
    \"ruleSets\": [
      {\"version\":\"v1\",\"effectiveFrom\":\"2026-01\",\"basis\":\"REQUESTS\",\"idleSpread\":\"BY_REQUEST_SHARE\"}
    ],
    \"invoice\": {\"invoiceMonth\":\"2026-10\",\"netMinor\":\"25300\",\"currency\":\"USD\"},
    \"catalog\": {\"owners\":[\"t-orders\",\"t-pay\"],\"costCenters\":[\"cc-orders\",\"cc-pay\"]},
    \"platformCostCenter\": \"cc-platform\"
  }")
echo "${CA_CREATE_RESP}"
if echo "${CA_CREATE_RESP}" | grep -q "201 Created" && echo "${CA_CREATE_RESP}" | grep -q "\"state\":\"RECONCILED\""; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/cost-allocation/runs returned 201 Created with RECONCILED state"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created and RECONCILED state"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 54] GET /api/v1/cost-allocation/runs/{id} -> Fetch Allocation Run"
echo "--------------------------------------------------------------------------------"
CA_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs/${CA_RUN_ID}" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
echo "${CA_GET_RESP}"
if echo "${CA_GET_RESP}" | grep -q "200 OK" && echo "${CA_GET_RESP}" | grep -q "${CA_RUN_ID}"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/cost-allocation/runs/${CA_RUN_ID} returned 200 OK"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GET /api/v1/cost-allocation/runs/${CA_RUN_ID}"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 55] POST /api/v1/cost-allocation/runs/{id}:replay -> Replay Run"
echo "--------------------------------------------------------------------------------"
CA_REPLAY_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs/${CA_RUN_ID}:replay" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
echo "${CA_REPLAY_RESP}"
if echo "${CA_REPLAY_RESP}" | grep -q "200 OK" && echo "${CA_REPLAY_RESP}" | grep -q "\"reproduced\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/cost-allocation/runs/${CA_RUN_ID}:replay confirmed reproduced=true"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and reproduced=true"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 56] POST /api/v1/cost-allocation/runs/{id}:publish -> Publish Run"
echo "--------------------------------------------------------------------------------"
CA_PUBLISH_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs/${CA_RUN_ID}:publish" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
echo "${CA_PUBLISH_RESP}"
if echo "${CA_PUBLISH_RESP}" | grep -q "200 OK" && echo "${CA_PUBLISH_RESP}" | grep -q "\"state\":\"PUBLISHED\""; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/cost-allocation/runs/${CA_RUN_ID}:publish returned PUBLISHED"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and PUBLISHED state"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 57] POST /api/v1/cost-allocation/runs/{id}:publish -> Duplicate Publish 409"
echo "--------------------------------------------------------------------------------"
CA_REPUBLISH_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs/${CA_RUN_ID}:publish" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin")
echo "${CA_REPUBLISH_RESP}"
if echo "${CA_REPUBLISH_RESP}" | grep -q "409 Conflict"; then
    echo -e "\033[1;32m[PASS]\033[0m Second publish returned 409 Conflict as expected"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 409 Conflict on duplicate publish"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 58] POST /api/v1/cost-allocation/runs -> Reject Unknown JSON Field"
echo "--------------------------------------------------------------------------------"
CA_BAD_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cost-allocation/runs" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: system-admin" \
  -d '{"runId":"bad-run","unexpected":true}')
echo "${CA_BAD_RESP}"
if echo "${CA_BAD_RESP}" | grep -q "400 Bad Request"; then
    echo -e "\033[1;32m[PASS]\033[0m Unknown JSON field rejected with 400 Bad Request"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 400 Bad Request for unknown field"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 59] POST /api/v1/image-security/waivers -> Create Security Waiver"
echo "--------------------------------------------------------------------------------"
IMG_DIGEST="sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
IMG_TENANT="fintech-team"
IMG_EXPIRES_AT=$(date -u -d "+7 days" +"%Y-%m-%dT%H:%M:%SZ" 2>/dev/null || python3 -c "import datetime; print((datetime.datetime.utcnow()+datetime.timedelta(days=7)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
IMG_WAIVER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/waivers" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -d "{
    \"tenantId\": \"${IMG_TENANT}\",
    \"imageDigest\": \"${IMG_DIGEST}\",
    \"waiver\": {
      \"cveId\": \"CVE-2026-0001\",
      \"approvedBy\": \"sec-lead\",
      \"reason\": \"false positive in static binary\",
      \"compensatingControls\": \"distroless networkpolicy\",
      \"expiresAt\": \"${IMG_EXPIRES_AT}\"
    }
  }")
echo "${IMG_WAIVER_RESP}"
if echo "${IMG_WAIVER_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/waivers returned 201 Created"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for /api/v1/image-security/waivers"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 60] POST /api/v1/image-security/inventory -> Record Runtime Digest"
echo "--------------------------------------------------------------------------------"
IMG_INV_POST_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -d "{
    \"tenantId\": \"${IMG_TENANT}\",
    \"clusterId\": \"gke-prod-1\",
    \"namespace\": \"payments\",
    \"workloadName\": \"checkout-api\",
    \"slot\": \"CONTAINER\",
    \"imageDigest\": \"${IMG_DIGEST}\"
  }")
echo "${IMG_INV_POST_RESP}"
if echo "${IMG_INV_POST_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/inventory returned 201 Created"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for /api/v1/image-security/inventory"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 61] GET /api/v1/image-security/inventory -> List Runtime Inventory"
echo "--------------------------------------------------------------------------------"
IMG_INV_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory?tenantId=${IMG_TENANT}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
echo "${IMG_INV_GET_RESP}"
if echo "${IMG_INV_GET_RESP}" | grep -q "200 OK" && echo "${IMG_INV_GET_RESP}" | grep -q "checkout-api"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/inventory returned 200 OK with checkout-api"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and checkout-api"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 62] GET /api/v1/image-security/inventory:by-digest -> Lookup By Digest"
echo "--------------------------------------------------------------------------------"
IMG_BY_DIGEST_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory:by-digest?tenantId=${IMG_TENANT}&digest=${IMG_DIGEST}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
echo "${IMG_BY_DIGEST_RESP}"
if echo "${IMG_BY_DIGEST_RESP}" | grep -q "200 OK" && echo "${IMG_BY_DIGEST_RESP}" | grep -q "checkout-api"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/inventory:by-digest returned 200 OK with checkout-api"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and checkout-api from inventory:by-digest"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 63] POST /api/v1/image-security/scans:assess -> Assess Image Scan"
echo "--------------------------------------------------------------------------------"
IMG_ASSESS_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/scans:assess" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -d "{
    \"imageDigest\": \"${IMG_DIGEST}\",
    \"imageRepository\": \"ghcr.io/scaibu/platform-api\",
    \"tenantId\": \"${IMG_TENANT}\",
    \"namespace\": \"payments\",
    \"vulnerabilities\": []
  }")
echo "${IMG_ASSESS_RESP}"
if echo "${IMG_ASSESS_RESP}" | grep -qE "200 OK|422 Unprocessable Entity" && echo "${IMG_ASSESS_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/scans:assess returned valid verdict + X-Trace-Id"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK or 422 with X-Trace-Id for /api/v1/image-security/scans:assess"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 64] POST /api/v1/image-security/waivers -> Create Security Waiver"
echo "--------------------------------------------------------------------------------"
IMG_WAIVER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/waivers" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -d "{
    \"tenantId\": \"${IMG_TENANT}\",
    \"imageDigest\": \"${IMG_DIGEST}\",
    \"waiver\": {
      \"cveId\": \"CVE-2026-0001\",
      \"approvedBy\": \"secops-lead\",
      \"reason\": \"curl-api-verification\",
      \"compensatingControls\": \"network-policy-isolated\",
      \"expiresAt\": \"2027-01-01T00:00:00Z\"
    }
  }")
echo "${IMG_WAIVER_RESP}"
if echo "${IMG_WAIVER_RESP}" | grep -q "201 Created" && echo "${IMG_WAIVER_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/waivers returned 201 Created + X-Trace-Id"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created with X-Trace-Id for /api/v1/image-security/waivers"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 65] POST /api/v1/image-security/inventory -> Record Runtime Inventory"
echo "--------------------------------------------------------------------------------"
IMG_INV_POST_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -d "{
    \"tenantId\": \"${IMG_TENANT}\",
    \"clusterId\": \"prod-us-central1\",
    \"namespace\": \"payments\",
    \"workloadName\": \"payments-api\",
    \"slot\": \"CONTAINER\",
    \"imageDigest\": \"${IMG_DIGEST}\"
  }")
echo "${IMG_INV_POST_RESP}"
if echo "${IMG_INV_POST_RESP}" | grep -q "201 Created" && echo "${IMG_INV_POST_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/inventory returned 201 Created + X-Trace-Id"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created with X-Trace-Id for /api/v1/image-security/inventory"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 66] GET /api/v1/image-security/inventory & inventory:by-digest"
echo "--------------------------------------------------------------------------------"
IMG_INV_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory?tenantId=${IMG_TENANT}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
echo "${IMG_INV_GET_RESP}"
if echo "${IMG_INV_GET_RESP}" | grep -q "200 OK" && echo "${IMG_INV_GET_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/inventory returned 200 OK + X-Trace-Id"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with X-Trace-Id for GET /api/v1/image-security/inventory"
    exit 1
fi

IMG_DIGEST_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/inventory:by-digest?tenantId=${IMG_TENANT}&digest=${IMG_DIGEST}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
echo "${IMG_DIGEST_GET_RESP}"
if echo "${IMG_DIGEST_GET_RESP}" | grep -q "200 OK" && echo "${IMG_DIGEST_GET_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/inventory:by-digest returned 200 OK + X-Trace-Id"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with X-Trace-Id for GET /api/v1/image-security/inventory:by-digest"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 67] GET /api/v1/image-security/backends -> List Scanner Backends"
echo "--------------------------------------------------------------------------------"
IMG_BACKENDS_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/backends" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
if echo "${IMG_BACKENDS_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/backends returned 200 OK"
else
    echo "${IMG_BACKENDS_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GET /api/v1/image-security/backends"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 68] POST & GET /api/v1/image-security/vex -> Record & List VEX"
echo "--------------------------------------------------------------------------------"
IMG_VEX_POST_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/vex" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -H "Idempotency-Key: idem-vex-$(date +%s%N)" \
  -d "{\"tenantId\":\"${IMG_TENANT}\",\"vex\":{\"cveId\":\"CVE-2026-0001\",\"targetDigest\":\"${IMG_DIGEST}\",\"approvedBy\":\"sec-lead\",\"status\":\"not_affected\",\"justification\":\"vulnerable_code_not_in_execute_path\"}}")
if echo "${IMG_VEX_POST_RESP}" | grep -qE "200 OK|201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/vex succeeded"
else
    echo "${IMG_VEX_POST_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200/201 for POST /api/v1/image-security/vex"
    exit 1
fi

IMG_VEX_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/vex?tenantId=${IMG_TENANT}&digest=${IMG_DIGEST}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${IMG_TENANT}")
if echo "${IMG_VEX_GET_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/image-security/vex returned 200 OK"
else
    echo "${IMG_VEX_GET_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GET /api/v1/image-security/vex"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 69] POST /api/v1/image-security/quarantine -> Quarantine Digest"
echo "--------------------------------------------------------------------------------"
IMG_QUARANTINE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/quarantine" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -H "Idempotency-Key: idem-quar-$(date +%s%N)" \
  -d "{\"tenantId\":\"${IMG_TENANT}\",\"imageDigest\":\"${IMG_DIGEST}\",\"reason\":\"critical cve\",\"revokedBy\":\"sec-lead\"}")
if echo "${IMG_QUARANTINE_RESP}" | grep -qE "200 OK|201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/quarantine succeeded"
else
    echo "${IMG_QUARANTINE_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200/201 for POST /api/v1/image-security/quarantine"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 70] POST /api/v1/image-security/rescans:trigger -> Trigger Rescan"
echo "--------------------------------------------------------------------------------"
IMG_RESCAN_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/rescans:trigger?tenantId=${IMG_TENANT}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -H "Idempotency-Key: idem-rescan-$(date +%s%N)" \
  -d "{\"tenantId\":\"${IMG_TENANT}\",\"imageDigest\":\"${IMG_DIGEST}\"}")
if echo "${IMG_RESCAN_RESP}" | grep -qE "200 OK|202 Accepted"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/rescans:trigger succeeded"
else
    echo "${IMG_RESCAN_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200/202 for POST /api/v1/image-security/rescans:trigger"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 71] POST /api/v1/image-security/scans:self-hosted -> Trivy Mode"
echo "--------------------------------------------------------------------------------"
IMG_SH_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/scans:self-hosted" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -H "Idempotency-Key: idem-sh-$(date +%s%N)" \
  -d "{\"tenantId\":\"${IMG_TENANT}\",\"namespace\":\"payments\",\"imageRepository\":\"ghcr.io/idp/checkout:1.0.0\",\"imageDigest\":\"${IMG_DIGEST}\"}")
if echo "${IMG_SH_RESP}" | grep -qE "200 OK|422 Unprocessable Entity|503 Service Unavailable"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/scans:self-hosted returned valid response"
else
    echo "${IMG_SH_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Unexpected response for POST /api/v1/image-security/scans:self-hosted"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 72] POST /api/v1/image-security/scans:cloud-gcp -> GCP Mode"
echo "--------------------------------------------------------------------------------"
IMG_GCP_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/image-security/scans:cloud-gcp" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: ${IMG_TENANT}" \
  -H "Idempotency-Key: idem-gcp-$(date +%s%N)" \
  -d "{\"tenantId\":\"${IMG_TENANT}\",\"namespace\":\"payments\",\"imageRepository\":\"us-central1-docker.pkg.dev/idp/repo/checkout:1.0.0\",\"imageDigest\":\"${IMG_DIGEST}\"}")
if echo "${IMG_GCP_RESP}" | grep -qE "200 OK|422 Unprocessable Entity|503 Service Unavailable"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/image-security/scans:cloud-gcp returned valid response"
else
    echo "${IMG_GCP_RESP}"
    echo -e "\033[1;31m[FAIL]\033[0m Unexpected response for POST /api/v1/image-security/scans:cloud-gcp"
    exit 1
fi

OTHER_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "tenant-other-curl" "other-admin")"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${OTHER_TOKEN}" "tenant-other-curl" GET "/api/v1/cost-allocation/runs/${CA_RUN_ID}" "403|404"
