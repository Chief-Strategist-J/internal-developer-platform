#!/usr/bin/env bash
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init service-catalog-domains

call 201 POST /api/v1/apps "{\"name\":\"domapp-${RUN}\",\"displayName\":\"Domain Test App\",\"ownerTeam\":\"team-platform\"}"
expect_envelope
APP_ID="$(field '.data.id')"

BASE="/api/v1/apps/${APP_ID}/domains"
unauth GET "${BASE}"
expect_problem

call 404 GET "/api/v1/apps/app_00000000000000000000000000/domains"
expect_problem

call 400 POST "${BASE}" '{"hostname":"bad host","environment":"production","targetPort":8080}'
expect_problem

HOST="api-${RUN}.example.com"
call 201 POST "${BASE}" "{\"hostname\":\"${HOST}\",\"environment\":\"production\",\"targetPort\":8080,\"primary\":true,\"redirectToHttps\":true}"
expect_envelope
expect_keys '.data' id tenantId appId hostname environment targetPort status verification version
DOM_ID="$(field '.data.id')"
DOM_VER="$(field '.data.version')"

call 409 POST "${BASE}" "{\"hostname\":\"${HOST}\",\"environment\":\"staging\",\"targetPort\":8080}"
expect_problem

call 200 GET "${BASE}"
expect_page
expect "[.data.items[]? | select(.id==\"${DOM_ID}\")] | length == 1" "created domain listed"

call 400 GET "${BASE}?limit=201"
expect_problem

call 428 PATCH "${BASE}/${DOM_ID}" '{"targetPort":8443}'
expect_problem
call 412 PATCH "${BASE}/${DOM_ID}" '{"targetPort":8443}' '999'
expect_problem
call 200 PATCH "${BASE}/${DOM_ID}" '{"targetPort":8443,"redirectToHttps":false}' "${DOM_VER}"
expect_envelope
expect '.data.targetPort == 8443 and .data.redirectToHttps == false' "domain patched"

call 200 POST "${BASE}/${DOM_ID}/verify" ""
expect_envelope
DOM_VER="$(field '.data.version')"

call 422 POST "${BASE}/${DOM_ID}/ssl/issue" '{"issuer":"LETS_ENCRYPT","challenge":"HTTP_01"}'
expect_problem
call 404 GET "${BASE}/${DOM_ID}/ssl"
expect_problem
call 404 POST "${BASE}/${DOM_ID}/ssl/renew" '{"force":true}'
expect_problem

call 403 GET "${BASE}" "" "" auth "" "X-Tenant-Id: other-${RUN}"
expect_problem

call 412 DELETE "${BASE}/${DOM_ID}" "" "999"
expect_problem
call 204 DELETE "${BASE}/${DOM_ID}" "" "${DOM_VER}"

cc_finish
