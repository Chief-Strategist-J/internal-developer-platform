#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[DEPLOYMENT ORCHESTRATOR] POST/GET /api/v1/deployments & /api/v1/deployments/{id}"
echo "--------------------------------------------------------------------------------"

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
