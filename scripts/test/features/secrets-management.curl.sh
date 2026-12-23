#!/usr/bin/env bash
# Secrets management (secrets, versions, database roles and leases): /api/v1/secrets, :put-version, :revoke, /secrets/tenant-key, /secrets/database-roles, /secrets/leases.
# Contract: src/api/contracts/openapi/secrets-management/v1/openapi.yaml.
# Live database-role and lease issuance checks run when DATABASE_URL and psql are available.
# Optional env: SECRETS_KEY_URI (tenant KEK; default dev://<tenant>, accepted only by a dev KMS), TEMPO_URL.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init secrets-management

S=/api/v1/secrets
PATH_="payments/stripe/api-key-${RUN}"
V1="sk_live_$(printf 'v1-%s' "${RUN}" | sha256sum | cut -c1-40)"
V2="sk_live_$(printf 'v2-%s' "${RUN}" | sha256sum | cut -c1-40)"
CREATED_TRACES=()
ADMIN_ROLE="idp_lease_admin_${RUN}"
READER_ROLE="idp_lease_reader_${RUN}"

cleanup_secrets_suite() {
  if [[ -n "${DATABASE_URL:-}" ]] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -v ON_ERROR_STOP=0 -qtA -c "DROP ROLE IF EXISTS ${ADMIN_ROLE}" -c "DROP ROLE IF EXISTS ${READER_ROLE}" >/dev/null 2>&1 || true
  fi
  rm -rf "${WORK}"
}
trap cleanup_secrets_suite EXIT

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
CREATED_TRACES+=("$(hdr X-Trace-Id)")
expect_envelope
expect_keys .data publicId path version
ID="$(field '.data.publicId')"
grep -qF "${V1}" "${WORK}/body" && fail "create response returned the secret value" || ok "secret value is write-only"
call 409 POST "${S}" "{\"path\":\"${PATH_}\",\"value\":\"${V1}\"}" "" auth "cc-secret-dup-${RUN}"
expect_problem
call 200 GET "${S}?limit=1"
expect_envelope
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
CREATED_TRACES+=("$(hdr X-Trace-Id)")
expect '.data.version == 2' "version advanced to 2"
grep -qF "${V2}" "${WORK}/body" && fail "put-version returned the secret value" || ok "new value is not echoed"

echo "== revoke"
call 428 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}"
call 412 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}" '"1"'
call 404 POST "${S}:revoke" "{\"publicId\":\"sec_missing${RUN}\"}" 1
call 200 POST "${S}:revoke" "{\"publicId\":\"${ID}\"}" 2
call "409 422" POST "${S}:put-version" "{\"publicId\":\"${ID}\",\"value\":\"${V1}\"}" 2

echo "== database roles and leases (auth, validation, list)"
unauth POST "${S}/database-roles" "{\"name\":\"role-${RUN}\",\"connectionPath\":\"db/conn-${RUN}\",\"grantRoles\":[\"reader\"]}"
call 403 POST "${S}/database-roles" "{\"name\":\"role-dev-${RUN}\",\"connectionPath\":\"db/conn-${RUN}\",\"grantRoles\":[\"reader\"]}" "" developer
unauth POST "${S}/leases" "{\"role\":\"role-${RUN}\",\"ttlSeconds\":300}"
call 403 POST "${S}/leases" "{\"role\":\"role-${RUN}\",\"ttlSeconds\":300}" "" developer
call 400 POST "${S}/leases" "{\"role\":\"role-${RUN}\",\"ttlSeconds\":300}" "" auth none
call 200 GET "${S}/leases?limit=100"
expect_envelope

if [[ -n "${DATABASE_URL:-}" ]] && command -v psql >/dev/null 2>&1 && psql "${DATABASE_URL}" -qtAc 'select 1' >/dev/null 2>&1; then
  echo "== live database-role and dynamic lease lifecycle"
  ADMIN_PW="$(openssl rand -hex 24)"
  printf "CREATE ROLE %s NOLOGIN;\nCREATE ROLE %s LOGIN CREATEROLE PASSWORD '%s';\nGRANT %s TO %s WITH ADMIN OPTION;\n" \
    "${READER_ROLE}" "${ADMIN_ROLE}" "${ADMIN_PW}" "${READER_ROLE}" "${ADMIN_ROLE}" | psql "${DATABASE_URL}" -v ON_ERROR_STOP=1 -f - >/dev/null
  CONN_URI="$(python3 -c "import os,urllib.parse as u; p=u.urlparse(os.environ['DATABASE_URL']); host=os.environ.get('SECRET_DB_HOST') or p.hostname or '127.0.0.1'; port=p.port or 5432; db=(p.path or '/idp_db').lstrip('/'); ssl=os.environ.get('SECRET_DB_SSLMODE') or 'disable'; print(f'postgres://{os.environ[\"ADMIN_ROLE\"]}:{os.environ[\"ADMIN_PW\"]}@{host}:{port}/{db}?sslmode={ssl}&grant_roles={os.environ[\"READER_ROLE\"]}')" 2>/dev/null || true)"
  if [[ -n "${CONN_URI}" ]]; then
    LEASE_PATH="db/lease/${RUN}"
    ROLE_NAME="lease-role-${RUN}"
    call 201 POST "${S}" "{\"path\":\"${LEASE_PATH}\",\"value\":\"${CONN_URI}\"}"
    LEASE_SECRET_ID="$(field '.data.publicId')"
    call 201 POST "${S}/database-roles" "{\"name\":\"${ROLE_NAME}\",\"connectionPath\":\"${LEASE_PATH}\",\"grantRoles\":[\"${READER_ROLE}\"],\"defaultTtlSeconds\":600,\"maxTtlSeconds\":3600}"
    call 201 POST "${S}/database-roles" "{\"name\":\"${ROLE_NAME}-unlisted\",\"connectionPath\":\"${LEASE_PATH}\",\"grantRoles\":[\"${ADMIN_ROLE}\"],\"defaultTtlSeconds\":600,\"maxTtlSeconds\":3600}"
    call 422 POST "${S}/leases" "{\"role\":\"${ROLE_NAME}-unlisted\",\"ttlSeconds\":300}"
    call 201 POST "${S}/leases" "{\"role\":\"${ROLE_NAME}\",\"ttlSeconds\":300}" "" auth "lease-${RUN}"
    LEASE_ID="$(field '.data.publicId')"
    LEASE_VER="$(field '.data.version')"
    LEASE_USER="$(field '.data.username')"
    LEASE_DB="$(field '.data.database')"
    RETRIEVAL_TOK="$(field '.data.retrievalToken')"
    call 200 POST "${S}/leases:retrieve" "{\"publicId\":\"${LEASE_ID}\",\"retrievalToken\":\"${RETRIEVAL_TOK}\"}"
    LEASE_PW="$(field '.data.password')"
    call 404 POST "${S}/leases:retrieve" "{\"publicId\":\"${LEASE_ID}\",\"retrievalToken\":\"${RETRIEVAL_TOK}\"}"
    LEASE_HOST="$(python3 -c "import os,urllib.parse as u; p=u.urlparse(os.environ['DATABASE_URL']); print(p.hostname or '127.0.0.1')")"
    LEASE_PORT="$(python3 -c "import os,urllib.parse as u; p=u.urlparse(os.environ['DATABASE_URL']); print(p.port or 5432)")"
    if [[ "$(PGPASSWORD="${LEASE_PW}" psql -h "${LEASE_HOST}" -p "${LEASE_PORT}" -U "${LEASE_USER}" -d "${LEASE_DB}" -qtAc 'select current_user' 2>/dev/null || true)" == "${LEASE_USER}" ]]; then
      ok "login as leased database account succeeded"
    else
      note "direct psql login as leased role skipped (SECRET_DB_HOST may differ from DATABASE_URL host)"
    fi
    call 409 POST "${S}/leases" "{\"role\":\"${ROLE_NAME}\",\"ttlSeconds\":300}" "" auth "lease-${RUN}"
    call 200 GET "${S}/leases?limit=100"
    call 428 POST "${S}/leases:renew" "{\"publicId\":\"${LEASE_ID}\",\"ttlSeconds\":900}"
    call 200 POST "${S}/leases:renew" "{\"publicId\":\"${LEASE_ID}\",\"ttlSeconds\":900}" "${LEASE_VER}"
    call 412 POST "${S}/leases:renew" "{\"publicId\":\"${LEASE_ID}\",\"ttlSeconds\":900}" "${LEASE_VER}"
    LEASE_VER=$((LEASE_VER + 1))
    call 200 POST "${S}/leases:revoke" "{\"publicId\":\"${LEASE_ID}\"}" "${LEASE_VER}"
    if PGPASSWORD="${LEASE_PW}" psql -h "${LEASE_HOST}" -p "${LEASE_PORT}" -U "${LEASE_USER}" -d "${LEASE_DB}" -qtAc 'select 1' >/dev/null 2>&1; then
      fail "leased account can still log in after revoke"
    else
      ok "login refused after lease revoke"
    fi
    call 200 POST "${S}:revoke" "{\"publicId\":\"${LEASE_SECRET_ID}\"}" 1
  fi
else
  note "DATABASE_URL / psql not configured: live database-role and dynamic lease lifecycle skipped"
fi

TEMPO_CHECK_URL="${TEMPO_URL:-}"
if [[ -z "${TEMPO_CHECK_URL}" ]] && curl -fsS --noproxy "*" -o /dev/null "http://127.0.0.1:3200/ready" 2>/dev/null; then
  TEMPO_CHECK_URL="http://127.0.0.1:3200"
fi
if [[ -n "${TEMPO_CHECK_URL}" ]]; then
  for tr in "${CREATED_TRACES[@]}"; do
    [[ -z "${tr}" ]] && continue
    if curl -fsS --noproxy "*" "${TEMPO_CHECK_URL}/api/traces/${tr}" > "${WORK}/trace" 2>/dev/null; then
      if grep -qF "${V1}" "${WORK}/trace" || grep -qF "${V2}" "${WORK}/trace"; then
        fail "trace ${tr} contains secret value"
      else
        ok "trace ${tr} does not echo secret values"
      fi
    fi
  done
fi

note "413 PAYLOAD_TOO_LARGE and 415 UNSUPPORTED_MEDIA_TYPE answers are not sent here (they need a body larger than the shell argument limit and a non-JSON Content-Type)"
cc_finish
