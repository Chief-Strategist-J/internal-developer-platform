#!/usr/bin/env bash
# Applies (or with --down removes) the reference standard parameters from database/seeds/reference (idempotent upserts).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USER:-postgres}"
DB_NAME="${DB_NAME:-idp_db}"
export PGPASSWORD="${DB_PASSWORD:-postgres_dev_password_123}"

SEED_FILE="${REPO_ROOT}/database/seeds/reference/standard-parameters.sql"
if [[ "${1:-}" == "--down" ]]; then
  SEED_FILE="${REPO_ROOT}/database/seeds/reference/standard-parameters.down.sql"
fi

echo -e "\033[1;34m[INFO]\033[0m Applying ${SEED_FILE#"${REPO_ROOT}/"} to ${DB_HOST}:${DB_PORT}/${DB_NAME}..."
psql -v ON_ERROR_STOP=1 -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -f "${SEED_FILE}" > /dev/null
echo -e "\033[1;32m[SUCCESS]\033[0m Reference parameters ready."
