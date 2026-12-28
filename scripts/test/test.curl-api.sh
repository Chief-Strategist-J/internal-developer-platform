#!/usr/bin/env bash
# Runs the full Go platform server and exercises every vertical feature curl suite.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="${SCRIPT_DIR}/../.."

# shellcheck disable=SC1091
source "${SCRIPT_DIR}/lib/curl_helpers.sh"

echo "================================================================================"
echo "          VERIFYING FULL HTTP API SERVER & HANDLERS VIA CURL REQUESTS           "
echo "================================================================================"

cd "${PROJECT_ROOT}"

# dev.sh owns the cluster and its port-forwards; skipped when the caller brings their own database.
if [ -z "${DATABASE_URL:-}" ]; then
  dev_env="$(mktemp)"
  DEV_TOOLS=none DEV_ENV_FILE="${dev_env}" bash "${SCRIPT_DIR}/../run/dev.sh" deps
  # shellcheck disable=SC1090
  source "${dev_env}"
  rm -f "${dev_env}"
fi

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
export APP_ENV="${APP_ENV:-development}"
export REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
export LOKI_URL="${LOKI_URL:-http://127.0.0.1:${LOCAL_LOKI_PORT:-3100}}"
export TEMPO_URL="${TEMPO_URL:-http://127.0.0.1:${LOCAL_TEMPO_PORT:-3200}}"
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
# Suites sync applications, so only the local ArgoCD keeps its token.
case "${ARGOCD_SERVER_URL:-}" in
  https://localhost:*|https://127.0.0.1:*) ;;
  *) export ARGOCD_TOKEN="" ;;
esac
cleanup_ssp_test_data

echo -e "\033[1;34m[BUILD]\033[0m Compiling platform binary..."
go build -o /tmp/platform-api-server ./src/main.go

echo -e "\033[1;34m[RUN]\033[0m Starting platform API server (PORT=${CLI_PORT}, ADMIN_PORT=${CLI_ADMIN_PORT})..."
export RB_SERVER_LOG=/tmp/platform-server.log
/tmp/platform-api-server >"${RB_SERVER_LOG}" 2>&1 &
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
trap cleanup EXIT INT TERM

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

FAILED_SUITES=()

# run_sourced <suite>: a failing suite is recorded and the run goes on to the next one.
run_sourced() {
  local state
  state="$(mktemp)"
  set +e
  (
    # Later suites reuse the tokens and ids this one creates, even when it fails.
    trap 'for v in $(compgen -v | grep -E "_(TOKEN|ID|SUB)$"); do printf "%s=%q\n" "$v" "${!v}"; done >"${state}"' EXIT
    set -e
    # shellcheck disable=SC1090
    source "${SCRIPT_DIR}/features/$1.curl.sh"
  )
  local rc=$?
  # shellcheck disable=SC1090
  source "${state}"
  rm -f "${state}"
  set -e
  [ "${rc}" -eq 0 ] || FAILED_SUITES+=("$1")
}

for suite in auth-catalog-workloads health-and-tracing regime-rbac-ssp-policy disaster-recovery \
  gitops-rbac-clusters cost-image-security identity-integration deployment-orchestrator \
  autoscaling-deployment-strategies; do
  run_sourced "${suite}"
done

API_BASE="http://127.0.0.1:${CLI_PORT}" RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET}" \
  bash "${SCRIPT_DIR}/features/environment-management.curl.sh" || FAILED_SUITES+=(environment-management)

run_sourced automated-rollback

# Contract-first suites that run against any API_BASE (they only need RBAC_BOOTSTRAP_SECRET and jq).
for suite in cluster-management cost-allocation infrastructure-as-code incident-management secrets-management platform-audit-trail \
  source-control-integration slo-management service-templates centralized-observability contract-gap-fill \
  image-security-registries service-catalog-domains policy-as-code-tfp self-service-cloud docker-hosts \
  infrastructure-as-code-program self-service-provisioning-all deployment-orchestrator-apps \
  kubernetes-workload-provisioning-docker environment-management-new image-security-new service-catalog-new \
  centralized-observability-new incident-management-new policy-as-code-new mesh routing; do
  API_BASE="http://127.0.0.1:${CLI_PORT}" RBAC_BOOTSTRAP_SECRET="${RBAC_BOOTSTRAP_SECRET}" \
    bash "${SCRIPT_DIR}/features/${suite}.curl.sh" || FAILED_SUITES+=("${suite}")
done

sweep_all_apis "http://127.0.0.1:${CLI_PORT}" "$(mint_tenant_admin_token "http://127.0.0.1:${CLI_PORT}" "${RBAC_BOOTSTRAP_SECRET}" "fintech-team" "sweep")" "fintech-team" || FAILED_SUITES+=(sweep)

[ "${#FAILED_SUITES[@]}" -eq 0 ] || { echo "[FAIL] suites: ${FAILED_SUITES[*]}"; exit 1; }
echo -e "\033[1;32m[ALL CURL SLICES PASSED]\033[0m"
