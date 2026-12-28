#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${PROJECT_ROOT}"

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/lib/curl_helpers.sh"

CLI_PORT="${CLI_PORT:-38083}"
CLI_ADMIN_PORT="${CLI_ADMIN_PORT:-39093}"
CLI_METRICS_PORT="${CLI_METRICS_PORT:-39097}"
export PORT="${CLI_PORT}"
export ADMIN_PORT="${CLI_ADMIN_PORT}"
export METRICS_PORT="${CLI_METRICS_PORT}"
export JWT_SECRET="${JWT_SECRET:-real-curl-test-secret-key-production-32bytes}"
export RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET:-real-curl-bootstrap-secret-32bytes}"
export API_PAGE_CURSOR_SECRET="${API_PAGE_CURSOR_SECRET:-real-curl-cursor-hmac-secret-32bytes}"
export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
export DATABASE_URL="${DATABASE_URL:-postgres://postgres:postgres_dev_password_123@127.0.0.1:5432/idp_db?sslmode=disable}"
export OTEL_EXPORTER_OTLP_ENDPOINT="${OTEL_EXPORTER_OTLP_ENDPOINT:-http://127.0.0.1:4318}"
# This suite has no control plane: rollback must take its disabled, fail-closed path.
export ENABLE_CANARY_ROLLOUTS=false

export RB_SERVER_LOG="${RB_SERVER_LOG:-/tmp/platform-rb-server.log}"
go build -o /tmp/platform-rb-api ./src/main.go
/tmp/platform-rb-api >"${RB_SERVER_LOG}" 2>&1 &
SERVER_PID=$!

cleanup() {
  local exit_code=$?
  if [ -n "${SERVER_PID:-}" ]; then
    kill -15 "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -f /tmp/platform-rb-api
  exit "${exit_code}"
}
trap cleanup EXIT INT TERM

READY=0
for _ in {1..30}; do
  if curl --noproxy "*" -s "http://127.0.0.1:${CLI_ADMIN_PORT}/readyz" | grep -qE '"status":"(ready|healthy)"'; then
    READY=1
    break
  fi
  sleep 0.5
done
[ "${READY}" -eq 1 ] || { echo "[FAIL] Server failed readiness check"; cat /tmp/platform-rb-server.log || true; exit 1; }

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/automated-rollback.curl.sh"

if ! grep -q "${RB_TRACE_ID}" /tmp/platform-rb-server.log; then
  echo -e "\033[1;31m[FAIL]\033[0m Expected structured JSON log correlation for trace_id=${RB_TRACE_ID}"
  exit 1
fi
echo -e "\033[1;32m[PASS]\033[0m Verified structured log-to-trace correlation in server logs (${RB_TRACE_ID})"

METRICS_BODY="$(curl --noproxy "*" -s "http://127.0.0.1:${CLI_METRICS_PORT}/metrics")"
if [[ "${METRICS_BODY}" == *"idp_"* ]] && [[ "${METRICS_BODY}" == *"ssp_"* ]]; then
  echo -e "\033[1;32m[PASS]\033[0m Verified Prometheus metrics exposed on :${CLI_METRICS_PORT}/metrics"
else
  echo -e "\033[1;31m[FAIL]\033[0m Expected Prometheus idp_/ssp_ metrics on :${CLI_METRICS_PORT}/metrics"
  exit 1
fi
echo -e "\033[1;32m[PASS]\033[0m Automated Rollback E2E curl verification passed"
