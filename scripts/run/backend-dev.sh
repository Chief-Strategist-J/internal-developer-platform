#!/usr/bin/env bash
# Run the backend from this checkout against the dev services that `idp start` forwards.
# Usage: scripts/run/backend-dev.sh   (optional env: DEV_NAMESPACE, LOCAL_API_PORT, LOCAL_ADMIN_PORT, LOCAL_METRICS_PORT)
set -Eeuo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${DEV_NAMESPACE:-dev}"
KEY_FILE="${REPO_ROOT}/.env.secrets-dev.local"
BINARY="${REPO_ROOT}/bin/idp-dev"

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
exec "${BINARY}"
