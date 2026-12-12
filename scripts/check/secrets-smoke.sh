#!/usr/bin/env bash
# End-to-end check of the secrets API and its traces against a running backend (scripts/run/backend-dev.sh).
# Usage: scripts/check/secrets-smoke.sh   (optional env: API_URL, TEMPO_URL, SMOKE_TENANT, DEV_NAMESPACE)
set -Eeuo pipefail

API_URL="${API_URL:-http://127.0.0.1:8090}"
TEMPO_URL="${TEMPO_URL:-http://127.0.0.1:3200}"
TENANT="${SMOKE_TENANT:-tenant-smoke}"
NAMESPACE="${DEV_NAMESPACE:-dev}"
RUN="$(date +%s)"
VALUE="smoke-value-${RUN}"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

secret="$(kubectl -n "${NAMESPACE}" get secret platform-credentials -o jsonpath='{.data.RBAC_BOOTSTRAP_SECRET}' | base64 -d)"
TOKEN="$(curl -fsS -X POST "${API_URL}/api/v1/auth/token" -H "Content-Type: application/json" -H "X-Bootstrap-Secret: ${secret}" \
  -d "{\"subjectId\":\"smoke\",\"tenantId\":\"${TENANT}\",\"roles\":[\"PlatformAdmin\"],\"ttlSeconds\":600}" | jq -r '.data.token // .token // .data.accessToken')"

TRACES=()

call() {
  local expected="$1" method="$2" path="$3" body="${4:-}" match="${5:-}" status
  local args=(-sS -o "${WORK}/body" -D "${WORK}/head" -w '%{http_code}' -X "${method}" -H "Authorization: Bearer ${TOKEN}")
  [[ -z "${body}" ]] || args+=(-H "Content-Type: application/json" -H "Idempotency-Key: smoke-${RUN}-${#TRACES[@]}" -d "${body}")
  [[ -z "${match}" ]] || args+=(-H "If-Match: \"${match}\"")
  status="$(curl "${args[@]}" "${API_URL}${path}")"
  TRACES+=("$(tr -d '\r' < "${WORK}/head" | awk 'tolower($1)=="x-trace-id:"{print $2}')")
  if grep -q "${VALUE}" "${WORK}/body"; then echo "FAIL: ${method} ${path} echoed the secret value"; exit 1; fi
  if [[ " ${expected} " != *" ${status} "* ]]; then echo "FAIL: ${method} ${path} got ${status}, want ${expected}: $(cat "${WORK}/body")"; exit 1; fi
  echo "ok ${status} ${method} ${path} trace=${TRACES[-1]}"
}

call "201 409" POST /api/v1/secrets/tenant-key "{\"keyUri\":\"dev://${TENANT}\"}"
call 201 POST /api/v1/secrets "{\"path\":\"smoke/${RUN}\",\"value\":\"${VALUE}\"}"
ID="$(jq -r '.data.publicId' "${WORK}/body")"
call 200 GET "/api/v1/secrets?limit=1"
call 200 POST /api/v1/secrets:put-version "{\"publicId\":\"${ID}\",\"value\":\"${VALUE}\"}" 1
call 412 POST /api/v1/secrets:put-version "{\"publicId\":\"${ID}\",\"value\":\"${VALUE}\"}" 1
call 428 POST /api/v1/secrets:revoke "{\"publicId\":\"${ID}\"}"
call 200 POST /api/v1/secrets:revoke "{\"publicId\":\"${ID}\"}" 2

sleep "${TRACE_FLUSH_SECONDS:-10}"
for trace in "${TRACES[@]:1}"; do
  curl -fsS "${TEMPO_URL}/api/traces/${trace}" > "${WORK}/trace" || { echo "FAIL: trace ${trace} not in Tempo"; exit 1; }
  if grep -q "${VALUE}" "${WORK}/trace"; then echo "FAIL: trace ${trace} contains the secret value"; exit 1; fi
  echo "trace ${trace}:"
  jq -r '[.. | objects | select(has("name") and has("spanId"))] | .[] |
    "  " + .name + (if .status.code == "STATUS_CODE_ERROR" then " [ERROR " + ([.attributes[]? | select(.key=="error.type") | .value.stringValue] | join("")) + "]" else "" end)
    + " exceptions=" + ([.events[]? | select(.name=="exception")] | length | tostring)' "${WORK}/trace"
done
echo "PASS"
