#!/usr/bin/env bash
# Run the backend from this checkout against the dev services that `idp start` forwards.
# Usage: scripts/run/backend-dev.sh   (optional env: DEV_NAMESPACE, LOCAL_API_PORT, LOCAL_ADMIN_PORT, LOCAL_METRICS_PORT)
set -Eeuo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${DEV_NAMESPACE:-dev}"
KEY_FILE="${REPO_ROOT}/.env.secrets-dev.local"
BINARY="${REPO_ROOT}/bin/idp-dev"
PF_PIDS=()

cleanup_port_forwards() {
  local pid
  for pid in "${PF_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
}
trap cleanup_port_forwards EXIT INT TERM

port_listening() {
  (exec 3<>"/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1
}

ensure_service_forward() {
  local svc="$1" local_port="$2" remote_port="$3" required="$4" i=0 pf_pid
  if port_listening "${local_port}"; then
    return 0
  fi
  if ! kubectl -n "${NAMESPACE}" get svc "${svc}" >/dev/null 2>&1; then
    if [[ "${required}" == "1" ]]; then
      echo "[ERROR] 127.0.0.1:${local_port} is not listening and svc/${svc} was not found in namespace ${NAMESPACE}." >&2
      return 1
    fi
    return 0
  fi
  echo "[INFO] Port-forwarding svc/${svc} (${NAMESPACE}) to 127.0.0.1:${local_port}..."
  kubectl -n "${NAMESPACE}" port-forward "svc/${svc}" "${local_port}:${remote_port}" >/dev/null 2>&1 &
  pf_pid=$!
  PF_PIDS+=("${pf_pid}")
  while (( i < 20 )); do
    if port_listening "${local_port}"; then
      return 0
    fi
    if ! kill -0 "${pf_pid}" 2>/dev/null; then
      break
    fi
    sleep 0.5
    i=$((i + 1))
  done
  if [[ "${required}" == "1" ]]; then
    echo "[ERROR] Timed out waiting for port-forward svc/${svc} on 127.0.0.1:${local_port}." >&2
    return 1
  fi
  return 0
}

ensure_service_forward postgres 5432 5432 1
ensure_service_forward redis 6379 6379 1
ensure_service_forward otel-collector 4318 4318 0

credential() {
  kubectl -n "${NAMESPACE}" get secret platform-credentials -o "jsonpath={.data.$1}" | base64 -d
}

if [[ ! -s "${KEY_FILE}" ]]; then
  (umask 077 && openssl rand -hex 32 > "${KEY_FILE}")
fi

DATABASE_PASSWORD="$(credential POSTGRES_PASSWORD)"
JWT_SECRET="$(credential JWT_SECRET)"
RBAC_BOOTSTRAP_SECRET="$(credential RBAC_BOOTSTRAP_SECRET)"
API_PAGE_CURSOR_SECRET="$(credential API_PAGE_CURSOR_SECRET)"
export DATABASE_PASSWORD JWT_SECRET RBAC_BOOTSTRAP_SECRET API_PAGE_CURSOR_SECRET

export DB_PASSWORD="${DATABASE_PASSWORD}"
"${REPO_ROOT}/scripts/migrate/migrate.sh"

export APP_ENV=development
export DATABASE_URL="postgres://postgres:${DATABASE_PASSWORD}@127.0.0.1:5432/idp_db?sslmode=disable"
export REDIS_ADDR="127.0.0.1:6379"
export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
export PORT="${LOCAL_API_PORT:-8090}"
export ADMIN_PORT="${LOCAL_ADMIN_PORT:-8091}"
export METRICS_PORT="${LOCAL_METRICS_PORT:-9091}"
SECRETS_DEV_KMS_KEY="$(<"${KEY_FILE}")"
export SECRETS_DEV_KMS_KEY

cd "${REPO_ROOT}"
rm -f "${BINARY}"
go build -o "${BINARY}" ./src
if (( ${#PF_PIDS[@]} > 0 )); then
  "${BINARY}"
else
  exec "${BINARY}"
fi
