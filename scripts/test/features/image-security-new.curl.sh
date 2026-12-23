#!/usr/bin/env bash
# Registries and image catalog. Lists answer {data:{items}}. The registry probe makes a read-only GET /v2/ to REGISTRY_URL.
# Contract: src/api/contracts/openapi/image-security/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init image-security-new

R=/api/v1/registries
I=/api/v1/images
URL="${REGISTRY_URL:-https://registry-1.docker.io}"
call 201 POST /api/v1/secrets/tenant-key "{\"keyUri\":\"dev://${TENANT_ID}\"}"

echo "== create"
unauth POST "${R}" '{}'
NAME="dockerhub-${RUN}"
BODY="{\"name\":\"${NAME}\",\"type\":\"HARBOR\",\"url\":\"${URL}\",\"namespace\":\"library\",\"authType\":\"ANONYMOUS\"}"
call 201 POST "${R}" "${BODY}"
expect ".data.name == \"${NAME}\" and .data.status == \"UNVERIFIED\"" "registry created"
ID="$(field '.data.id')"
call 409 POST "${R}" "${BODY}"
expect_problem
SECRET_VAL="registry-token-${RUN}"
call 201 POST "${R}" "{\"name\":\"ghcr-${RUN}\",\"type\":\"GHCR\",\"url\":\"${URL}\",\"authType\":\"TOKEN\",\"credentials\":{\"secret\":\"${SECRET_VAL}\"}}"
expect '.data.hasCredentials == true' "credentials sealed"
grep -qF "${SECRET_VAL}" "${WORK}/body" && fail "secret echoed" || ok "secret not echoed"
ID2="$(field '.data.id')"
VER2="$(field '.data.version')"

echo "== read, update, test"
call 200 GET "${R}"
expect "[.data.items[] | select(.id==\"${ID}\")] | length == 1" "registry listed"
call 200 GET "${R}/${ID}"
expect ".data.id == \"${ID}\"" "registry read"
VER="$(field '.data.version')"
call 428 PATCH "${R}/${ID}" '{"namespace":"core"}'
call 412 PATCH "${R}/${ID}" '{"namespace":"core"}' 999
call 200 PATCH "${R}/${ID}" '{"namespace":"core","isDefault":true}' "${VER}"
expect '.data.namespace == "core" and .data.isDefault == true' "registry patched"
call 200 POST "${R}/${ID}/test"
expect ".data.registryId == \"${ID}\" and (.data.reachable|type==\"boolean\")" "probe result"

echo "== images"
unauth GET "${I}"
call 200 GET "${I}?registryId=${ID}"
expect '(.data.items // []) | length == 0' "no images for a new registry"
# Nothing writes image_security.images through the API, so only the miss can be asserted.
call 404 GET "${I}/img_00000000000000000000000000"
expect_problem

echo "== delete"
call 200 GET "${R}/${ID}"
call 204 DELETE "${R}/${ID}" "" "$(field '.data.version')"
call 404 GET "${R}/${ID}"
expect_problem
call 204 DELETE "${R}/${ID2}" "" "${VER2}"
cc_finish
