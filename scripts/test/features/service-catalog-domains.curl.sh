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

NET="/api/v1/domains"
unauth GET "${NET}"
expect_problem
call 400 POST "${NET}" '{"hostname":"bad host","environment":"production","targetPort":8080,"dnsProvider":"TERRAFORM","dnsZoneRef":"zone"}'
expect_problem
call 400 POST "${NET}" "{\"hostname\":\"r53-${RUN}.example.com\",\"environment\":\"production\",\"targetPort\":8080,\"dnsProvider\":\"ROUTE53\",\"dnsZoneRef\":\"Z1\"}"
expect_problem

NET_HOST="net-${RUN}.example.com"
call 201 POST "${NET}" "{\"hostname\":\"${NET_HOST}\",\"environment\":\"production\",\"targetPort\":8080,\"dnsProvider\":\"TERRAFORM\",\"dnsZoneRef\":\"zone-${RUN}\"}"
expect_envelope
expect_keys '.data' id hostname environment targetPort status dnsProvider verification version
NET_ID="$(field '.data.id')"
NET_VER="$(field '.data.version')"

call 200 GET "${NET}"
expect_page
call 200 GET "${NET}/${NET_ID}"
expect_envelope
call 404 GET "${NET}/dom_00000000000000000000000000"
expect_problem
call 200 GET "${NET}/${NET_ID}/certificate-status"
expect '.data.status == "NONE"' "no certificate yet"
call 200 GET "${NET}/${NET_ID}/records"
expect_page
call 409 POST "${NET}/${NET_ID}/records" "{\"type\":\"A\",\"name\":\"${NET_HOST}\",\"ttl\":300,\"values\":[\"192.0.2.1\"]}"
expect_problem
call 409 POST "${NET}/${NET_ID}/gateway" '{"gatewayId":"mgw_00000000000000000000000000"}'
expect_problem
call 428 PATCH "${NET}/${NET_ID}" '{"targetPort":8443}'
expect_problem
call 200 PATCH "${NET}/${NET_ID}" '{"targetPort":8443}' "${NET_VER}"
NET_VER="$(field '.data.version')"
call 200 POST "${NET}/${NET_ID}/verify" ""
NET_VER="$(field '.data.version')"
call 409 DELETE "${NET}/${NET_ID}/gateway" "" "${NET_VER}"
expect_problem
call 412 DELETE "${NET}/${NET_ID}" "" "999"
expect_problem
call 202 DELETE "${NET}/${NET_ID}" "" "${NET_VER}"
expect_envelope

cc_finish
