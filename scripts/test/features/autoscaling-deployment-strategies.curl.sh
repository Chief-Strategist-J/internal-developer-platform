#!/usr/bin/env bash
run_autoscaling_checks

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/autoscaling/plans:evaluate" "200|400|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployment-strategies/plans" "200|201|400|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployment-strategies/rollouts" "200|202|400|404|409|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployment-strategies/rollouts/rollout-curl-probe" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployment-strategies/rollouts" "200"

echo ""
echo "--------------------------------------------------------------------------------"
echo "[SUITE] Running Deployment Strategies API & DR Fencing Bridge Verification..."
echo "--------------------------------------------------------------------------------"
kill -15 "${SERVER_PID}" 2>/dev/null || true
wait "${SERVER_PID}" 2>/dev/null || true
"${SCRIPT_DIR}/test.deployment-strategies.sh"
