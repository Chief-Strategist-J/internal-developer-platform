#!/usr/bin/env bash
# Cost allocation: /api/v1/cost-allocation/runs, runs/{id}, runs/{id}:replay, runs/{id}:publish.
# Contract: src/api/contracts/openapi/cost-allocation/v1/openapi.yaml. Money is integer minor units sent as strings.
# The /api/v1/cloud-costs/* operations in the same spec have no backend yet: not exercised.
# Runs are append-only and published statements never change, so the run ids carry the run suffix and are left in place.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init cost-allocation

C=/api/v1/cost-allocation/runs
MONTH="$(date -u -d "$(date -u +%Y-%m-01) -1 month" +%Y-%m)"
CLIENT_HDR="X-Client-Id: finops-exporter-${FEATURE}"
idem() { printf 'X-Idempotency-Key: %s\n%s' "$1" "${CLIENT_HDR}"; }
run_body() {
  local run_id="$1" net="$2" compute="${3:-1240000}"
  cat <<JSON
{"runId":"${run_id}","invoiceMonth":"${MONTH}","source":"EXPORT",
 "lines":[
  {"id":"ln-compute","usageMonth":"${MONTH}","invoiceMonth":"${MONTH}","projectId":"acme-prod-gke","costType":"NODE_COMPUTE","namespace":"orders-prod","costMinor":"${compute}","creditsMinor":"40000","currency":"USD"},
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
call 422 POST "${C}" "$(run_body "run-${MONTH}-bad-money-${RUN}" ${NET} "12.50")" "" auth "" "$(idem "money-${RUN}")"
expect_problem
call 400 POST "${C}" "$(run_body "run-${MONTH}-nokey-${RUN}" ${NET})" "" auth none "${CLIENT_HDR}"
call 404 GET "${C}/run-${MONTH}-missing-${RUN}"
expect_problem
call 404 POST "${C}/run-${MONTH}-missing-${RUN}:replay" "" "" auth "" "$(idem "rp-missing-${RUN}")"
call 404 POST "${C}/run-${MONTH}-missing-${RUN}:publish" "" "" auth "" "$(idem "pb-missing-${RUN}")"

echo "== run, idempotent replay, conflict"
KEY="run-${RUN}"
call 201 POST "${C}" "$(run_body "${RID}" ${NET})" "" auth "" "$(idem "${KEY}")"
expect_envelope
expect '(.data.state // .state) == "RECONCILED"' "run reconciles against the invoice"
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
cc_finish
