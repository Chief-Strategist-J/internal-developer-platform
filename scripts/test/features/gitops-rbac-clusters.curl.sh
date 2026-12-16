#!/usr/bin/env bash
GITOPS_TENANT_ID="${GITOPS_TENANT_ID:-tenant-gitops-curl-$(date +%s)}"
GITOPS_ADMIN_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "${GITOPS_TENANT_ID}" "gitops-admin")"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/modules" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/runs" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/resources" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/cost" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/savings" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/drift" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/settings" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/modules/unknown/versions/unknown/price" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/runs/unknown" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" GET "/api/v1/iac/runs/unknown/events" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/requests:plan" "400" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/requests" "400" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/runs/unknown:approve" "400|404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/runs/unknown:cancel" "400|404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" PATCH "/api/v1/iac/resources/unknown" "400|404|428" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" DELETE "/api/v1/iac/resources/unknown" "400|404|428"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/savings/unknown:accept" "400|404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" POST "/api/v1/iac/drift/unknown:resolve" "400|404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID}" PUT "/api/v1/iac/settings" "400|428" '{}'
GITOPS_REC_ID="rec-curl-$(date +%s)"
GITOPS_IDEM_KEY="idem-curl-$(date +%s)"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 37] POST /api/v1/reconciliations -> Trigger GitOps Sync with W3C Trace"
echo "--------------------------------------------------------------------------------"
GITOPS_SYNC_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/reconciliations" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}" \
  -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" \
  -d "{
    \"id\": \"${GITOPS_REC_ID}\",
    \"tenantId\": \"${GITOPS_TENANT_ID}\",
    \"serviceId\": \"svc-gitops-curl\",
    \"appName\": \"orders-dev\",
    \"targetRevision\": \"main\",
    \"projectEnforcesSig\": true,
    \"commitSigned\": true,
    \"allowedSigningKey\": true,
    \"roleReviewed\": true,
    \"inAllowWindow\": true,
    \"idempotencyKey\": \"${GITOPS_IDEM_KEY}\"
  }")

echo "${GITOPS_SYNC_RESP}"
if echo "${GITOPS_SYNC_RESP}" | grep -q "202 Accepted" && echo "${GITOPS_SYNC_RESP}" | grep -qi "X-Trace-Id: 4bf92f3577b34da6a3ce929d0e0e4736"; then
    echo -e "\033[1;32m[PASS]\033[0m Successfully triggered GitOps reconciliation with W3C trace propagation"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 202 Accepted and X-Trace-Id propagation for GitOps sync"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 38] GET /api/v1/reconciliations/{id} -> Query Reconciliation Record"
echo "--------------------------------------------------------------------------------"
GITOPS_GET_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/reconciliations/${GITOPS_REC_ID}" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}")

echo "${GITOPS_GET_RESP}"
if echo "${GITOPS_GET_RESP}" | grep -q "200 OK" && echo "${GITOPS_GET_RESP}" | grep -q "${GITOPS_REC_ID}"; then
    echo -e "\033[1;32m[PASS]\033[0m Successfully retrieved GitOps reconciliation record"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GitOps reconciliation lookup"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 39] GET /api/v1/reconciliations/{id}/diff -> Inspect Drift Diff"
echo "--------------------------------------------------------------------------------"
GITOPS_DIFF_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/reconciliations/${GITOPS_REC_ID}/diff" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}")

echo "${GITOPS_DIFF_RESP}"
if echo "${GITOPS_DIFF_RESP}" | grep -q "200 OK" && echo "${GITOPS_DIFF_RESP}" | grep -q "orders-dev"; then
    echo -e "\033[1;32m[PASS]\033[0m Successfully inspected GitOps drift diff"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GitOps drift diff"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 40] POST /api/v1/reconciliations -> Invalid Payload Returns 400"
echo "--------------------------------------------------------------------------------"
GITOPS_ERR_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/reconciliations" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}" \
  -d "{\"appName\":\"\"}")

echo "${GITOPS_ERR_RESP}"
if echo "${GITOPS_ERR_RESP}" | grep -q "400 Bad Request" && echo "${GITOPS_ERR_RESP}" | grep -qi "X-Trace-Id:"; then
    echo -e "\033[1;32m[PASS]\033[0m Rejected invalid GitOps sync payload with 400 and X-Trace-Id"
    GITOPS_ERR_TRACE=$(echo "${GITOPS_ERR_RESP}" | grep -i '^x-trace-id:' | awk '{print $2}' | tr -d '\r')
    expect_error_span "${GITOPS_ERR_TRACE}" "gitops.reconciliation.trigger" "must match alphanumeric identifier format"
    expect_span_attr "${GITOPS_ERR_TRACE}" "gitops.reconciliation.trigger" "app.error_class" "client"
    expect_span_attr "${GITOPS_ERR_TRACE}" "gitops.reconciliation.trigger" "app.status_code" "400"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 400 Bad Request with X-Trace-Id for invalid GitOps sync payload"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 41] PUT & GET /api/v1/gitops/secrets/config -> Secret Mechanism"
echo "--------------------------------------------------------------------------------"
GITOPS_SEC_PUT=$(curl --noproxy "*" -s -i -X PUT "http://127.0.0.1:${CLI_PORT}/api/v1/gitops/secrets/config" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}" \
  -d "{
    \"tenantId\": \"${GITOPS_TENANT_ID}\",
    \"mechanism\": \"SEALED_SECRETS\",
    \"clusterScope\": \"namespace\",
    \"encryptionKeyRef\": \"sealed-secrets-key\",
    \"enabled\": true
  }")

echo "${GITOPS_SEC_PUT}"
if echo "${GITOPS_SEC_PUT}" | grep -q "200 OK" && echo "${GITOPS_SEC_PUT}" | grep -q "SEALED_SECRETS"; then
    echo -e "\033[1;32m[PASS]\033[0m Configured GitOps secret mechanism"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GitOps secret mechanism configuration"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 42] GET /api/v1/gitops/secrets/config -> Fetch Secret Mechanism"
echo "--------------------------------------------------------------------------------"
GITOPS_SEC_GET=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/gitops/secrets/config" \
  -H "Authorization: Bearer ${GITOPS_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}")

echo "${GITOPS_SEC_GET}"
if echo "${GITOPS_SEC_GET}" | grep -q "200 OK" && echo "${GITOPS_SEC_GET}" | grep -q "SEALED_SECRETS"; then
    echo -e "\033[1;32m[PASS]\033[0m Retrieved GitOps secret mechanism config"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GitOps secret mechanism retrieval"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 43] POST /api/v1/webhooks/gitops -> Ingest GitOps Webhook"
echo "--------------------------------------------------------------------------------"
GITOPS_WH_BODY='{"repositoryUrl":"https://github.com/org/orders-repo.git","branch":"main","commitSha":"deadbeef1234"}'
GITOPS_WH_SIG=$(printf '%s' "${GITOPS_WH_BODY}" | openssl dgst -sha256 -hmac "${GITOPS_WEBHOOK_SECRET}" | awk '{print $NF}')
GITOPS_WH_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/webhooks/gitops" \
  -H "Content-Type: application/json" \
  -H "X-Hub-Signature-256: sha256=${GITOPS_WH_SIG}" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: ${GITOPS_TENANT_ID}" \
  -d "${GITOPS_WH_BODY}")

echo "${GITOPS_WH_RESP}"
if echo "${GITOPS_WH_RESP}" | grep -q "200 OK" && echo "${GITOPS_WH_RESP}" | grep -q "\"accepted\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m Accepted GitOps webhook ingress"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GitOps webhook ingress"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 44] POST /api/v1/rbac/authorize -> Contextual RBAC Authorization"
echo "--------------------------------------------------------------------------------"
RBAC_AUTH_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/authorize" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{
    \"targetTenantId\": \"fintech-team\",
    \"resource\": \"services\",
    \"action\": \"read\"
  }")

echo "${RBAC_AUTH_RESP}"
if echo "${RBAC_AUTH_RESP}" | grep -q "200 OK" && echo "${RBAC_AUTH_RESP}" | grep -q "\"granted\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m Contextual RBAC authorization granted"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and granted=true for /api/v1/rbac/authorize"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 45] POST /api/v1/rbac/roles/validate-hierarchy -> DAG Validation"
echo "--------------------------------------------------------------------------------"
RBAC_DAG_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/roles/validate-hierarchy" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{\"edges\":{\"PlatformAdmin\":[\"Developer\"],\"Developer\":[\"Viewer\"]}}")

echo "${RBAC_DAG_RESP}"
if echo "${RBAC_DAG_RESP}" | grep -q "200 OK" && echo "${RBAC_DAG_RESP}" | grep -q "\"valid\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m Validated acyclic RBAC role hierarchy DAG"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and valid=true for /api/v1/rbac/roles/validate-hierarchy"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 46] POST /api/v1/rbac/sidecar/evaluate -> Sidecar PDP Fallback"
echo "--------------------------------------------------------------------------------"
RBAC_SIDECAR_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/sidecar/evaluate" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{\"subject\":{\"id\":\"usr_admin\",\"tenantId\":\"fintech-team\",\"roles\":[\"PlatformAdmin\"]},\"targetTenantId\":\"fintech-team\",\"resource\":\"auth\",\"action\":\"read\",\"targetEnvironment\":\"development\"}")
echo "${RBAC_SIDECAR_RESP}"
if echo "${RBAC_SIDECAR_RESP}" | grep -q "200 OK" && echo "${RBAC_SIDECAR_RESP}" | grep -q "\"granted\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m Sidecar PDP evaluate returned granted=true"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and granted=true for /api/v1/rbac/sidecar/evaluate"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 47] POST /api/v1/rbac/least-privilege/analyze -> Least Privilege"
echo "--------------------------------------------------------------------------------"
RBAC_LP_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/least-privilege/analyze" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{\"roles\":{\"Developer\":[{\"resource\":\"deployments\",\"action\":\"read\"},{\"resource\":\"secrets\",\"action\":\"delete\"}]},\"usage\":[{\"role\":\"Developer\",\"resource\":\"deployments\",\"action\":\"read\",\"lastUsedAt\":\"2026-11-26T00:00:00Z\",\"hitCount\":5}],\"staleHours\":24}")
echo "${RBAC_LP_RESP}"
if echo "${RBAC_LP_RESP}" | grep -q "200 OK" && echo "${RBAC_LP_RESP}" | grep -q "\"findings\""; then
    echo -e "\033[1;32m[PASS]\033[0m Least-privilege analyze returned findings"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and findings for /api/v1/rbac/least-privilege/analyze"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 48] POST /api/v1/rbac/least-privilege/prune -> Prune Unused Perms"
echo "--------------------------------------------------------------------------------"
RBAC_PRUNE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/least-privilege/prune" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{\"roles\":{\"Developer\":[{\"resource\":\"deployments\",\"action\":\"read\"},{\"resource\":\"secrets\",\"action\":\"delete\"}]},\"usage\":[{\"role\":\"Developer\",\"resource\":\"deployments\",\"action\":\"read\",\"lastUsedAt\":\"2026-11-26T00:00:00Z\",\"hitCount\":5}],\"staleHours\":24}")
echo "${RBAC_PRUNE_RESP}"
if echo "${RBAC_PRUNE_RESP}" | grep -q "200 OK" && echo "${RBAC_PRUNE_RESP}" | grep -q "\"prunedRoles\""; then
    echo -e "\033[1;32m[PASS]\033[0m Least-privilege prune returned prunedRoles"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and prunedRoles for /api/v1/rbac/least-privilege/prune"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 49] POST /api/v1/rbac/ebpf/enforce -> eBPF Hook Enforcement"
echo "--------------------------------------------------------------------------------"
RBAC_EBPF_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/rbac/ebpf/enforce" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -H "X-Tenant-Id: fintech-team" \
  -d "{\"event\":{\"workloadId\":\"wk-1\",\"namespace\":\"fintech-team\",\"syscall\":\"read\",\"targetPath\":\"/app/config.yaml\",\"uid\":1000},\"policy\":{\"allowedSyscalls\":[\"read\"],\"deniedPaths\":[\"/etc/shadow\"],\"enforce\":true}}")
echo "${RBAC_EBPF_RESP}"
if echo "${RBAC_EBPF_RESP}" | grep -q "200 OK" && echo "${RBAC_EBPF_RESP}" | grep -q "\"allowed\":true"; then
    echo -e "\033[1;32m[PASS]\033[0m eBPF hook enforcement permitted allowed syscall"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK and allowed=true for /api/v1/rbac/ebpf/enforce"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 50] GET /api/v1/clusters -> Fetch Provisioned Cluster"
echo "--------------------------------------------------------------------------------"
GET_CLUSTER_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/clusters?clusterId=gke-fedramp-prod-01" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team")
echo "${GET_CLUSTER_RESP}"
if echo "${GET_CLUSTER_RESP}" | grep -q "200 OK" && echo "${GET_CLUSTER_RESP}" | grep -q "gke-fedramp-prod-01"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/clusters returned provisioned cluster"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with gke-fedramp-prod-01"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 50b] GET /api/v1/clusters -> List Clusters Without clusterId"
echo "--------------------------------------------------------------------------------"
LIST_CLUSTERS_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/clusters" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team")
echo "${LIST_CLUSTERS_RESP}"
if echo "${LIST_CLUSTERS_RESP}" | grep -q "200 OK"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/clusters without clusterId returned 200 OK"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK for GET /api/v1/clusters"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 51] GET /api/v1/clusters -> Non-Existent Cluster Returns 404"
echo "--------------------------------------------------------------------------------"
MISS_CLUSTER_RESP=$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/clusters?clusterId=nonexistent-cluster-999" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team")
echo "${MISS_CLUSTER_RESP}"
if echo "${MISS_CLUSTER_RESP}" | grep -q "404 Not Found"; then
    echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/clusters returned 404 Not Found for missing cluster"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 404 Not Found for missing cluster"
    exit 1
fi

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST 52] POST /api/v1/clusters -> Malformed Payload Returns 400"
echo "--------------------------------------------------------------------------------"
BAD_CLUSTER_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/clusters" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "X-Tenant-Id: fintech-team" \
  -d '{"clusterId":""}')
echo "${BAD_CLUSTER_RESP}"
if echo "${BAD_CLUSTER_RESP}" | grep -q "400 Bad Request"; then
    echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/clusters rejected invalid payload with 400 Bad Request"
else
    echo -e "\033[1;31m[FAIL]\033[0m Expected 400 Bad Request for invalid cluster payload"
    exit 1
fi


probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID:-fintech-team}" POST "/api/v1/gitops/secrets/validate" "200|400|422" "{\"tenantId\":\"${GITOPS_TENANT_ID:-fintech-team}\",\"manifests\":[{\"kind\":\"ExternalSecret\",\"name\":\"db-creds\",\"namespace\":\"payments\",\"secretStoreRef\":\"gcp-sm\",\"remoteKeyRef\":\"db-pass\"}]}"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${GITOPS_ADMIN_TOKEN}" "${GITOPS_TENANT_ID:-fintech-team}" POST "/api/v1/gitops/fleet/rollout" "200|202|400|422" "{\"tenantId\":\"${GITOPS_TENANT_ID:-fintech-team}\",\"application\":\"orders-app\",\"waves\":[{\"name\":\"canary\",\"targets\":[\"dev-us-c1\"]}]}"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/auth/jit/grants" "200|201|400|422" '{"subjectId":"jit-curl","tenantId":"fintech-team","role":"Developer","reason":"INC-1","ttlSeconds":300}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/auth/jit/grants?tenantId=fintech-team" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/rbac/leases/evaluate" "200|400|422" '{"tenantId":"fintech-team","subjectId":"jit-curl","leaseId":"lease-1"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/rbac/jobs/evaluate-drift" "200|400|422" '{"tenantId":"fintech-team","jobId":"job-1"}'
probe_sse_stream_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" "/api/v1/rbac/sessions/stream" "200|400|403|404"

OTHER_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "tenant-other-curl" "other-admin")"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${OTHER_TOKEN}" "tenant-other-curl" GET "/api/v1/reconciliations/${GITOPS_REC_ID}" "403|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${OTHER_TOKEN}" "tenant-other-curl" GET "/api/v1/reconciliations/${GITOPS_REC_ID}/diff" "403|404"
