#!/usr/bin/env bash
if curl --noproxy "*" -s "http://127.0.0.1:8080/healthz" | grep -q "alive"; then
    echo ""
    echo "--------------------------------------------------------------------------------"
    echo "[K8S CURL TEST] Verifying Cost Allocation against Kubernetes (127.0.0.1:8080)"
    echo "--------------------------------------------------------------------------------"
    K8S_BOOTSTRAP="${K8S_BOOTSTRAP_SECRET:-platform-dev-bootstrap-secret-32bytes}"
    K8S_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:8080/api/v1/auth/token" \
      -H "Content-Type: application/json" \
      -H "X-Bootstrap-Secret: ${K8S_BOOTSTRAP}" \
      -d '{"subjectId":"k8s-curl-verifier","tenantId":"system-admin","roles":["PlatformAdmin"],"ttlSeconds":300}')
    K8S_TOKEN=$(echo "${K8S_TOKEN_RESP}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4)
    if [[ -z "${K8S_TOKEN}" ]]; then
        echo "${K8S_TOKEN_RESP}"
        echo -e "\033[1;31m[FAIL]\033[0m Failed to issue JWT token from Kubernetes platform-api on 127.0.0.1:8080"
        exit 1
    fi
    K8S_RUN_ID="k8s-ca-run-$(date +%s%N)"
    K8S_CA_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:8080/api/v1/cost-allocation/runs" \
      -H "Authorization: Bearer ${K8S_TOKEN}" \
      -H "Content-Type: application/json" \
      -H "X-Tenant-Id: system-admin" \
      -d "{
        \"runId\": \"${K8S_RUN_ID}\",
        \"invoiceMonth\": \"2026-10\",
        \"source\": \"EXPORT\",
        \"lines\": [
          {\"id\":\"l1\",\"usageMonth\":\"2026-10\",\"invoiceMonth\":\"2026-10\",\"projectId\":\"p-shared\",\"costType\":\"NODE_COMPUTE\",\"namespace\":\"orders-prod\",\"costMinor\":\"10000\",\"creditsMinor\":\"0\",\"currency\":\"USD\"}
        ],
        \"requests\": [
          {\"namespace\":\"orders-prod\",\"tenantId\":\"t-orders\",\"serviceId\":\"orders\",\"costCenter\":\"cc-orders\",\"weight\":\"1\"}
        ],
        \"projects\": [],
        \"ruleSets\": [
          {\"version\":\"v1\",\"effectiveFrom\":\"2026-01\",\"basis\":\"REQUESTS\",\"idleSpread\":\"BY_REQUEST_SHARE\"}
        ],
        \"invoice\": {\"invoiceMonth\":\"2026-10\",\"netMinor\":\"10000\",\"currency\":\"USD\"},
        \"catalog\": {\"owners\":[\"t-orders\"],\"costCenters\":[\"cc-orders\"]},
        \"platformCostCenter\": \"cc-platform\"
      }")
    echo "${K8S_CA_RESP}"
    if echo "${K8S_CA_RESP}" | grep -q "201 Created" && echo "${K8S_CA_RESP}" | grep -q "\"state\":\"RECONCILED\""; then
        echo -e "\033[1;32m[PASS]\033[0m Kubernetes POST /api/v1/cost-allocation/runs returned 201 Created"
    else
        echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created from Kubernetes platform-api"
        exit 1
    fi
    K8S_CLUSTERS_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:8080/api/v1/clusters" \
      -H "Authorization: Bearer ${K8S_TOKEN}" \
      -H "X-Tenant-Id: system-admin")
    echo "${K8S_CLUSTERS_RESP}"
    if echo "${K8S_CLUSTERS_RESP}" | grep -q "200 OK"; then
        echo -e "\033[1;32m[PASS]\033[0m Kubernetes GET /api/v1/clusters returned 200 OK"
    else
        echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK from Kubernetes GET /api/v1/clusters"
        exit 1
    fi
    cleanup_ca_test_data
    echo -e "\033[1;32m[PASS]\033[0m Cleaned up generated cost-allocation test data from PostgreSQL"

    echo ""
    echo "--------------------------------------------------------------------------------"
    echo "[K8S CURL TEST] Verifying Environment Management against Kubernetes (127.0.0.1:8080)"
    echo "--------------------------------------------------------------------------------"
    API_BASE="http://127.0.0.1:8080" RBAC_BOOTSTRAP_SECRET="${K8S_BOOTSTRAP}" \
      bash "${SCRIPT_DIR}/features/environment-management.curl.sh"
    cleanup_em_test_data
fi
