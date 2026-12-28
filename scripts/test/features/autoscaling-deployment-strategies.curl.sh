#!/usr/bin/env bash
# Autoscaling and deployment strategies: sourced by scripts/test/test.curl-api.sh, which starts the API and mints the tokens.
[[ "${BASH_SOURCE[0]}" != "$0" ]] || { echo "run this suite through scripts/test/test.curl-api.sh" >&2; exit 2; }
source "${SCRIPT_DIR}/lib/autoscaling.curl.sh"
run_autoscaling_checks

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/autoscaling/plans:evaluate" "200|400|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployment-strategies/plans" "200|201|400|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/deployment-strategies/rollouts" "200|202|400|404|409|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployment-strategies/rollouts/rollout-curl-probe" "200|400|404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/deployment-strategies/rollouts" "200"

probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts" "400|404|422" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/app_00000000000000000000000000/rollouts" "200"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/status" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/metrics" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" GET "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/events" "404"
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" PUT "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/traffic" "404" '{"destinations":[]}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/pause" "404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/resume" "404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/promote" "404" '{}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/abort" "404" '{"reason":"curl probe"}'
probe_traced_route "http://127.0.0.1:${CLI_PORT}" "${FINTECH_ADMIN_TOKEN}" "fintech-team" POST "/api/v1/apps/app_00000000000000000000000000/rollouts/exec-curl-probe/rollback" "404" '{"reason":"curl probe"}'
