#!/usr/bin/env bash
# GET /api/v1/apps/{appId}/incidents.
# Contract: src/api/contracts/openapi/incident-management/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init incident-management-new

NAME="incapp-${RUN}"
call 201 POST /api/v1/apps "{\"name\":\"${NAME}\",\"displayName\":\"Incident App\",\"ownerTeam\":\"team-platform\"}"
APP_ID="$(field '.data.id')"
APP_VER="$(field '.data.version')"
I="/api/v1/apps/${APP_ID}/incidents"

unauth GET "${I}"
call 200 GET "${I}?limit=10"
expect_envelope
expect '.data.items == []' "new app has no incidents"
call 404 GET /api/v1/apps/app_00000000000000000000000000/incidents
expect_problem
call 202 DELETE "/api/v1/apps/${APP_ID}?confirmName=${NAME}" "" "${APP_VER}"
cc_finish
