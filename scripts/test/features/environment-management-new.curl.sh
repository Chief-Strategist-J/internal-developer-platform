#!/usr/bin/env bash
# Application environment variables and config: create -> read -> update -> rotate -> delete.
# Contract: src/api/contracts/openapi/environment-management/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init environment-management-new

call 201 POST /api/v1/secrets/tenant-key "{\"keyUri\":\"dev://${TENANT_ID}\"}"
NAME="envapp-${RUN}"
call 201 POST /api/v1/apps "{\"name\":\"${NAME}\",\"displayName\":\"Env Config App\",\"ownerTeam\":\"team-platform\"}"
APP_ID="$(field '.data.id')"
APP_VER="$(field '.data.version')"
BASE="/api/v1/apps/${APP_ID}/environments/staging"
V="${BASE}/variables"
SECRET_VAL="env-secret-${RUN}"
VARS="{\"variables\":[{\"key\":\"LOG_LEVEL\",\"value\":\"info\"},{\"key\":\"API_TOKEN\",\"secret\":true,\"value\":\"${SECRET_VAL}\"}]}"
no_leak() { grep -qF "${SECRET_VAL}" "${WORK}/body" && fail "plaintext secret in response" || ok "secret masked"; }

echo "== variables"
unauth GET "${V}"
call 200 GET "${V}"
expect '.data.variables | length == 0' "new app has no variables"
REV="$(field '.data.revision')"
call 428 PUT "${V}" "${VARS}"
expect_problem
call 422 PUT "${V}" '{"variables":[{"key":"PLATFORM_TOKEN","value":"x"}]}' "${REV}"
expect_problem
call 200 PUT "${V}" "${VARS}" "${REV}"
expect '.data.variables | length == 2' "two variables stored"
no_leak
call 412 PUT "${V}" "${VARS}" "${REV}"
expect_problem
call 200 GET "${V}"
expect '[.data.variables[] | select(.key=="LOG_LEVEL")][0].value == "info"' "plain value persisted"
expect '[.data.variables[] | select(.key=="API_TOKEN")][0].masked == true' "secret variable masked"
no_leak

echo "== rotate"
call 202 POST "${V}/rotate" '{"keys":["API_TOKEN"]}'
expect '.data.status == "ACCEPTED" and .data.kind == "config.secret_rotate"' "rotation accepted"
call 422 POST "${V}/rotate" '{"keys":["LOG_LEVEL"]}'
expect_problem
call 404 POST "${V}/rotate" '{"keys":["MISSING_SECRET"]}'
expect_problem

echo "== config"
unauth GET "${BASE}/config"
call 200 GET "${BASE}/config"
expect '.data.environment == "staging"' "config for staging"
CREV="$(field '.data.revision')"
PATCH='{"requiresApproval":true,"featureFlags":{"canary":true},"runtime":{"replicas":2}}'
call 428 PATCH "${BASE}/config" "${PATCH}"
call 200 PATCH "${BASE}/config" "${PATCH}" "${CREV}"
expect '.data.requiresApproval == true and .data.runtime.replicas == 2' "config patched"
call 412 PATCH "${BASE}/config" "${PATCH}" "${CREV}"
call 200 GET "${BASE}/config"
expect '.data.featureFlags.canary == true' "config persisted"

echo "== delete"
for key in API_TOKEN LOG_LEVEL; do
  call 200 GET "${V}"
  call 200 DELETE "${V}/${key}" "" "$(field '.data.revision')"
  expect "[.data.variables[]? | select(.key==\"${key}\")] | length == 0" "${key} removed"
done
call 200 GET "${V}"
call 404 DELETE "${V}/NO_SUCH_KEY" "" "$(field '.data.revision')"
expect_problem
call 202 DELETE "/api/v1/apps/${APP_ID}?confirmName=${NAME}" "" "${APP_VER}"
cc_finish
