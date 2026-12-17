#!/usr/bin/env bash
# Secrets management (secrets and versions): /api/v1/secrets, :put-version, :revoke, /secrets/tenant-key.
# Contract: src/api/contracts/openapi/secrets-management/v1/openapi.yaml.
# Database roles and leases are exercised by scripts/check/dev-api-smoke.sh (needs a database admin account).
# Optional env: SECRETS_KEY_URI (tenant KEK; default dev://<tenant>, accepted only by a dev KMS).
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init secrets-management

S=/api/v1/secrets
PATH_="payments/stripe/api-key-${RUN}"
V1="sk_live_$(printf 'v1-%s' "${RUN}" | sha256sum | cut -c1-40)"
V2="sk_live_$(printf 'v2-%s' "${RUN}" | sha256sum | cut -c1-40)"

echo "== unauthenticated, forbidden, validation"
unauth GET "${S}"
unauth POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\"}"
call 403 POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\"}" "" developer
call 400 POST "${S}" '{"path":"payments/stripe/api-key"}'
expect_problem
call 400 POST "${S}" "{\"path\":\"../../etc/passwd\",\"value\":\"${V1}\"}"
call 400 POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\",\"unexpected\":true}"
call 400 POST "${S}" "{\"path\":\"${PATH_}-nokey\",\"value\":\"${V1}\"}" "" auth none

echo "== tenant key"
call "201 409" POST "${S}/tenant-key" "{\"keyUri\":\"${SECRETS_KEY_URI:-dev://${TENANT_ID}}\"}"
call 400 POST "${S}/tenant-key" '{}'

echo "== create, replay, duplicate"
replay 201 POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\"}"
expect_envelope
expect_keys .data publicId path version
ID="$(field '.data.publicId')"
grep -qF "${V1}" "${WORK}/body" && fail "create response returned the secret value" || ok "secret value is write-only"
call 409 POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\"}" "" auth "cc-secret-dup-${RUN}"
expect_problem
call 200 GET "${S}?limit=100"
expect_envelope
expect "[.data[] | select(.publicId==\"${ID}\")] | length == 1" "created secret is listed"
grep -qF "${V1}" "${WORK}/body" && fail "list returned the secret value" || ok "list never returns values"
call 400 GET "${S}?limit=0"
call 400 GET "${S}?cursor=forged.cursor"

echo "== put-version (If-Match = current version)"
call 428 POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V2}\"}"
expect_problem
call 412 POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V2}\"}" '"999"'
expect_problem
call 400 POST "${S}:put-version" "{\"publicId\":\"${ID}\"}" 1
call 404 POST "${S}:put-version" "{\"publicId\":\"sec_missing${RUN}\",\"value\":\"${V2}\"}" 1
call 403 POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V2}\"}" 1 developer
replay 200 POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V2}\"}" 1
expect '.data.version == 2' "version advanced to 2"
grep -qF "${V2}" "${WORK}/body" && fail "put-version returned the secret value" || ok "new value is not echoed"

echo "== revoke"
call 428 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}"
call 412 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}" '"1"'
call 404 POST "${S}:revoke" "{\"publicId\":\"sec_missing${RUN}\"}" 1
call 200 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}" 2
call "409 422" POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V1}\"}" 3
note "413 PAYLOAD_TOO_LARGE and 415 UNSUPPORTED_MEDIA_TYPE answers are not sent here (they need a body larger than the shell argument limit and a non-JSON Content-Type)"
cc_finish
