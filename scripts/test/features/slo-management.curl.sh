#!/usr/bin/env bash
# SLO management: /api/v1/slo-management/*.
# Contract: src/api/contracts/openapi/slo-management/v1/openapi.yaml.
# Evaluation needs the metrics backend (Prometheus); when it is not configured the contract answers 503 and the check says so.
# Freeze overrides need VP/Director authority; when the minted admin token lacks it the contract answers 403 and the check says so.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init slo-management

S=/api/v1/slo-management
SVC="checkout-api-${RUN}"
slo_body() {
  printf '{"tenantId":"%s","serviceName":"%s","namespace":"payments-prod","ownerGroup":"payments-sre","name":"%s","sliKind":"%s","targetPpm":%s,"windowDays":30,"goodEventsQuery":"sum(rate(http_requests_total{service=\\"%s\\",code!~\\"5..\\"}[5m]))","totalEventsQuery":"sum(rate(http_requests_total{service=\\"%s\\"}[5m]))","minTrafficFloor":100,"minAbsoluteErrorCount":5,"freezeMode":"ENFORCE","crdFamily":"SLOTH"%s}' \
    "${TENANT_ID}" "$1" "$2" "$3" "$4" "$1" "$1" "${5:-}"
}

echo "== unauthenticated, forbidden, validation"
unauth GET "${S}/slos"
unauth POST "${S}/slos" "$(slo_body "${SVC}" "Checkout availability 30d" AVAILABILITY 999000)"
call 403 POST "${S}/slos" "$(slo_body "${SVC}" "Checkout availability 30d" AVAILABILITY 999000)" "" developer
call 400 POST "${S}/slos" '{"serviceName":"checkout-api"}'
expect_problem_detail
call 422 POST "${S}/slos" "$(slo_body "${SVC}" "Impossible target" AVAILABILITY 1000000)"
call 400 POST "${S}/slos" "$(slo_body "${SVC}" "Bad query" AVAILABILITY 999000 | sed 's/\[5m\]))/[5m]/g')"
call 422 POST "${S}/slos" "$(slo_body "${SVC}" "Latency without threshold" LATENCY 990000)"
call 403 POST "${S}/slos" "$(slo_body "${SVC}" "Cross tenant" AVAILABILITY 999000 | sed "s/\"tenantId\":\"${TENANT_ID}\"/\"tenantId\":\"another-tenant\"/")"

echo "== create, replay, conflict, read"
replay 201 POST "${S}/slos" "$(slo_body "${SVC}" "Checkout availability 30d" AVAILABILITY 999000)"
expect_envelope
expect_keys .data id publicId serviceName status version
SLO="$(field '.data.publicId // .data.id')"
call 409 POST "${S}/slos" "$(slo_body "${SVC}" "Checkout availability 30d" AVAILABILITY 999000)" "" auth "cc-slo-dup-${RUN}"
call 201 POST "${S}/slos" "$(slo_body "${SVC}" "Checkout p99 latency 30d" LATENCY 990000 ',"latencyThresholdMs":300')" "" auth "cc-slo-lat-${RUN}"
call 200 GET "${S}/slos/${SLO}"
expect_keys .data id serviceName namespace targetPpm windowDays freezeMode crdFamily status version
VERSION="$(field '.data.version')"
call 404 GET "${S}/slos/slo_missing${RUN}"
call 200 GET "${S}/slos?limit=1"
expect_page
call 400 GET "${S}/slos?limit=0"
call 400 GET "${S}/slos?cursor=forged.cursor"
call 200 GET "${S}/slos/${SLO}:crd"
call 404 GET "${S}/slos/slo_missing${RUN}:crd"

echo "== lifecycle (optimistic concurrency)"
call "400 412 428" POST "${S}/slos/${SLO}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":${VERSION}}"
call 412 POST "${S}/slos/${SLO}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":999}" '"999"'
call 409 POST "${S}/slos/${SLO}:lifecycle" '{"targetStatus":"PAUSED"}' "${VERSION}"
replay 200 POST "${S}/slos/${SLO}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":${VERSION}}" "${VERSION}"
expect '.data.status == "ACTIVE"' "SLO is ACTIVE"
call 409 POST "${S}/slos/${SLO}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":$((VERSION + 1))}" "$((VERSION + 1))"
call 404 POST "${S}/slos/slo_missing${RUN}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":1}" 1

echo "== evaluation (needs the metrics backend)"
external "Prometheus" "metrics backend not configured for the tenant" POST "${S}/slos/${SLO}:evaluate" "201 503" "{\"windowBucket\":\"$(date -u +%Y-%m-%dT%H:00:00Z)\"}"
call 404 POST "${S}/slos/slo_missing${RUN}:evaluate" '{}'
call 400 POST "${S}/slos/${SLO}:evaluate" '{"windowBucket":"yesterday"}'

echo "== budget gate"
call 200 GET "${S}/budget-gate?serviceName=${SVC}&deploymentType=FEATURE"
expect_envelope
expect_keys .data allowed freezeActive freezeMode reasonCode remainingBudgetPpm sloId
call 400 GET "${S}/budget-gate?serviceName=${SVC}&deploymentType=YOLO"
call 400 GET "${S}/budget-gate"
call 404 GET "${S}/budget-gate?serviceName=unknown-${RUN}&deploymentType=FEATURE"
call "200 409" POST "${S}/budget-gate:enforce" "{\"tenantId\":\"${TENANT_ID}\",\"serviceName\":\"${SVC}\",\"deploymentType\":\"FEATURE\",\"deploymentId\":\"deploy-${RUN}\"}"
call 400 POST "${S}/budget-gate:enforce" "{\"serviceName\":\"${SVC}\",\"deploymentType\":\"FEATURE\"}"
call 404 POST "${S}/budget-gate:enforce" "{\"serviceName\":\"unknown-${RUN}\",\"deploymentType\":\"HOTFIX\",\"deploymentId\":\"deploy-${RUN}\"}"

echo "== freeze overrides"
call "400 403" POST "${S}/overrides" "{\"sloId\":\"${SLO}\",\"justification\":\"\",\"ttlSeconds\":3600}"
call 404 POST "${S}/overrides" "{\"sloId\":\"slo_missing${RUN}\",\"justification\":\"Hotfix for card-network outage INC-${RUN}\",\"ttlSeconds\":3600}"
call "201 403 422" POST "${S}/overrides" "{\"tenantId\":\"${TENANT_ID}\",\"sloId\":\"${SLO}\",\"justification\":\"Emergency fix for card-network timeout, approved by VP Engineering INC-${RUN}\",\"ttlSeconds\":3600}"
if [[ "${CODE}" == "201" ]]; then
  expect_keys .data id publicId sloId status expiresAt rawToken version
  OV="$(field '.data.publicId // .data.id')"
  OVV="$(field '.data.version')"
  call 412 POST "${S}/overrides/${OV}:revoke" '{"reason":"incident closed","version":999}' '"999"'
  call 200 POST "${S}/overrides/${OV}:revoke" "{\"reason\":\"incident closed\",\"version\":${OVV}}" "${OVV}"
  call 409 POST "${S}/overrides/${OV}:revoke" "{\"reason\":\"incident closed\",\"version\":$((OVV + 1))}" "$((OVV + 1))"
else
  note "freeze override refused with ${CODE}: the minted token has no VP/Director authority; revoke checks skipped"
fi
call 404 POST "${S}/overrides/ovr_missing${RUN}:revoke" '{"reason":"cleanup"}' 1

echo "== monthly scorecards"
call 403 POST "${S}/scorecards" "{\"periodMonth\":\"$(month_now)\"}" "" developer
call 400 POST "${S}/scorecards" '{"periodMonth":"2026-13"}'
call 400 POST "${S}/scorecards" '{}'
replay 201 POST "${S}/scorecards" "{\"tenantId\":\"${TENANT_ID}\",\"periodMonth\":\"$(date -u -d "$(date -u +%Y-%m-01) -1 month" +%Y-%m)\"}"
expect_envelope
call 409 POST "${S}/scorecards" "{\"tenantId\":\"${TENANT_ID}\",\"periodMonth\":\"$(date -u -d "$(date -u +%Y-%m-01) -1 month" +%Y-%m)\"}" "" auth "cc-sc-dup-${RUN}"
call 200 GET "${S}/scorecards?limit=5"
expect_page

echo "== retire"
call 200 GET "${S}/slos/${SLO}"
call 200 POST "${S}/slos/${SLO}:lifecycle" "{\"targetStatus\":\"RETIRED\",\"version\":$(field '.data.version')}" "$(field '.data.version')"
cc_finish
