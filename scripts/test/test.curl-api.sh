#!/usr/bin/env bash
# Runs the full Go platform server and exercises every vertical feature curl suite.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="${SCRIPT_DIR}/../.."

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/autoscaling.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/lib/curl_helpers.sh"

echo "================================================================================"
echo "          VERIFYING FULL HTTP API SERVER & HANDLERS VIA CURL REQUESTS           "
echo "================================================================================"

cd "${PROJECT_ROOT}"

CLI_PORT="${CLI_PORT:-38081}"
CLI_ADMIN_PORT="${CLI_ADMIN_PORT:-39091}"
CLI_METRICS_PORT="${CLI_METRICS_PORT:-39095}"
SECRET="${JWT_SECRET:-real-curl-test-secret-key-production-32bytes}"
export PORT="${CLI_PORT}"
export ADMIN_PORT="${CLI_ADMIN_PORT}"
export METRICS_PORT="${CLI_METRICS_PORT}"
export JWT_SECRET="${SECRET}"
export RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET:-real-curl-bootstrap-secret-32bytes}"
export GITOPS_WEBHOOK_SECRET="${GITOPS_WEBHOOK_SECRET:-real-curl-gitops-webhook-secret}"
export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"

CALLER_DATABASE_URL="${DATABASE_URL:-}"
if [ -f "${PROJECT_ROOT}/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  source "${PROJECT_ROOT}/.env"
  set +a
fi

if command -v kubectl >/dev/null 2>&1; then
  K8S_SERVER_URL=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 2>/dev/null || true)
  if [ -n "${K8S_SERVER_URL}" ]; then
    export KUBERNETES_API_URL="${K8S_SERVER_URL}"
  fi
fi

if [ -n "${CALLER_DATABASE_URL}" ]; then
  export DATABASE_URL="${CALLER_DATABASE_URL}"
elif [ -z "${DATABASE_URL:-}" ]; then
  export DATABASE_URL="postgres://postgres:postgres_dev_password_123@127.0.0.1:5432/idp_db?sslmode=disable"
fi

export PORT="${CLI_PORT}"
export ADMIN_PORT="${CLI_ADMIN_PORT}"
export METRICS_PORT="${CLI_METRICS_PORT}"
export JWT_SECRET="${SECRET}"
export API_PAGE_CURSOR_SECRET="${API_PAGE_CURSOR_SECRET:-real-curl-cursor-hmac-secret-32bytes}"
export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
export ARGOCD_TOKEN=""
cleanup_ssp_test_data

echo -e "\033[1;34m[BUILD]\033[0m Compiling platform binary..."
go build -o /tmp/platform-api-server ./src/main.go

echo -e "\033[1;34m[RUN]\033[0m Starting platform API server (PORT=${CLI_PORT}, ADMIN_PORT=${CLI_ADMIN_PORT})..."
/tmp/platform-api-server >/tmp/platform-server.log 2>&1 &
SERVER_PID=$!

cleanup() {
  local exit_code=$?
  echo ""
  echo -e "\033[1;34m[CLEANUP]\033[0m Stopping platform API server (PID: ${SERVER_PID:-})..."
  if [ -n "${SERVER_PID:-}" ]; then
    kill -15 "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -f /tmp/platform-api-server
  cleanup_ssp_test_data
  cleanup_ca_test_data
  cleanup_image_security_test_data
  cleanup_em_test_data
  exit "${exit_code}"
}
trap cleanup EXIT INT TERM ERR

READY=0
for _ in {1..30}; do
  if curl --noproxy "*" -s "http://127.0.0.1:${CLI_ADMIN_PORT}/readyz" | grep -qE '"status":"(ready|healthy)"'; then
    echo -e "\033[1;32m[SERVER READY]\033[0m Platform server listening at http://127.0.0.1:${CLI_PORT}"
    READY=1
    break
  fi
  sleep 0.5
done
[ "${READY}" -eq 1 ] || { echo "[FAIL] Platform server failed readiness check"; cat /tmp/platform-server.log || true; exit 1; }

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/auth-catalog-workloads.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/health-and-tracing.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/regime-rbac-ssp-policy.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/disaster-recovery.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/gitops-rbac-clusters.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/cost-image-security.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/identity-integration.curl.sh"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/deployment-orchestrator.curl.sh"

API_BASE="http://127.0.0.1:${CLI_PORT}" RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET}" \
  bash "${SCRIPT_DIR}/features/environment-management.curl.sh"

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/automated-rollback.curl.sh"

# Contract-first suites that run against any API_BASE (they only need RBAC_BOOTSTRAP_SECRET and jq).
for suite in cluster-management cost-allocation infrastructure-as-code incident-management secrets-management platform-audit-trail \
  source-control-integration slo-management service-templates centralized-observability contract-gap-fill \
  image-security-registries service-catalog-domains policy-as-code-tfp self-service-cloud docker-hosts; do
  API_BASE="http://127.0.0.1:${CLI_PORT}" RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET}" \
    bash "${SCRIPT_DIR}/features/${suite}.curl.sh"
done

sweep_all_apis "http://127.0.0.1:${CLI_PORT}" "$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "fintech-team" "sweep")" "fintech-team"

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/features/autoscaling-deployment-strategies.curl.sh"
echo -e "\033[1;32m[ALL CURL SLICES PASSED]\033[0m"
