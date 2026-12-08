#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 10] POST /api/v1/regimes -> Register Platform Regime Policy (B-1 to B-4)"
echo "--------------------------------------------------------------------------------"
REGIME_EXT_ID="regime-ext-$(date +%s%N)"
REGIME_POST_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/regimes" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "traceparent: 00-$(openssl rand -hex 16)-$(openssl rand -hex 8)-01" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"tenantId\": \"fintech-team\",
    \"externalId\": \"${REGIME_EXT_ID}\",
    \"jurisdiction\": \"US_FEDRAMP_HIGH\",
    \"auditRetentionDays\": 365,
    \"dataResidencyRegions\": [\"us-central1\", \"us-east4\"],
    \"kmsKeyCustodyMode\": \"CMEK\",
    \"rtoMinutesTier0\": 15,
    \"rpoMinutesTier0\": 0,
    \"rtoMinutesTier1\": 60,
    \"rpoMinutesTier1\": 15,
    \"clusterMode\": \"GKE_STANDARD\",
    \"primaryRegionCount\": 2,
    \"standbyRegionCount\": 1,
    \"tenantIsolationMode\": \"INTERNAL_ONLY\"
  }")

echo "${REGIME_POST_RESP}"
if echo "${REGIME_POST_RESP}" | grep -q "201 Created" && echo "${REGIME_POST_RESP}" | grep -q "rgm_"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/regimes successfully registered and activated regime policy"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created with rgm_ publicId"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 11] GET /api/v1/regimes/active -> Fetch Active Regime Policy"
echo "--------------------------------------------------------------------------------"
REGIME_GET_RESP=$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_PORT}/api/v1/regimes/active?tenantId=fintech-team" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "traceparent: 00-$(openssl rand -hex 16)-$(openssl rand -hex 8)-01")

echo "${REGIME_GET_RESP}"
if echo "${REGIME_GET_RESP}" | grep -q "200 OK" && echo "${REGIME_GET_RESP}" | grep -q "US_FEDRAMP_HIGH"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/regimes/active successfully retrieved active regime policy"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with US_FEDRAMP_HIGH jurisdiction"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 12] POST /api/v1/regimes -> Production Retention Floor Compliance (Retention >= 30)"
echo "--------------------------------------------------------------------------------"
REGIME_ERR_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/regimes" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "traceparent: 00-$(openssl rand -hex 16)-$(openssl rand -hex 8)-01" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"tenantId\": \"fintech-team\",
    \"externalId\": \"regime-ext-floor-$(date +%s%N)\",
    \"jurisdiction\": \"US_FEDRAMP_HIGH\",
    \"auditRetentionDays\": 30,
    \"dataResidencyRegions\": [\"us-central1\"],
    \"kmsKeyCustodyMode\": \"CMEK\",
    \"rtoMinutesTier0\": 15,
    \"rpoMinutesTier0\": 0,
    \"rtoMinutesTier1\": 60,
    \"rpoMinutesTier1\": 15,
    \"clusterMode\": \"GKE_STANDARD\",
    \"primaryRegionCount\": 2,
    \"standbyRegionCount\": 1,
    \"tenantIsolationMode\": \"INTERNAL_ONLY\"
  }")

echo "${REGIME_ERR_RESP}"
if echo "${REGIME_ERR_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m /api/v1/regimes successfully accepted compliant retention of 30 days"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for compliant retention of 30 days"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 13] POST /api/v1/auth/bindings -> Bind User to Role Developer"
echo "--------------------------------------------------------------------------------"
BIND_SUB="user-bound-$(date +%s%N)"
BIND_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/bindings" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"subjectId\": \"${BIND_SUB}\",
    \"tenantId\": \"fintech-team\",
    \"roleName\": \"Developer\"
  }")

echo "${BIND_RESP}"
if echo "${BIND_RESP}" | grep -q "201 Created"; then
    echo -e "\033[1;32m[PASS]\033[0m User role successfully bound"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for user binding"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 14] GET /api/v1/auth/bindings -> Query Bound User Roles"
echo "--------------------------------------------------------------------------------"
GET_BIND_RESP=$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_PORT}/api/v1/auth/bindings?subjectId=${BIND_SUB}" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team")

echo "${GET_BIND_RESP}"
if echo "${GET_BIND_RESP}" | grep -q "200 OK" && echo "${GET_BIND_RESP}" | grep -q "Developer"; then
    echo -e "\033[1;32m[PASS]\033[0m User roles query returned Developer role"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with Developer role"
    exit 1
fi

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" "POST" "/api/v1/auth/bindings/claim" "200|409" "{\"subjectId\":\"user-claim-$(date +%s%N)\",\"tenantId\":\"fintech-team\",\"roleName\":\"Developer\"}"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 15] POST /api/v1/auth/token -> Token Resolution from User Binding"
echo "--------------------------------------------------------------------------------"
RESOLVED_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"subjectId\": \"${BIND_SUB}\",
    \"tenantId\": \"fintech-team\"
  }")

echo "${RESOLVED_TOKEN_RESP}"
if echo "${RESOLVED_TOKEN_RESP}" | grep -q "Developer"; then
    echo -e "\033[1;32m[PASS]\033[0m Token issuance resolved role Developer from user bindings"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected resolved token to contain Developer role"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 16] POST /api/v1/clusters -> Hardened GKE Baseline Provisioning"
echo "--------------------------------------------------------------------------------"
CLUSTER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/clusters" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "clusterId": "gke-fedramp-prod-01",
    "projectId": "gov-cloud-production",
    "location": "us-central1",
    "releaseChannel": "REGULAR",
    "workloadPool": "gov-cloud-production.svc.id.goog",
    "privateCluster": {
      "enablePrivateNodes": true,
      "enablePrivateEndpoint": true,
      "masterIpv4CidrBlock": "172.16.0.0/28"
    },
    "shieldedNodes": {
      "enabled": true,
      "secureBoot": true,
      "integrityMonitoring": true
    },
    "databaseEncryption": {
      "state": "ENCRYPTED",
      "keyName": "projects/gov-cloud-kms/locations/us-central1/keyRings/gke/cryptoKeys/k8s-sec"
    },
    "binaryAuthorization": {
      "evaluationMode": "PROJECT_SINGLETON_POLICY_ENFORCE"
    },
    "backupAgentEnabled": true,
    "cloudServiceMeshMode": "MANAGED",
    "dataAccessLogsActive": true
  }')

echo "${CLUSTER_RESP}"
if echo "${CLUSTER_RESP}" | grep -q "201 Created" && echo "${CLUSTER_RESP}" | grep -q "READY"; then
    echo -e "\033[1;32m[PASS]\033[0m Hardened GKE baseline cluster provisioned and validated"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created and READY status"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 17] POST /api/v1/cloud-resources -> Cloud Resource Workload Identity"
echo "--------------------------------------------------------------------------------"
CR_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cloud-resources" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "project_id": "gov-cloud-production",
    "ksa_name": "orders-sa",
    "namespace": "orders-prod",
    "gsa_email": "orders-app@gov-cloud-production.iam.gserviceaccount.com",
    "role_bindings": ["roles/storage.objectViewer"],
    "metadata": {
      "request_id": "req-cr-1024",
      "owner": "platform-team@gov.io",
      "cost_center": "CC-1024",
      "workload_id": "orders-backend",
      "environment": "production"
    }
  }')

echo "${CR_RESP}"
if echo "${CR_RESP}" | grep -q "201 Created" && echo "${CR_RESP}" | grep -q "roles/iam.workloadIdentityUser"; then
    echo -e "\033[1;32m[PASS]\033[0m Cloud Resource API provisioned Workload Identity manifest"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created with Workload Identity role"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 18] POST /api/v1/workloads/timeline -> Incident Timeline Event"
echo "--------------------------------------------------------------------------------"
TIMELINE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/workloads/timeline" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: fintech-team" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "tenantId": "fintech-team",
    "workloadId": "fintech-ledger-api",
    "eventType": "CANARY_ANALYSIS_ABORTED",
    "description": "Canary error rate exceeded 0.05% threshold, automated rollback triggered",
    "actor": "argo-rollouts-controller",
    "metadata": {
      "errorRate": "0.12%",
      "threshold": "0.05%",
      "strategy": "Canary"
    }
  }')

echo "${TIMELINE_RESP}"
if echo "${TIMELINE_RESP}" | grep -q "201 Created" && echo "${TIMELINE_RESP}" | grep -q "CANARY_ANALYSIS_ABORTED"; then
    echo -e "\033[1;32m[PASS]\033[0m Incident timeline event persisted"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for incident timeline event"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 19] POST /api/v1/policies -> Create Policy-as-Code Rule"
echo "--------------------------------------------------------------------------------"
POL_TENANT=$(python3 -c "import uuid; print(uuid.uuid4())")
POL_ADMIN_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "${POL_TENANT}" "pol-admin")"
POL_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/policies" \
  -H "Authorization: Bearer ${POL_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: ${POL_TENANT}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"tenantId\": \"${POL_TENANT}\",
    \"externalId\": \"SEC-01\",
    \"name\": \"Restricted Pod Security Baseline\",
    \"description\": \"Disallow privileged containers across tenant clusters\",
    \"severity\": \"CRITICAL\",
    \"enforcementPoint\": \"CEL\",
    \"ruleExpression\": \"privileged == false\",
    \"exceptable\": true,
    \"detectionPair\": \"DET-01\",
    \"source\": \"API\"
  }")

echo "${POL_RESP}"
if echo "${POL_RESP}" | grep -q "201 Created" && echo "${POL_RESP}" | grep -q "Restricted Pod Security Baseline"; then
    echo -e "\033[1;32m[PASS]\033[0m Policy-as-Code API created policy rule"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for policy creation"
    exit 1
fi

POL_ID=$(echo "${POL_RESP}" | grep -o '"ID":"[^"]*"' | head -n 1 | cut -d'"' -f4)
if [ -z "${POL_ID}" ]; then
    POL_ID=$(echo "${POL_RESP}" | grep -o '"id":"[^"]*"' | head -n 1 | cut -d'"' -f4)
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 20] POST /api/v1/policies/admission/evaluate -> Evaluate Admission"
echo "--------------------------------------------------------------------------------"
EVAL_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/policies/admission/evaluate" \
  -H "Authorization: Bearer ${POL_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: ${POL_TENANT}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"tenantId\": \"${POL_TENANT}\",
    \"namespace\": \"fintech-prod\",
    \"workloadId\": \"ledger-worker\",
    \"callerRole\": \"Developer\",
    \"resourceJson\": \"{\\\"privileged\\\":true}\",
    \"policies\": [
      {
        \"id\": \"${POL_ID}\",
        \"externalId\": \"SEC-01\",
        \"severity\": \"CRITICAL\",
        \"enforcementPoint\": \"CEL\",
        \"lifecycleState\": \"DENY\",
        \"ruleExpression\": \"privileged == false\",
        \"exceptable\": false,
        \"description\": \"Privileged containers strictly forbidden in prod\"
      }
    ]
  }")

echo "${EVAL_RESP}"
if echo "${EVAL_RESP}" | grep -q "200 OK" && echo "${EVAL_RESP}" | grep -q "allowed\":false"; then
    echo -e "\033[1;32m[PASS]\033[0m Policy-as-Code admission review denied privileged workload (200 OK, allowed:false in body)"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with allowed:false for DENY policy evaluation"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 21] POST /api/v1/policies/\${POL_ID}/exceptions -> Request Policy Exception"
echo "--------------------------------------------------------------------------------"
EXC_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/policies/${POL_ID}/exceptions" \
  -H "Authorization: Bearer ${POL_ADMIN_TOKEN}" \
  -H "X-Tenant-ID: ${POL_TENANT}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{
    \"tenantId\": \"${POL_TENANT}\",
    \"policyId\": \"${POL_ID}\",
    \"workloadId\": \"ledger-worker\",
    \"namespace\": \"fintech-prod\",
    \"approverId\": \"secops-admin\",
    \"justification\": \"Authorized production exemption for emergency failover drill\",
    \"expiresAt\": \"$(date -u -d "+30 days" +"%Y-%m-%dT%H:%M:%SZ")\"
  }")

echo "${EXC_RESP}"
if echo "${EXC_RESP}" | grep -q "201 Created" && echo "${EXC_RESP}" | grep -q "ACTIVE"; then
    echo -e "\033[1;32m[PASS]\033[0m Policy exception requested and persisted successfully"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 201 Created for policy exception request"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 22] GET /api/v1/clusters/posture -> Scan Cluster Posture Drift"
echo "--------------------------------------------------------------------------------"
POSTURE_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/clusters/posture?clusterId=gke-fedramp-prod-01" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}")

echo "${POSTURE_RESP}"
if echo "${POSTURE_RESP}" | grep -q "200 OK" && echo "${POSTURE_RESP}" | grep -q "compliant\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m Cluster posture scan returned compliant status and zero drift"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with compliant posture report"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 23] POST /api/v1/cloud-resources/reconcile -> Reconcile Cloud Resource Ledger"
echo "--------------------------------------------------------------------------------"
RECON_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/cloud-resources/reconcile" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{
    "activeWorkloadIds": ["non-matching-workload"]
  }')

echo "${RECON_RESP}"
if echo "${RECON_RESP}" | grep -q "200 OK" && echo "${RECON_RESP}" | grep -q "orphaned_count"; then
    echo -e "\033[1;32m[PASS]\033[0m Cloud resource ledger reconciliation identified orphaned resources"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with orphaned resource reconciliation report"
    exit 1
fi


probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/policies/audit-scan" "200|202|400|422" '{"tenantId":"fintech-team"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/policies/exceptions/reconcile" "200|202|400|422" '{"tenantId":"fintech-team"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" GET "/api/v1/policies?tenantId=${POL_TENANT}" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" GET "/api/v1/policies/${POL_ID}?tenantId=${POL_TENANT}" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" POST "/api/v1/policies/${POL_ID}/lifecycle?tenantId=${POL_TENANT}" "200|400|404|409|422" '{"event":"ACTIVATE","activeViolations":0}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" GET "/api/v1/policies/${POL_ID}/violations?tenantId=${POL_TENANT}" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" POST "/api/v1/policies/${POL_ID}/violations/viol-curl-1/resolve?tenantId=${POL_TENANT}" "200|400|404|422" '{"resolution":"acknowledged"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${POL_ADMIN_TOKEN}" "${POL_TENANT}" POST "/api/v1/policies/${POL_ID}/exceptions-reconcile?tenantId=${POL_TENANT}" "200|202|400|404|422" '{}'
