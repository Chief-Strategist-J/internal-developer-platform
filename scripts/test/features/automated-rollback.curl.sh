#!/usr/bin/env bash
RB_TENANT_ID="${RB_TENANT_ID:-fintech-team}"
RB_TOKEN_RESP=$(curl --noproxy "*" -s -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/auth/token" \
  -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d "{\"subjectId\":\"rb-curl-admin\",\"tenantId\":\"${RB_TENANT_ID}\",\"roles\":[\"PlatformAdmin\"]}")
RB_TOKEN=$(echo "${RB_TOKEN_RESP}" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
if [ -z "${RB_TOKEN}" ]; then
  RB_TOKEN=$(echo "${RB_TOKEN_RESP}" | sed -n 's/.*"accessToken":"\([^"]*\)".*/\1/p')
fi
[ -n "${RB_TOKEN}" ] || { echo "[FAIL] Failed to issue Automated Rollback JWT"; exit 1; }

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST RB-1] POST /api/v1/automated-rollback/preflight:evaluate"
echo "--------------------------------------------------------------------------------"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/preflight:evaluate" "200" \
  '{"serviceName":"payments-curl","targetSha":"abcdef12","hasContractMigration":false,"removesStableConfigKeys":false,"allCanaryStepsHaveAnalysis":true,"stableHealthy":true}'

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST RB-2] POST /api/v1/automated-rollback/signals:evaluate"
echo "--------------------------------------------------------------------------------"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/signals:evaluate" "200" \
  '{"serviceName":"payments-curl","rolloutId":"rollout-curl-1","canarySha":"abcdef12","stableSha":"12345678","sampleSize":250,"canaryErrorRatio":0.05,"stableErrorRatio":0.005,"canaryP99Ms":210,"stableP99Ms":100,"podUnhealthy":false,"signalErrored":false,"syntheticProbesConfigured":false}'

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST RB-3] POST /api/v1/automated-rollback/rollbacks (Canary Abort)"
echo "--------------------------------------------------------------------------------"
RB_TRACE_ID="$(printf "%016x%016x" "$(date +%s)" "$RANDOM")"
RB_DRAIN_SECONDS="$(awk '/^rollback:/{f=1;next} f&&/drain_seconds:/{print $2; exit}' "${PROJECT_ROOT}/config/default.yaml")"
RB_START_MS="$(date +%s%3N)"
RB_CREATE_RESP=$(curl --noproxy "*" -s -i -X POST "http://127.0.0.1:${CLI_PORT}/api/v1/automated-rollback/rollbacks" \
  -H "Authorization: Bearer ${RB_TOKEN}" \
  -H "X-Tenant-Id: ${RB_TENANT_ID}" \
  -H "Traceparent: 00-${RB_TRACE_ID}-0011223344556677-01" \
  -H "Idempotency-Key: idem-rb-create-${RB_TRACE_ID}" \
  -H "Content-Type: application/json" \
  -d '{"serviceName":"payments-curl","rolloutId":"rollout-curl-1","abortedSha":"abcdef12","targetSha":"12345678","mode":"CANARY_ABORT","reason":"error ratio spike","quarantinePod":true}')
RB_ELAPSED_MS=$(( $(date +%s%3N) - RB_START_MS ))
echo "${RB_CREATE_RESP}"
if echo "${RB_CREATE_RESP}" | grep -q "202 Accepted" && echo "${RB_CREATE_RESP}" | grep -q "rbevt_" && echo "${RB_CREATE_RESP}" | grep -qi "X-Trace-Id: ${RB_TRACE_ID}"; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/automated-rollback/rollbacks returned 202 Accepted + X-Trace-Id=${RB_TRACE_ID}"
else
  echo -e "\033[1;31m[FAIL]\033[0m Expected 202 Accepted with rbevt_ publicId and X-Trace-Id=${RB_TRACE_ID}"
  exit 1
fi
if echo "${RB_CREATE_RESP}" | grep -q '"status":"ABORTING"' && [ "${RB_ELAPSED_MS}" -lt $((RB_DRAIN_SECONDS * 1000)) ]; then
  echo -e "\033[1;32m[PASS]\033[0m POST /api/v1/automated-rollback/rollbacks answered ABORTING in ${RB_ELAPSED_MS}ms, before the ${RB_DRAIN_SECONDS}s drain"
else
  echo -e "\033[1;31m[FAIL]\033[0m Expected status ABORTING in under ${RB_DRAIN_SECONDS}s, got ${RB_ELAPSED_MS}ms"
  exit 1
fi
RB_PUB_ID=$(echo "${RB_CREATE_RESP}" | grep -o 'rbevt_[0-9a-f]\{24,32\}' | head -n 1)

if curl --noproxy "*" -s -o /dev/null -w "%{http_code}" "http://127.0.0.1:3200/ready" 2>/dev/null | grep -qE "200|404"; then
  RB_TEMPO_RESP=""
  RB_TEMPO_FOUND=0
  for delay in 1 1 2 3; do
    RB_TEMPO_RESP="$(curl --noproxy "*" -s "http://127.0.0.1:3200/api/traces/${RB_TRACE_ID}" || true)"
    if [[ "${RB_TEMPO_RESP}" == *"automated-rollback"* ]]; then
      RB_TEMPO_FOUND=1
      break
    fi
    sleep "${delay}"
  done
  if [ "${RB_TEMPO_FOUND}" -eq 1 ]; then
    echo -e "\033[1;32m[PASS]\033[0m Verified end-to-end OTLP trace ${RB_TRACE_ID} with automated-rollback spans in Tempo (127.0.0.1:3200)"
  else
    echo -e "\033[1;31m[FAIL]\033[0m Tempo (127.0.0.1:3200) did not return automated-rollback spans for trace ${RB_TRACE_ID}"
    exit 1
  fi
fi

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/rollbacks" "422" \
  '{"serviceName":"payments-curl","rolloutId":"rollout-curl-2","abortedSha":"abcdef12","targetSha":"12345678","mode":"POST_PROMOTION","reason":"incompatible write","newWritesReadableByOldVersion":false}'

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST RB-3b] POST /api/v1/automated-rollback/rollbacks rejects invalid forensic and flag input"
echo "--------------------------------------------------------------------------------"
RB_BASE_BODY='"serviceName":"payments-curl","rolloutId":"rollout-curl-3","abortedSha":"abcdef12","targetSha":"12345678","mode":"CANARY_ABORT","reason":"error ratio spike"'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/rollbacks" "400" \
  "{${RB_BASE_BODY},\"quarantinePod\":false,\"heapDumpApprovedBy\":\"secops-oncall\"}"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/rollbacks" "400" \
  "{${RB_BASE_BODY},\"featureFlags\":[\"bad flag!\"]}"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[CURL TEST RB-2b] POST /api/v1/automated-rollback/signals:evaluate rejects an invalid dependency"
echo "--------------------------------------------------------------------------------"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/signals:evaluate" "400" \
  '{"serviceName":"payments-curl","rolloutId":"rollout-curl-1","canarySha":"abcdef12","stableSha":"12345678","sampleSize":250,"canaryErrorRatio":0.05,"stableErrorRatio":0.005,"dependency":"db; drop"}'

RB_PIPELINE_TIMEOUT="${RB_PIPELINE_TIMEOUT_SECONDS:-$((RB_DRAIN_SECONDS * 3))}"
RB_DEADLINE=$((SECONDS + RB_PIPELINE_TIMEOUT))
RB_STATUS=""
while [ "${SECONDS}" -lt "${RB_DEADLINE}" ]; do
  RB_STATUS="$(curl --noproxy "*" -s "http://127.0.0.1:${CLI_PORT}/api/v1/automated-rollback/rollbacks/${RB_PUB_ID}" \
    -H "Authorization: Bearer ${RB_TOKEN}" -H "X-Tenant-Id: ${RB_TENANT_ID}" | grep -o '"status":"[A-Z_]*"' | head -n 1 || true)"
  case "${RB_STATUS}" in *REVERT_PR_OPENED*|*FAILED*) break ;; esac
  sleep 1
done
if [[ "${RB_STATUS}" == *REVERT_PR_OPENED* ]]; then
  echo -e "\033[1;32m[PASS]\033[0m Abort pipeline for ${RB_PUB_ID} reached REVERT_PR_OPENED after the configured ${RB_DRAIN_SECONDS}s drain"
elif [[ "${RB_STATUS}" == *FAILED* ]] && grep -q 'abort pipeline failed.*fail-closed' "${RB_SERVER_LOG}"; then
  # Without a live cluster, GitOps and git target the pipeline must fail closed and never fake a revert PR.
  echo -e "\033[1;32m[PASS]\033[0m Abort pipeline for ${RB_PUB_ID} failed closed (no live control plane configured) and opened no revert PR"
else
  echo -e "\033[1;31m[FAIL]\033[0m Abort pipeline for ${RB_PUB_ID} did not reach REVERT_PR_OPENED within ${RB_PIPELINE_TIMEOUT}s (last: ${RB_STATUS:-none})"
  exit 1
fi

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" GET "/api/v1/automated-rollback/rollbacks" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" GET "/api/v1/automated-rollback/rollbacks/${RB_PUB_ID}" "200"
# A stale If-Match returns 412 with the current ETag.
rb_etag() {
  command curl -s -i --max-time 15 --noproxy "*" -X POST "http://127.0.0.1:${CLI_PORT}$1" \
    -H "Authorization: Bearer ${RB_TOKEN}" -H "X-Tenant-Id: ${RB_TENANT_ID}" -H 'If-Match: "0"' \
    -H "Idempotency-Key: idem-etag-$(date +%s%N)" -H "Content-Type: application/json" -d "$2" \
    | tr -d '\r' | sed -n 's/^[Ee][Tt]ag: //p'
}
RB_RECONCILE_BODY='{"revertPrUrl":"https://git.internal/org/payments-curl/pulls/revert-abcdef12","mergedSha":"12345678","argocdSyncedSha":"12345678","rolloutHealthy":true}'
RB_RESET_BODY='{"approvedBy":"rb-curl-admin","rootCause":"curl verification cleanup"}'

# A failed-closed pipeline never opened a revert PR, so there is nothing to reconcile.
RB_RECONCILE_WANT="200"
[[ "${RB_STATUS}" == *REVERT_PR_OPENED* ]] || RB_RECONCILE_WANT="409|422"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/rollbacks/${RB_PUB_ID}:reconcile-git" "${RB_RECONCILE_WANT}" \
  "${RB_RECONCILE_BODY}" "$(rb_etag "/api/v1/automated-rollback/rollbacks/${RB_PUB_ID}:reconcile-git" "${RB_RECONCILE_BODY}")"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/freezes/payments-curl/breaker:reset" "200" \
  "${RB_RESET_BODY}" "$(rb_etag "/api/v1/automated-rollback/freezes/payments-curl/breaker:reset" "${RB_RESET_BODY}")"

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" GET "/api/v1/automated-rollback/settings" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" GET "/api/v1/automated-rollback/rollbacks/unknown" "400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/preflight:evaluate" "400" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/signals:evaluate" "400" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" POST "/api/v1/automated-rollback/rollbacks" "400" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${RB_TOKEN}" "${RB_TENANT_ID}" PUT "/api/v1/automated-rollback/settings" "400|428" '{}'
