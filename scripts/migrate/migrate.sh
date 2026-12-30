#!/usr/bin/env bash
# Executes schema.lock-verified migrations and declarative roles under a PostgreSQL advisory lock (D-01, D-02, DC-117, DC-119)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
MIGRATE_ROOT="${MIGRATE_ROOT:-${REPO_ROOT}}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USER:-postgres}"
DB_NAME="${DB_NAME:-idp_db}"
DB_SSLMODE="${DB_SSLMODE:-${PGSSLMODE:-disable}}"
DB_ENV="${DB_ENV:-development}"
MIGRATE_OPERATOR="${MIGRATE_OPERATOR:-${USER:-idp-migrate}}"
export PGPASSWORD="${DB_PASSWORD:-postgres_dev_password_123}"
export PGCONNECT_TIMEOUT="${DB_CONNECT_TIMEOUT:-10}"

DSN="postgres://${DB_USER}@${DB_HOST}:${DB_PORT}/${DB_NAME}?sslmode=${DB_SSLMODE}"

echo -e "\033[1;34m[INFO]\033[0m Verifying bundle integrity and database/schema.lock..."
(cd "${REPO_ROOT}" && go run ./src/cmd/migrate verify -root "${MIGRATE_ROOT}")

echo -e "\033[1;34m[INFO]\033[0m Applying PostgreSQL roles and migrations on ${DB_HOST}:${DB_PORT}/${DB_NAME} (env=${DB_ENV})..."
(cd "${REPO_ROOT}" && go run ./src/cmd/migrate up \
  -root "${MIGRATE_ROOT}" \
  -dsn "${DSN}" \
  -env "${DB_ENV}" \
  -operator "${MIGRATE_OPERATOR}" \
  -roles=true)

echo -e "\033[1;32m[SUCCESS]\033[0m All per-feature database migrations applied successfully."
psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -c "\dn"
