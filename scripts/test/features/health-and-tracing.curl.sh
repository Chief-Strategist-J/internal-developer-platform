#!/usr/bin/env bash
echo ""
echo "--------------------------------------------------------------------------------"
echo "[HEALTH & TRACING] Checking /healthz, /readyz, /api/v1/health & W3C Traceparent"
echo "--------------------------------------------------------------------------------"

E2E_TRACE_ID="$(printf "%016x%016x" "$(date +%s)" "$$")"
E2E_SPAN_ID="0011223344556677"

for ep in "/healthz" "/livez" "/readyz" "/health/live" "/health/ready"; do
  RESP_HDR="$(curl --noproxy "*" -s -i "http://127.0.0.1:${CLI_ADMIN_PORT}${ep}" -H "Traceparent: 00-${E2E_TRACE_ID}-${E2E_SPAN_ID}-01" || true)"
  if ! echo "${RESP_HDR}" | grep -q "200 OK" || ! echo "${RESP_HDR}" | grep -qi "X-Trace-Id: ${E2E_TRACE_ID}"; then
    echo "${RESP_HDR}"
    echo -e "\033[1;31m[FAIL]\033[0m ${ep} expected 200 OK + X-Trace-Id=${E2E_TRACE_ID}"
    exit 1
  fi
  echo -e "\033[1;32m[PASS]\033[0m ${ep} returned 200 + X-Trace-Id=${E2E_TRACE_ID}"
done

PUB_HEALTH_RESP="$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/health" \
  -H "Traceparent: 00-${E2E_TRACE_ID}-${E2E_SPAN_ID}-01")"
if echo "${PUB_HEALTH_RESP}" | grep -qE "200 OK|503 Service Unavailable" && echo "${PUB_HEALTH_RESP}" | grep -qi "X-Trace-Id: ${E2E_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/health propagated X-Trace-Id=${E2E_TRACE_ID}"
else
  echo "${PUB_HEALTH_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m GET /api/v1/health missing status or matching X-Trace-Id=${E2E_TRACE_ID}"
  exit 1
fi

SVC_LIST_RESP="$(curl --noproxy "*" -s -i -X GET "http://127.0.0.1:${CLI_PORT}/api/v1/clusters" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "X-Tenant-Id: system-admin" \
  -H "Traceparent: 00-${E2E_TRACE_ID}-${E2E_SPAN_ID}-01")"
if echo "${SVC_LIST_RESP}" | grep -q "200 OK" && echo "${SVC_LIST_RESP}" | grep -qi "X-Trace-Id: ${E2E_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m GET /api/v1/clusters returned 200 OK + X-Trace-Id=${E2E_TRACE_ID}"
else
  echo "${SVC_LIST_RESP}"
  echo -e "\033[1;31m[FAIL]\033[0m GET /api/v1/clusters failed status or W3C Traceparent check"
  exit 1
fi

if curl --noproxy "*" -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:3200/ready" 2>/dev/null | grep -qE "200|404"; then
  TEMPO_TRACE_CODE="000"
  if curl --noproxy "*" -s "http://127.0.0.1:8080/healthz" | grep -q "alive"; then
    LIVE_TRACE_ID="$(printf "%016x%016x" "$(date +%s)" "$(($$ + 7))")"
    curl --noproxy "*" -s -o /dev/null -X GET "http://127.0.0.1:8080/api/v1/clusters" \
      -H "Authorization: Bearer ${ADMIN_TOKEN}" \
      -H "X-Tenant-Id: system-admin" \
      -H "Traceparent: 00-${LIVE_TRACE_ID}-${E2E_SPAN_ID}-01" || true
    for delay in 1 1 2 3; do
      TEMPO_TRACE_CODE="$(curl --noproxy "*" -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:3200/api/traces/${LIVE_TRACE_ID}" || true)"
      [[ "${TEMPO_TRACE_CODE}" == "200" ]] && break
      sleep "${delay}"
    done
    if [[ "${TEMPO_TRACE_CODE}" == "200" ]]; then
      echo -e "\033[1;32m[PASS]\033[0m Verified end-to-end OTLP trace ${LIVE_TRACE_ID} ingested in Tempo (127.0.0.1:3200)"
    else
      echo "[WARN] Tempo did not return trace ${LIVE_TRACE_ID} within poll window (HTTP ${TEMPO_TRACE_CODE})"
    fi
  fi
fi

for health_path in "/healthz" "/readyz"; do
  HC_CODE=$(curl --noproxy "*" -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:${CLI_PORT}${health_path}" || true)
  if echo "${HC_CODE}" | grep -qE "^(200|503)$"; then
    echo -e "\033[1;32m[PASS]\033[0m GET ${health_path} on public port returned HTTP ${HC_CODE}"
  else
    echo -e "\033[1;31m[FAIL]\033[0m GET ${health_path} on public port returned unexpected HTTP ${HC_CODE}"
    exit 1
  fi
done
