#!/usr/bin/env bash
# Cost allocation: /api/v1/cost-allocation/runs, runs/{id}, runs/{id}:replay, runs/{id}:publish.
# Contract: src/api/contracts/openapi/cost-allocation/v1/openapi.yaml. Money is integer minor units sent as strings.
# Also exercises all 11 /api/v1/cloud-costs/* overview, breakdown, trend, forecast, and budget endpoints.
# Runs are append-only and published statements never change, so the run ids carry the run suffix and are left in place.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
# Allocation runs are operator-only (cost_allocation.operator_tenant_id in config/default.yaml).
TENANT_ID="${COST_ALLOCATION_OPERATOR_TENANT_ID:-system-admin}"
cc_init cost-allocation

C=/api/v1/cost-allocation/runs
MONTH="$(date -u -d "$(date -u +%Y-%m-01) -1 month" +%Y-%m)"
# No X-Client-Id: the server takes the client from the token and refuses a header that differs.
idem() { printf 'X-Idempotency-Key: %s' "$1"; }
run_body() {
  local run_id="$1" net="$2" compute="${3:-1240000}"
  cat <<JSON
{"runId":"${run_id}","invoiceMonth":"${MONTH}","source":"EXPORT",
 "lines":[
  {"id":"ln-compute","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"NODE_COMPUTE","namespace":"orders-prod","costMinor":"${compute}","creditsMinor":"-40000","currency":"USD"},
  {"id":"ln-compute-pay","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"NODE_COMPUTE","namespace":"payments-prod","costMinor":"610000","creditsMinor":"0","currency":"USD"},
  {"id":"ln-disk","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"NODE_DISK","namespace":"orders-prod","costMinor":"210000","creditsMinor":"0","currency":"USD"},
  {"id":"ln-egress","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"NETWORK","costMinor":"85000","creditsMinor":"0","currency":"USD"},
  {"id":"ln-logging","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"LOGGING","costMinor":"30000","creditsMinor":"0","currency":"USD"},
  {"id":"ln-idle","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"IDLE","costMinor":"120000","creditsMinor":"0","currency":"USD"}],
 "requests":[
  {"namespace":"orders-prod","tenantId":"acme-orders","serviceId":"orders-api","costCenter":"cc-4821","weight":"6"},
  {"namespace":"payments-prod","tenantId":"acme-payments","serviceId":"checkout-api","costCenter":"cc-4107","weight":"4"}],
 "projects":[{"projectId":"acme-prod-gke","tenantId":"acme-platform","costCenter":"cc-9000"}],
 "ruleSets":[{"version":"2026.1","effectiveFrom":"2026-01","basis":"REQUESTS","idleSpread":"BY_REQUEST_SHARE"}],
 "invoice":{"invoiceMonth":"${MONTH}","netMinor":"${net}","currency":"USD"},
 "catalog":{"owners":["acme-orders","acme-payments","acme-platform"],"costCenters":["cc-4821","cc-4107","cc-9000"]},
 "platformCostCenter":"cc-9000"}
JSON
}
# Total = compute 1240000 + 610000 + disk 210000 + network 85000 + logging 30000 + idle 120000 = 2295000, minus 40000 credits.
NET=2255000
RID="run-${MONTH}-acme-${RUN}"

echo "== unauthenticated, forbidden, validation"
unauth GET "${C}/${RID}"
unauth POST "${C}" "$(run_body "${RID}" ${NET})"
call 403 POST "${C}" "$(run_body "${RID}" ${NET})" "" developer "" "$(idem "dev-${RUN}")"
call 400 POST "${C}" '{"runId":"x","unexpected":true}' "" auth "" "$(idem "bad-${RUN}")"
expect_problem
call 400 POST "${C}" "$(run_body "run-${MONTH}-bad-money-${RUN}" ${NET} "12.50")" "" auth "" "$(idem "money-${RUN}")"
expect_problem
call 400 POST "${C}" "$(run_body "run-${MONTH}-nokey-${RUN}" ${NET})" "" auth none
call 404 GET "${C}/run-${MONTH}-missing-${RUN}"
expect_problem
call 404 POST "${C}/run-${MONTH}-missing-${RUN}:replay" "" "" auth "" "$(idem "rp-missing-${RUN}")"
call 404 POST "${C}/run-${MONTH}-missing-${RUN}:publish" "" "" auth "" "$(idem "pb-missing-${RUN}")"

echo "== run, idempotent replay, conflict"
KEY="run-${RUN}"
call 201 POST "${C}" "$(run_body "${RID}" ${NET})" "" auth "" "$(idem "${KEY}")"
expect_envelope
expect '(.data.state // .state) == "RECONCILED"' "run reconciles against the invoice"
[[ "$(field '.data.state')" == "BLOCKED" ]] && note "blocked by: $(jq -c '[.data.violations[]? | {code: (.code // .ruleId), message}]' "${WORK}/body")"
first="$(jq -cS '.data' "${WORK}/body")"
call "200 201" POST "${C}" "$(run_body "${RID}" ${NET})" "" auth "" "$(idem "${KEY}")"
[[ "$(jq -cS '.data' "${WORK}/body")" == "${first}" ]] && ok "same X-Idempotency-Key returned the same run" || fail "replayed run differs"
call 409 POST "${C}" "$(run_body "${RID}" ${NET} 1300000)" "" auth "" "$(idem "other-${RUN}")"
expect_problem

echo "== read, deterministic replay"
call 200 GET "${C}/${RID}"
expect_envelope
call 200 POST "${C}/${RID}:replay" "" "" auth "" "$(idem "rp-${RUN}")"
expect '(.data.match // .data.matches // .data.identical) != false' "replay hashes match the stored result"

echo "== a run that does not reconcile cannot be published"
BAD="run-${MONTH}-unreconciled-${RUN}"
call 201 POST "${C}" "$(run_body "${BAD}" 2000000)" "" auth "" "$(idem "bad-run-${RUN}")"
expect '(.data.state // .state) != "RECONCILED"' "invoice mismatch leaves the run unreconciled"
call 409 POST "${C}/${BAD}:publish" "" "" auth "" "$(idem "pb-bad-${RUN}")"
expect_problem

echo "== publish the reconciled statement"
call 200 POST "${C}/${RID}:publish" "" "" auth "" "$(idem "pb-${RUN}")"
call "200 409" POST "${C}/${RID}:publish" "" "" auth "" "$(idem "pb2-${RUN}")"
call 409 POST "${C}" "$(run_body "${RID}" ${NET} 1300000)" "" auth "" "$(idem "after-publish-${RUN}")"

echo "== cloud-costs overview, breakdowns, trends, and forecasts"
CC_FROM="$(date -u -d "-7 days" +%Y-%m-%d)"
CC_TO="$(date -u +%Y-%m-%d)"
CC_Q="from=${CC_FROM}&to=${CC_TO}"
unauth GET "/api/v1/cloud-costs/overview?${CC_Q}"
call 400 GET "/api/v1/cloud-costs/overview?from=invalid&to=${CC_TO}"
expect_problem
call 200 GET "/api/v1/cloud-costs/overview?${CC_Q}"
expect_envelope
expect_keys .data tenantId period currency totalCost previousPeriodCost changePercent byProvider dataFreshness
call 400 GET "/api/v1/cloud-costs/accounts?${CC_Q}&limit=999"
expect_problem
for dim in accounts projects resources services; do
  call 200 GET "/api/v1/cloud-costs/${dim}?${CC_Q}"
  expect_envelope
  expect_keys .data items truncated partial
  expect '.meta.page.hasMore | type == "boolean"' "${dim} carries pagination meta"
done
call 400 GET "/api/v1/cloud-costs/trends?${CC_Q}&granularity=HOURLY"
expect_problem
call 200 GET "/api/v1/cloud-costs/trends?${CC_Q}&granularity=DAILY"
expect_envelope
expect_keys .data tenantId period granularity currency points dataFreshness
call 200 GET "/api/v1/cloud-costs/trends?${CC_Q}&granularity=MONTHLY"
expect_envelope
call 400 GET "/api/v1/cloud-costs/forecasts?horizonDays=9999"
expect_problem
call 200 GET "/api/v1/cloud-costs/forecasts?horizonDays=14"
expect_envelope
expect_keys .data tenantId horizonDays method currency confidencePercent points dataFreshness

echo "== cloud-costs budgets CRUD, ETag/If-Match, and RBAC"
BUDGET_BODY="{\"name\":\"budget-${RUN}\",\"scope\":{\"type\":\"TENANT\"},\"amount\":{\"amount\":\"500.00\",\"currency\":\"USD\"},\"period\":\"MONTHLY\",\"thresholds\":[{\"percent\":80,\"action\":\"NOTIFY\"}],\"notificationChannels\":[{\"type\":\"SLACK\",\"target\":\"#finops-alerts\"}]}"
unauth GET /api/v1/cloud-costs/budgets
unauth POST /api/v1/cloud-costs/budgets "${BUDGET_BODY}"
forbidden POST /api/v1/cloud-costs/budgets "${BUDGET_BODY}"
call 400 POST /api/v1/cloud-costs/budgets "${BUDGET_BODY}" "" auth none
expect_problem
call 400 POST /api/v1/cloud-costs/budgets '{"name":"x","unexpected":true}'
expect_problem
replay 201 POST /api/v1/cloud-costs/budgets "${BUDGET_BODY}"
expect_envelope
expect_keys .data tenantId budgetId name scope amount period thresholds notificationChannels status currentSpend version createdAt updatedAt
BID="$(field '.data.budgetId')"
BETAG="$(hdr ETag)"
[[ -n "${BID}" && -n "${BETAG}" ]] && ok "budget ${BID} created with ETag ${BETAG}" || fail "missing budgetId or ETag"
call 409 POST /api/v1/cloud-costs/budgets "${BUDGET_BODY}"
expect_problem
call 200 GET /api/v1/cloud-costs/budgets
expect_envelope
expect "[.data.items[]?.budgetId] | index(\"${BID}\") != null" "created budget is listed"
call 400 GET "/api/v1/cloud-costs/budgets?limit=999"
expect_problem
PATCH_BODY="{\"name\":\"budget-upd-${RUN}\",\"amount\":{\"amount\":\"750.00\",\"currency\":\"USD\"}}"
call 428 PATCH "/api/v1/cloud-costs/budgets/${BID}" "${PATCH_BODY}"
expect_problem
call 412 PATCH "/api/v1/cloud-costs/budgets/${BID}" "${PATCH_BODY}" '"99"'
expect_problem
call 200 PATCH "/api/v1/cloud-costs/budgets/${BID}" "${PATCH_BODY}" "${BETAG}"
expect_envelope
expect '.data.version == 2' "budget version incremented to 2"
BETAG2="$(hdr ETag)"
call 404 PATCH "/api/v1/cloud-costs/budgets/cbud_missing_${RUN}" "${PATCH_BODY}" '"1"'
expect_problem
call 428 DELETE "/api/v1/cloud-costs/budgets/${BID}"
expect_problem
call 412 DELETE "/api/v1/cloud-costs/budgets/${BID}" "" '"1"'
expect_problem
call 204 DELETE "/api/v1/cloud-costs/budgets/${BID}" "" "${BETAG2}"
call 404 DELETE "/api/v1/cloud-costs/budgets/${BID}" "" "${BETAG2}"
expect_problem
cc_finish
