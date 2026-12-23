#!/usr/bin/env bash
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init image-security-registries

R=/api/v1/registries
I=/api/v1/images

unauth GET "${R}"
expect_problem
unauth GET "${I}"
expect_problem

call 400 POST "${R}" '{"name":"bad-ssrf","type":"GENERIC_V2","url":"http://169.254.169.254","authType":"ANONYMOUS"}'
expect_problem

REG1_NAME="harbor-${RUN}"
call 201 POST "${R}" "{\"name\":\"${REG1_NAME}\",\"type\":\"HARBOR\",\"url\":\"https://registry-1.docker.io\",\"namespace\":\"library\",\"authType\":\"ANONYMOUS\"}"
expect_envelope
expect_keys '.data' id tenantId name type url authType status version createdAt
REG1_ID="$(field '.data.id')"

call 409 POST "${R}" "{\"name\":\"${REG1_NAME}\",\"type\":\"HARBOR\",\"url\":\"https://registry-1.docker.io\",\"authType\":\"ANONYMOUS\"}"
expect_problem

# Registry credentials are encrypted with the tenant key, so the tenant needs one first.
call "201 409" POST /api/v1/secrets/tenant-key "{\"keyUri\":\"${SECRETS_KEY_URI:-dev://${TENANT_ID}}\"}"
SECRET_VAL="pat-secret-${RUN}"
REG2_NAME="ghcr-${RUN}"
call 201 POST "${R}" "{\"name\":\"${REG2_NAME}\",\"type\":\"GHCR\",\"url\":\"https://ghcr.io\",\"authType\":\"TOKEN\",\"credentials\":{\"secret\":\"${SECRET_VAL}\"}}"
expect_envelope
expect '.data.hasCredentials == true' "token registry hasCredentials=true"
grep -qF "${SECRET_VAL}" "${WORK}/body" && fail "secret leaked in POST /registries response" || ok "secret not echoed in POST response"
REG2_ID="$(field '.data.id')"
REG2_VER="$(field '.data.version')"

call 200 GET "${R}"
expect_page
expect "[.data.items[]? | select(.id==\"${REG1_ID}\")] | length == 1" "created registry listed"

call 400 GET "${R}?limit=201"
expect_problem

call 200 GET "${R}/${REG1_ID}"
expect_envelope
REG1_VER="$(field '.data.version')"

call 428 PATCH "${R}/${REG1_ID}" '{"namespace":"core"}'
expect_problem
call 412 PATCH "${R}/${REG1_ID}" '{"namespace":"core"}' '999'
expect_problem
call 200 PATCH "${R}/${REG1_ID}" '{"namespace":"core","isDefault":true}' "${REG1_VER}"
expect_envelope
expect '.data.namespace == "core" and .data.isDefault == true' "registry patched"

call 200 POST "${R}/${REG1_ID}/test" ""
expect_envelope
expect_keys '.data' registryId reachable authenticated checkedAt

call 200 GET "${R}/${REG1_ID}"
REG1_VER="$(field '.data.version')"

call 200 GET "${I}"
expect_page
call 400 GET "${I}?limit=201"
expect_problem
call 404 GET "${I}/img_00000000000000000000000000"
expect_problem

call 403 GET "${R}/${REG1_ID}" "" "" auth "" "X-Tenant-Id: other-${RUN}"
expect_problem

call 204 DELETE "${R}/${REG1_ID}" "" "${REG1_VER}"
call 404 GET "${R}/${REG1_ID}"
expect_problem
call 204 DELETE "${R}/${REG2_ID}" "" "${REG2_VER}"

cc_finish
