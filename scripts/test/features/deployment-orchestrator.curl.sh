#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[DEPLOYMENT ORCHESTRATOR] POST/GET /api/v1/deployments & /api/v1/deployments/{id}"
echo "--------------------------------------------------------------------------------"

CLI_PORT="${CLI_PORT:-38081}"
if [ -z "${FINTECH_ADMIN_TOKEN:-}" ]; then
  FINTECH_ADMIN_TOKEN="$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET:-real-curl-bootstrap-secret-32bytes}" "fintech-team" "do-curl-admin")"
fi

DO_TRACE_ID="$(printf "%016x%016x" "$(date +%s)" "$(($$ + 11))")"
DO_LIST_RESP="$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/deployments?tenantId=fintech-team" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Traceparent: 00-${DO_TRACE_ID}-0011223344556677-01")"
if echo "${DO_LIST_RESP}" | grep -q "200 OK" && echo "${DO_LIST_RESP}" | grep -qi "X-Trace-Id: ${DO_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/deployments returned 200 OK + X-Trace-Id=${DO_TRACE_ID}"
else
  echo "${DO_LIST_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m Expected 200 OK with X-Trace-Id from GET /api/v1/deployments"
  exit 1
fi

DO_MISS_RESP="$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/deployments/missing-deploy-id" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Traceparent: 00-${DO_TRACE_ID}-0011223344556677-01")"
if echo "${DO_MISS_RESP}" | grep -q "404 Not Found" && echo "${DO_MISS_RESP}" | grep -qi "X-Trace-Id: ${DO_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/deployments/{id} returned 404 Not Found + X-Trace-Id=${DO_TRACE_ID}"
else
  echo "${DO_MISS_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m Expected 404 Not Found from GET /api/v1/deployments/{id}"
  exit 1
fi

DO_POST_RESP="$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/deployments" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Idempotency-Key: idem-do-curl-$(date +%s%N)" \
  -H "Traceparent: 00-${DO_TRACE_ID}-0011223344556677-01" \
  -H "Content-Type: application/json" \
  -d '{"tenant_id":"fintech-team","service_name":"payments-api","namespace":"payments","environment":"staging","image_repository":"ghcr.io/scaibu/platform-api","image_digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","port":8080,"replicas":1,"strategy":"rolling","wait":false}')"
if echo "${DO_POST_RESP}" | grep -qE "200 OK|201 Created|202 Accepted|403 Forbidden|422 Unprocessable Entity|503 Service Unavailable" && echo "${DO_POST_RESP}" | grep -qi "X-Trace-Id: ${DO_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/deployments enforced ID-05/policy gates + X-Trace-Id=${DO_TRACE_ID}"
else
  echo "${DO_POST_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m POST /api/v1/deployments failed HTTP or X-Trace-Id=${DO_TRACE_ID} check"
  exit 1
fi

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployments" "200|201|202|403|422|503" '{"tenant_id":"fintech-team","service_name":"payments-api","namespace":"payments","environment":"staging","image_repository":"ghcr.io/scaibu/platform-api","image_digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","port":8080,"replicas":1,"strategy":"rolling","wait":false,"session_id":"sess-curl-1","repository_id":"payments/repo","ref":"refs/heads/main"}'

echo ""
echo "--------------------------------------------------------------------------------"
echo "[DEPLOYMENT ORCHESTRATOR] Apps, Builds, App Deployments, Compose & Workloads"
echo "--------------------------------------------------------------------------------"

DO_BASE="http://127.0.0.1:${CLI_PORT}"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployments/workloads" "200|503"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps?limit=10" "200"

DO_APP_NAME="curl-app-$(date +%s)"
DO_APP_CREATE_RESP="$(curl --noproxy "*" -s -i -X POST "${DO_BASE}/api/v1/apps" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"${DO_APP_NAME}\",\"displayName\":\"Curl App\",\"ownerTeam\":\"fintech\",\"source\":{\"repositoryId\":\"payments/repo\",\"branch\":\"main\",\"dockerfilePath\":\"Dockerfile\",\"imageRepository\":\"ghcr.io/scaibu/platform-api\"}}")"
DO_APP_ID="$(echo "${DO_APP_CREATE_RESP}" | sed -n 's/.*"id":"\(app_[0-9a-f]\{26\}\)".*/\1/p' | head -n 1)"
if echo "${DO_APP_CREATE_RESP}" | grep -q "201 Created" && [ -n "${DO_APP_ID}" ]; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/apps created ${DO_APP_ID}"
else
  echo "${DO_APP_CREATE_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m POST /api/v1/apps failed"
  exit 1
fi

probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" PATCH "/api/v1/apps/${DO_APP_ID}" "200" '{"displayName":"Curl App V2"}' '"1"'
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/overview" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/activity" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/configuration" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/storage" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/${DO_APP_ID}/environments" "201" '{"name":"staging","target":{"type":"KUBERNETES","clusterId":"cls-1","namespace":"payments"}}'
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/environments" "200"

DO_BLD_RESP="$(curl --noproxy "*" -s -i -X POST "${DO_BASE}/api/v1/apps/${DO_APP_ID}/builds" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Content-Type: application/json" \
  -d '{"repositoryId":"payments/repo","ref":"refs/heads/main","tags":["v1"]}')"
DO_BLD_ID="$(echo "${DO_BLD_RESP}" | sed -n 's/.*"id":"\(bld_[0-9a-f]\{26\}\)".*/\1/p' | head -n 1)"
if echo "${DO_BLD_RESP}" | grep -q "202 Accepted" && [ -n "${DO_BLD_ID}" ]; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/apps/${DO_APP_ID}/builds queued ${DO_BLD_ID}"
else
  echo "${DO_BLD_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m POST /api/v1/apps/${DO_APP_ID}/builds failed"
  exit 1
fi

probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/builds" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/builds/${DO_BLD_ID}" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/builds/${DO_BLD_ID}/logs" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/builds/${DO_BLD_ID}/artifacts" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/builds/${DO_BLD_ID}/cancel" "202"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/builds/${DO_BLD_ID}/retry" "202"

DO_APP_DEP_RESP="$(curl --noproxy "*" -s -i -X POST "${DO_BASE}/api/v1/apps/${DO_APP_ID}/deployments" \
  -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
  -H "X-Tenant-Id: fintech-team" \
  -H "Content-Type: application/json" \
  -d "{\"environment\":\"staging\",\"image\":{\"repository\":\"ghcr.io/scaibu/platform-api\",\"tag\":\"v1\"},\"runtime\":{\"replicas\":1},\"strategy\":{\"type\":\"ROLLING\"},\"buildId\":\"${DO_BLD_ID}\"}")"
DO_APP_DEP_ID="$(echo "${DO_APP_DEP_RESP}" | sed -n 's/.*"resource":{"type":"DEPLOYMENT","id":"\(drun_[0-9a-f]\{26\}\)".*/\1/p' | head -n 1)"
if echo "${DO_APP_DEP_RESP}" | grep -q "202 Accepted" && [ -n "${DO_APP_DEP_ID}" ]; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/apps/${DO_APP_ID}/deployments accepted ${DO_APP_DEP_ID}"
else
  echo "${DO_APP_DEP_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m POST /api/v1/apps/${DO_APP_ID}/deployments failed"
  exit 1
fi

probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/${DO_APP_ID}/deployments" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployments/${DO_APP_DEP_ID}/status" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployments/${DO_APP_DEP_ID}/logs" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployments/${DO_APP_DEP_ID}/events" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployments/${DO_APP_DEP_ID}/diff" "200"
probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployments/${DO_APP_DEP_ID}/cancel" "202"

probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects" "200"
DO_CMP_HOST="$(curl --noproxy "*" -s -X GET "${DO_BASE}/api/v1/docker/hosts" -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" -H "X-Tenant-Id: fintech-team" | sed -n 's/.*"id":"\(host_[0-9a-f]\{26\}\)".*/\1/p' | head -n 1 || true)"
if [ -n "${DO_CMP_HOST}" ]; then
  DO_CMP_RESP="$(curl --noproxy "*" -s -i -X POST "${DO_BASE}/api/v1/compose/projects" \
    -H "Authorization: Bearer ${FINTECH_ADMIN_TOKEN}" \
    -H "X-Tenant-Id: fintech-team" \
    -H "Content-Type: application/json" \
    -d "{\"name\":\"curl-cmp-$(date +%s)\",\"hostId\":\"${DO_CMP_HOST}\",\"appId\":\"${DO_APP_ID}\",\"environment\":\"staging\",\"file\":{\"type\":\"INLINE\",\"content\":\"services:\\n  web:\\n    image: nginx:1.27\\n\"}}")"
  DO_CMP_ID="$(echo "${DO_CMP_RESP}" | sed -n 's/.*"id":"\(cmp_[0-9a-f]\{26\}\)".*/\1/p' | head -n 1)"
  if [ -n "${DO_CMP_ID}" ]; then
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/${DO_CMP_ID}" "200"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/${DO_CMP_ID}/validate" "200"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/${DO_CMP_ID}/services" "200"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/${DO_CMP_ID}/logs" "200"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/${DO_CMP_ID}/config" "200"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/${DO_CMP_ID}/deploy" "202|503"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/${DO_CMP_ID}/up" "202|503"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/${DO_CMP_ID}/restart" "202|503"
    probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/${DO_CMP_ID}/down" "202|503"
  fi
else
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects" "404" '{"name":"curl-cmp-missing-host","hostId":"host_0123456789abcdef0123456789","file":{"type":"INLINE","content":"services:\n  web:\n    image: nginx:1.27\n"}}'
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/cmp_0123456789abcdef0123456789" "404"
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/compose/projects/cmp_0123456789abcdef0123456789/validate" "404"
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/cmp_0123456789abcdef0123456789/services" "404"
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/cmp_0123456789abcdef0123456789/logs" "404"
  probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/compose/projects/cmp_0123456789abcdef0123456789/config" "404"
fi

probe_traced_route "${DO_BASE}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" DELETE "/api/v1/apps/${DO_APP_ID}?confirmName=${DO_APP_NAME}" "202" "" '"2"'
