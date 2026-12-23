#!/usr/bin/env bash
# Application domains and TLS: create -> list -> patch -> verify -> ssl -> delete. Lists answer {data:{items}}.
# Contract: src/api/contracts/openapi/service-catalog/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init service-catalog-new

NAME="domapp-${RUN}"
call 201 POST /api/v1/apps "{\"name\":\"${NAME}\",\"displayName\":\"Domain App\",\"ownerTeam\":\"team-platform\"}"
APP_ID="$(field '.data.id')"
APP_VER="$(field '.data.version')"
BASE="/api/v1/apps/${APP_ID}/domains"
HOST="api-${RUN}.example.com"
BODY="{\"hostname\":\"${HOST}\",\"environment\":\"production\",\"targetPort\":8080,\"primary\":true}"

unauth GET "${BASE}"
call 201 POST "${BASE}" "${BODY}"
expect ".data.hostname == \"${HOST}\" and .data.status == \"PENDING_VERIFICATION\"" "domain created"
D="${BASE}/$(field '.data.id')"
VER="$(field '.data.version')"
call 409 POST "${BASE}" "${BODY}"
expect_problem
call 200 GET "${BASE}"
expect "[.data.items[] | select(.hostname==\"${HOST}\")] | length == 1" "domain listed"
call 428 PATCH "${D}" '{"targetPort":8443}'
call 412 PATCH "${D}" '{"targetPort":8443}' 999
call 200 PATCH "${D}" '{"targetPort":8443}' "${VER}"
expect '.data.targetPort == 8443' "domain patched"
# example.com publishes no challenge record: the real DNS lookup must report FAILED.
call 200 POST "${D}/verify"
expect '.data.verification.status == "FAILED"' "unproven ownership is not verified"
VER="$(field '.data.version')"
call 422 POST "${D}/ssl/issue" '{"issuer":"LETS_ENCRYPT","challenge":"HTTP_01"}'
expect_problem
call 404 GET "${D}/ssl"
expect_problem
call 404 POST "${D}/ssl/renew" '{"force":true}'
expect_problem
call 204 DELETE "${D}" "" "${VER}"
call 200 GET "${BASE}"
expect "[.data.items[]? | select(.hostname==\"${HOST}\")] | length == 0" "domain deleted"
call 202 DELETE "/api/v1/apps/${APP_ID}?confirmName=${NAME}" "" "${APP_VER}"
cc_finish
