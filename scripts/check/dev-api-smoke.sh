#!/usr/bin/env bash
# End-to-end check of the audit, lease and incident APIs against scripts/run/backend-dev.sh or a deployed API.
# Deployed API: set SECRET_DB_HOST/SECRET_DB_SSLMODE to what the API pod can reach (postgres.dev.svc / require).
# Incident checks are skipped when INCIDENT_WEBHOOK_TOKEN is unset.
# Usage: scripts/check/dev-api-smoke.sh write|verify   ("verify" re-reads after a backend restart)
# Required env: INCIDENT_WEBHOOK_TOKEN (the backend needs INCIDENT_WEBHOOK_TOKENS=<tenant>:<token> and
# SECRETS_ALLOWED_DATABASE_HOSTS=127.0.0.1). Optional: API_URL, SMOKE_TENANT, DEV_NAMESPACE, DB_HOST, DB_PORT, DB_NAME, STATE_FILE.
set -Eeuo pipefail

PHASE="${1:?write or verify}"
API_URL="${API_URL:-http://127.0.0.1:8090}"
TENANT="${SMOKE_TENANT:-tenant-smoke}"
NAMESPACE="${DEV_NAMESPACE:-dev}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-idp_db}"
STATE_FILE="${STATE_FILE:-${TMPDIR:-/tmp}/dev-api-smoke.state}"
RUN="$(date +%s)"
WORK="$(mktemp -d)"
ADMIN_ROLE="idp_smoke_admin_${RUN}"
READER_ROLE="idp_smoke_reader_${RUN}"
FAILS=0
CALLS=0

credential() {
  kubectl -n "${NAMESPACE}" get secret platform-credentials -o "jsonpath={.data.$1}" | base64 -d
}

DB_PASSWORD="$(credential POSTGRES_PASSWORD)"

sql() {
  PGPASSWORD="${DB_PASSWORD}" psql -h "${DB_HOST}" -p "${DB_PORT}" -U postgres -d "${DB_NAME}" -v ON_ERROR_STOP=1 -qtA "$@"
}

cleanup() {
  if [[ "${PHASE}" == "write" ]]; then
    sql -c "DROP ROLE IF EXISTS ${ADMIN_ROLE}" -c "DROP ROLE IF EXISTS ${READER_ROLE}" || echo "FAIL: temporary roles ${ADMIN_ROLE} ${READER_ROLE} not dropped"
  fi
  rm -rf "${WORK}"
}
trap cleanup EXIT

fail() { echo "FAIL: $*"; FAILS=$((FAILS + 1)); }

printf 'header = "X-Bootstrap-Secret: %s"\n' "$(credential RBAC_BOOTSTRAP_SECRET)" > "${WORK}/bootstrap"
TOKEN="$(curl -fsS -K "${WORK}/bootstrap" -X POST "${API_URL}/api/v1/auth/token" -H "Content-Type: application/json" \
  -d "{\"subjectId\":\"smoke\",\"tenantId\":\"${TENANT}\",\"roles\":[\"PlatformAdmin\"],\"ttlSeconds\":600}" | jq -r '.data.token // .token // .data.accessToken')"
printf 'header = "Authorization: Bearer %s"\n' "${TOKEN}" > "${WORK}/auth"
printf 'header = "Authorization: Bearer %s"\n' "${INCIDENT_WEBHOOK_TOKEN:-}" > "${WORK}/hook"
DEV_TOKEN="$(curl -fsS -K "${WORK}/bootstrap" -X POST "${API_URL}/api/v1/auth/token" -H "Content-Type: application/json" \
  -d "{\"subjectId\":\"smoke-dev\",\"tenantId\":\"${TENANT}\",\"roles\":[\"Developer\"],\"ttlSeconds\":600}" | jq -r '.data.token // .token // .data.accessToken')"
printf 'header = "Authorization: Bearer %s"\n' "${DEV_TOKEN}" > "${WORK}/developer"

# call <expected statuses> <method> <path> [json body] [If-Match] [auth file|none] [Idempotency-Key|none]
call() {
  local expected="$1" method="$2" path="$3" body="${4:-}" match="${5:-}" auth="${6:-auth}" key="${7:-}" status
  CALLS=$((CALLS + 1))
  local args=(-sS -o "${WORK}/body" -w '%{http_code}' -X "${method}")
  [[ "${auth}" == "none" ]] || args+=(-K "${WORK}/${auth}")
  if [[ -n "${body}" ]]; then
    printf '%s' "${body}" > "${WORK}/request"
    args+=(-H "Content-Type: application/json" --data-binary "@${WORK}/request")
    [[ "${key}" == "none" ]] || args+=(-H "Idempotency-Key: ${key:-smoke-${RUN}-${CALLS}}")
  fi
  [[ -z "${match}" ]] || args+=(-H "If-Match: \"${match}\"")
  status="$(curl "${args[@]}" "${API_URL}${path}")" || status="curl-error"
  if [[ " ${expected} " == *" ${status} "* ]]; then
    echo "ok   ${status} ${method} ${path}"
  else
    fail "${status} (want ${expected}) ${method} ${path}: $(jq -c 'del(.data.password?, .data.retrievalToken?)' "${WORK}/body" 2>/dev/null | head -c 400)"
  fi
}

field() { jq -r "$1" "${WORK}/body"; }

audit_checks() {
  call 200 GET "/api/v1/audit/events?limit=2"
  echo "     audit events returned: $(field '.data | length') (rows for tenant: $(sql -c "select count(*) from platform_audit_trail.audit_events where tenant_id='${TENANT}'"))"
  call 401 GET /api/v1/audit/events "" "" none
  call 400 GET "/api/v1/audit/events?cursor=forged.cursor"
}

lease_checks() {
  local admin_password path="smoke/lease/${RUN}" role="smoke-${RUN}" secret_id lease_id version username password db
  admin_password="$(openssl rand -hex 24)"
  printf "CREATE ROLE %s NOLOGIN;\nCREATE ROLE %s LOGIN CREATEROLE PASSWORD '%s';\nGRANT %s TO %s WITH ADMIN OPTION;\n" \
    "${READER_ROLE}" "${ADMIN_ROLE}" "${admin_password}" "${READER_ROLE}" "${ADMIN_ROLE}" | sql -f - >/dev/null
  call "201 409" POST /api/v1/secrets/tenant-key "{\"keyUri\":\"dev://${TENANT}\"}"
  call 201 POST /api/v1/secrets "{\"path\":\"${path}\",\"value\":\"postgres://${ADMIN_ROLE}:${admin_password}@${SECRET_DB_HOST:-${DB_HOST}}:${DB_PORT}/${DB_NAME}?sslmode=${SECRET_DB_SSLMODE:-disable}&grant_roles=${READER_ROLE}\"}"
  secret_id="$(field '.data.publicId')"
  call 201 POST /api/v1/secrets/database-roles "{\"name\":\"${role}\",\"connectionPath\":\"${path}\",\"grantRoles\":[\"${READER_ROLE}\"],\"defaultTtlSeconds\":600,\"maxTtlSeconds\":3600}"
  call 403 POST /api/v1/secrets/database-roles "{\"name\":\"${role}-dev\",\"connectionPath\":\"${path}\",\"grantRoles\":[\"${READER_ROLE}\"]}" "" developer
  call 403 POST /api/v1/secrets/leases "{\"role\":\"${role}\",\"ttlSeconds\":300}" "" developer
  call 201 POST /api/v1/secrets/database-roles "{\"name\":\"${role}-unlisted\",\"connectionPath\":\"${path}\",\"grantRoles\":[\"${ADMIN_ROLE}\"],\"defaultTtlSeconds\":600,\"maxTtlSeconds\":3600}"
  call 422 POST /api/v1/secrets/leases "{\"role\":\"${role}-unlisted\",\"ttlSeconds\":300}"
  call 400 POST /api/v1/secrets/leases "{\"role\":\"${role}\",\"ttlSeconds\":300}" "" auth none
  call 201 POST /api/v1/secrets/leases "{\"role\":\"${role}\",\"ttlSeconds\":300}" "" auth "lease-${RUN}"
  lease_id="$(field '.data.publicId')" version="$(field '.data.version')" username="$(field '.data.username')" db="$(field '.data.database')"
  token="$(field '.data.retrievalToken')"
  call 200 POST /api/v1/secrets/leases:retrieve "{\"publicId\":\"${lease_id}\",\"retrievalToken\":\"${token}\"}"
  password="$(field '.data.password')"
  call 404 POST /api/v1/secrets/leases:retrieve "{\"publicId\":\"${lease_id}\",\"retrievalToken\":\"${token}\"}"
  if [[ "$(PGPASSWORD="${password}" psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${username}" -d "${db}" -qtAc 'select current_user')" == "${username}" ]]; then
    echo "ok   login as the leased account"
  else
    fail "login as the leased account"
  fi
  call 409 POST /api/v1/secrets/leases "{\"role\":\"${role}\",\"ttlSeconds\":300}" "" auth "lease-${RUN}"
  call 200 GET "/api/v1/secrets/leases?limit=100"
  call 428 POST /api/v1/secrets/leases:renew "{\"publicId\":\"${lease_id}\",\"ttlSeconds\":900}"
  call 200 POST /api/v1/secrets/leases:renew "{\"publicId\":\"${lease_id}\",\"ttlSeconds\":900}" "${version}"
  call 412 POST /api/v1/secrets/leases:renew "{\"publicId\":\"${lease_id}\",\"ttlSeconds\":900}" "${version}"
  version=$((version + 1))
  call 200 POST /api/v1/secrets/leases:revoke "{\"publicId\":\"${lease_id}\"}" "${version}"
  echo "     revoke state: $(field '.data.state')"
  if PGPASSWORD="${password}" psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${username}" -d "${db}" -qtAc 'select 1' >/dev/null 2>&1; then
    fail "leased account can still log in after revoke"
  else
    echo "ok   login refused after revoke"
  fi
  echo "     leased accounts left in pg_roles: $(sql -c "select count(*) from pg_roles where rolname='${username}'")"
  echo "     lease row: $(sql -c "select state||' v'||version from secrets_management.leases where public_id='${lease_id}'")"
  echo "     audit outbox rows for this lease: $(sql -c "select count(*) from secrets_management.secrets_outbox where tenant_id='${TENANT}' and aggregate_id in (select id from secrets_management.leases where public_id='${lease_id}')")"
  call 200 POST /api/v1/secrets:revoke "{\"publicId\":\"${secret_id}\"}" 1
  echo "LEASE_ID=${lease_id}" >> "${STATE_FILE}"
}

incident_checks() {
  local service="smoke-${RUN}" hook id version
  hook="{\"version\":\"4\",\"alerts\":[{\"status\":\"firing\",\"fingerprint\":\"fp-${RUN}\",\"startsAt\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"labels\":{\"alertname\":\"SmokeAlert\",\"service\":\"${service}\",\"severity\":\"critical\"}}]}"
  call 401 POST /webhooks/alertmanager/v1 "${hook}" "" none none
  call 401 POST /webhooks/alertmanager/v1 "${hook}" "" auth none
  call 202 POST /webhooks/alertmanager/v1 "${hook}" "" hook none
  call 202 POST /webhooks/alertmanager/v1 "${hook}" "" hook none
  for _ in $(seq 1 15); do
    curl -sS -K "${WORK}/auth" "${API_URL}/api/v1/incidents?limit=100" > "${WORK}/list"
    id="$(jq -r --arg s "${service}" '.data[]? | select(.service==$s) | .incidentId' "${WORK}/list")"
    [[ -n "${id}" ]] && break
    sleep 1
  done
  call 200 GET "/api/v1/incidents?limit=100"
  id="$(jq -r --arg s "${service}" '.data[] | select(.service==$s) | .incidentId' "${WORK}/body")"
  version="$(jq -r --arg s "${service}" '.data[] | select(.service==$s) | .version' "${WORK}/body")"
  if [[ -z "${id}" || "${id}" == *$'\n'* ]]; then
    fail "expected exactly one incident for ${service}"
    return
  fi
  call 428 POST /api/v1/incidents:acknowledge "{\"incidentId\":\"${id}\"}"
  call 200 POST /api/v1/incidents:acknowledge "{\"incidentId\":\"${id}\"}" "${version}"
  call 412 POST /api/v1/incidents:resolve "{\"incidentId\":\"${id}\"}" "${version}"
  call 200 POST /api/v1/incidents:resolve "{\"incidentId\":\"${id}\"}" "$((version + 1))"
  call 422 POST /api/v1/incidents:resolve "{\"incidentId\":\"${id}\"}" "$((version + 2))"
  echo "     incident rows: $(sql -c "select count(*)||' '||string_agg(state,',') from incident_management.incidents where id='${id}'")"
  echo "     inbox rows processed/total: $(sql -c "select count(processed_at)||'/'||count(*) from incident_management.webhook_inbox where tenant_id='${TENANT}' and position(convert_to('${service}','UTF8') in body) > 0")"
  echo "     timeline: $(sql -c "select string_agg(kind||'='||n, ' ') from (select kind, count(*) n from incident_management.incident_timeline where incident_id='${id}' group by kind order by kind) k")"
  echo "INCIDENT_ID=${id}" >> "${STATE_FILE}"
}

if [[ "${PHASE}" == "write" ]]; then
  : > "${STATE_FILE}"
  audit_checks
  lease_checks
  [[ -z "${INCIDENT_WEBHOOK_TOKEN:-}" ]] || incident_checks
else
  # shellcheck disable=SC1090
  source "${STATE_FILE}"
  audit_checks
  call 200 GET "/api/v1/secrets/leases?limit=100"
  [[ "$(field ".data[] | select(.publicId==\"${LEASE_ID}\") | .state")" == "revoked" ]] && echo "ok   lease still revoked after restart" || fail "lease ${LEASE_ID} not returned as revoked"
  call 200 GET "/api/v1/incidents?limit=100"
  [[ "$(field ".data[] | select(.incidentId==\"${INCIDENT_ID}\") | .state")" == "resolved" ]] && echo "ok   incident still resolved after restart" || fail "incident ${INCIDENT_ID} not returned as resolved"
fi

echo "calls=${CALLS} failures=${FAILS}"
[[ "${FAILS}" -eq 0 ]]
