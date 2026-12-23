#!/usr/bin/env bash
# Incident management: /webhooks/alertmanager/v1, /api/v1/incidents, :acknowledge, :resolve.
# Contract: src/api/contracts/openapi/incident-management/v1/openapi.yaml.
# The Alertmanager webhook is authenticated by a per-tenant bearer credential: set INCIDENT_WEBHOOK_TOKEN
# (the API needs INCIDENT_WEBHOOK_TOKENS=<tenant>:<token>) and TENANT_ID to that tenant. Without it the webhook is only checked for its 401.
# /api/v1/apps/{appId}/incidents belongs to the Docker application program and has no backend yet: not exercised.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init incident-management

I=/api/v1/incidents
SERVICE="checkout-api-${RUN}"
HOOK="{\"version\":\"4\",\"alerts\":[{\"status\":\"firing\",\"fingerprint\":\"fp-${RUN}\",\"startsAt\":\"$(iso_ago 5m)\",\"labels\":{\"alertname\":\"CheckoutErrorBudgetBurn\",\"service\":\"${SERVICE}\",\"severity\":\"critical\",\"namespace\":\"payments-prod\"},\"annotations\":{\"summary\":\"Checkout 5xx ratio above 2% for 5 minutes\",\"runbook_url\":\"https://runbooks.acme-corp.io/checkout/5xx\"}}]}"

echo "== unauthenticated, forbidden"
unauth GET "${I}"
unauth POST "${I}:acknowledge" '{"incidentId":"inc_x"}'
call 401 POST /webhooks/alertmanager/v1 "${HOOK}" "" none none
expect_problem
call 401 POST /webhooks/alertmanager/v1 "${HOOK}" "" auth none
call 400 POST "${I}:acknowledge" '{}' 1
expect_problem
call 404 POST "${I}:acknowledge" '{"incidentId":"inc_missing"}' 1
call 404 POST "${I}:resolve" '{"incidentId":"inc_missing"}' 1
call 400 GET "${I}?limit=0"
call 400 GET "${I}?cursor=forged.cursor"
call 200 GET "${I}?limit=5"
expect_envelope

echo "== per-application incidents"
INC_MISS_APP="app_$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
unauth GET "/api/v1/apps/${INC_MISS_APP}/incidents"
call 400 GET "/api/v1/apps/not-an-app-id/incidents"
expect_problem
call 400 GET "/api/v1/apps/${INC_MISS_APP}/incidents?status=INVALID"
expect_problem
call "200 404" GET "/api/v1/apps/${INC_MISS_APP}/incidents"

call "201 403" POST /api/v1/apps "{\"name\":\"inc-app-${RUN}\",\"displayName\":\"Incident App\"}"
if [[ "${CODE}" == "201" ]]; then
  INC_REAL_APP="$(field '.data.id // empty')"
  if [[ -n "${INC_REAL_APP}" ]]; then
    call 200 GET "/api/v1/apps/${INC_REAL_APP}/incidents?limit=10"
    expect_envelope
    expect '.data.items | type == "array"' "app incidents returns items array"
  fi
fi

if [[ -z "${INCIDENT_WEBHOOK_TOKEN:-}" ]]; then
  note "INCIDENT_WEBHOOK_TOKEN is not set: the webhook ingestion, acknowledge and resolve flow was skipped"
  cc_finish
  exit
fi

printf 'header = "Authorization: Bearer %s"\n' "${INCIDENT_WEBHOOK_TOKEN}" > "${WORK}/hook"
echo "== webhook ingestion and incident lifecycle"
call 400 POST /webhooks/alertmanager/v1 '{"version":"3","alerts":[]}' "" hook none
call 202 POST /webhooks/alertmanager/v1 "${HOOK}" "" hook none
call 202 POST /webhooks/alertmanager/v1 "${HOOK}" "" hook none
ID=""
for _ in $(seq 1 20); do
  call 200 GET "${I}?limit=100"
  ID="$(field "[.data[]? | select(.service==\"${SERVICE}\")][0].incidentId // empty")"
  [[ -z "${ID}" ]] || break
  sleep 1
done
[[ -n "${ID}" ]] || { fail "no incident appeared for ${SERVICE} after the webhook (replayed delivery must not create a second one)"; cc_finish; exit; }
expect "[.data[] | select(.service==\"${SERVICE}\")] | length == 1" "duplicate webhook delivery created exactly one incident"
expect_keys '[.data[] | select(.incidentId=="'"${ID}"'")][0]' incidentId service state version
V="$(field "[.data[] | select(.incidentId==\"${ID}\")][0].version")"
call 428 POST "${I}:acknowledge" "{\"incidentId\":\"${ID}\"}"
expect_problem
call 412 POST "${I}:acknowledge" "{\"incidentId\":\"${ID}\"}" '"999"'
call 403 POST "${I}:acknowledge" "{\"incidentId\":\"${ID}\"}" "${V}" developer
replay 200 POST "${I}:acknowledge" "{\"incidentId\":\"${ID}\"}" "${V}"
call 412 POST "${I}:resolve" "{\"incidentId\":\"${ID}\"}" "${V}"
call 200 POST "${I}:resolve" "{\"incidentId\":\"${ID}\"}" "$((V + 1))"
call 422 POST "${I}:resolve" "{\"incidentId\":\"${ID}\"}" "$((V + 2))"
expect_problem
cc_finish
