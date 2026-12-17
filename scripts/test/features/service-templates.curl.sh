#!/usr/bin/env bash
# Service templates: /api/v1/service-templates/*.
# Contract: src/api/contracts/openapi/service-templates/v1/openapi.yaml.
# Publishing verifies a signed git tag, reviews and a sandbox build. Provide a real signed release to run the full lifecycle:
#   TEMPLATE_REPO_URL, TEMPLATE_COMMIT_SHA, TEMPLATE_TAG_SIGNATURE, TEMPLATE_SIGNED_BY_KEY_ID, TEMPLATE_POLICY_SHA
# Without them the publish is asserted to fail closed with 422 and the dependent operations are checked against missing ids.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init service-templates

T=/api/v1/service-templates
TID="go-http-service"
SEMVER="2.$((RUN % 100000)).0"
publish_body() {
  printf '{"tenantId":"%s","templateId":"%s","name":"Go HTTP service (golden path)","runtime":"go1.23","variant":"STATELESS","semver":"%s","commitSha":"%s","tagSignature":"%s","signedByKeyId":"%s","reviewedByPlatform":true,"reviewedBySecurity":true,"ownerGroup":"platform-engineering","allowedGroups":["payments-eng","orders-eng"],"repoUrl":"%s","policySha":"%s","secretScanClean":true,"sandboxBuildPassed":true,"goldenPathEvidence":{"scaffoldedServices":14,"medianTimeToFirstDeploySeconds":1260}}' \
    "${TENANT_ID}" "${TID}" "${SEMVER}" "${TEMPLATE_COMMIT_SHA:-$(printf '%s' "${RUN}" | sha1sum | cut -d' ' -f1)}" \
    "${TEMPLATE_TAG_SIGNATURE:-$(printf '%s' "sig-${RUN}" | base64)}" "${TEMPLATE_SIGNED_BY_KEY_ID:-platform-release-key-1}" \
    "${TEMPLATE_REPO_URL:-https://github.com/acme-corp/go-http-service-template}" "${TEMPLATE_POLICY_SHA:-$(printf '%s' "policy-${RUN}" | sha1sum | cut -d' ' -f1)}"
}

echo "== unauthenticated, forbidden, validation"
unauth GET "${T}"
unauth POST "${T}" "$(publish_body)"
call 403 POST "${T}" "$(publish_body)" "" developer
call 400 POST "${T}" '{"templateId":"go-http-service"}'
expect_problem_detail
call 400 POST "${T}" "$(publish_body | sed 's/"variant":"STATELESS"/"variant":"SERVERLESS"/')"
call 400 POST "${T}" "$(publish_body | sed "s/\"semver\":\"${SEMVER}\"/\"semver\":\"v2\"/")"
call 200 GET "${T}?limit=5"
expect_page
call 400 GET "${T}?limit=0"
call 400 GET "${T}?cursor=forged.cursor"
call 404 GET "${T}/tpl_missing${RUN}"
call 400 GET "${T}/lineage?limit=0"
call 200 GET "${T}/lineage?limit=5"
expect_page

echo "== publish"
if [[ -n "${TEMPLATE_TAG_SIGNATURE:-}" ]]; then
  replay 201 POST "${T}" "$(publish_body)"
  expect_envelope
  expect_keys .data id publicId templateId semver status version createdAt
  TPL="$(field '.data.publicId // .data.id')"
  call 409 POST "${T}" "$(publish_body)" "" auth "cc-tpl-dup-${RUN}"
else
  call 422 POST "${T}" "$(publish_body)"
  expect_problem_detail
  note "no signed release in the environment (TEMPLATE_TAG_SIGNATURE ...): the signature check failed closed with 422 as the contract documents; lifecycle, instantiate and upgrade run against missing ids only"
  TPL="tpl_missing${RUN}"
fi

echo "== lifecycle, instantiate, lineage"
LC=404
[[ "${TPL}" == tpl_missing* ]] || LC=200
call "${LC}" GET "${T}/${TPL}"
VER="$(field '.data.version // 1')"
call "${LC} 404" POST "${T}/${TPL}:lifecycle" "{\"targetStatus\":\"DEPRECATED\",\"reason\":\"superseded by ${TID} 3.x\",\"version\":${VER}}" "${VER}"
call 400 POST "${T}/${TPL}:lifecycle" '{"targetStatus":"ARCHIVED","version":1}' 1
call "${LC} 404" POST "${T}/${TPL}:lifecycle" "{\"targetStatus\":\"ACTIVE\",\"version\":${VER}}" "${VER}"
INST="{\"tenantId\":\"${TENANT_ID}\",\"serviceName\":\"invoice-export-${RUN}\",\"namespace\":\"billing-prod\",\"ownerGroup\":\"billing-eng\",\"costCenter\":\"cc-4107\",\"environment\":\"staging\",\"imageRef\":\"ghcr.io/acme-corp/invoice-export@$(digest invoice-export)\",\"incidentTier\":\"tier-2\",\"onCallPager\":\"billing-oncall\",\"runbookUrl\":\"https://runbooks.acme-corp.io/billing/invoice-export\",\"answers\":[{\"key\":\"http_port\",\"value\":\"8080\"},{\"key\":\"datastore\",\"value\":\"postgres\"}]}"
call 400 POST "${T}/${TPL}:instantiate" '{"serviceName":"../../etc/passwd"}'
call 400 POST "${T}/${TPL}:instantiate" "$(printf '%s' "${INST}" | sed "s/invoice-export-${RUN}/..\\/..\\/etc/")"
call 403 POST "${T}/${TPL}:instantiate" "${INST}" "" developer
if [[ "${LC}" == 200 ]]; then
  replay 201 POST "${T}/${TPL}:instantiate" "${INST}"
  expect_keys .data id publicId state
  IN="$(field '.data.publicId // .data.id')"
  call 409 POST "${T}/${TPL}:instantiate" "${INST}" "" auth "cc-inst-dup-${RUN}"
  call 200 GET "${T}/instantiations/${IN}"
  IV="$(field '.data.version')"
  call 412 POST "${T}/instantiations/${IN}:workload-status" '{"observedReady":true,"rejected":false,"version":999}' '"999"'
  call 200 POST "${T}/instantiations/${IN}:workload-status" "{\"observedReady\":true,\"rejected\":false,\"version\":${IV}}" "${IV}"
  call 200 GET "${T}/lineage?limit=5"
else
  call "404 422" POST "${T}/${TPL}:instantiate" "${INST}"
  call 404 GET "${T}/instantiations/inst_missing${RUN}"
  call 404 POST "${T}/instantiations/inst_missing${RUN}:workload-status" '{"observedReady":true,"rejected":false,"version":1}' 1
fi

echo "== fleet upgrades"
call 400 POST "${T}/${TPL}:upgrade-fleet" "{\"tenantId\":\"${TENANT_ID}\",\"class\":\"WEEKLY\"}"
call 400 POST "${T}/${TPL}:upgrade-fleet" '{}'
call "200 404 422" POST "${T}/${TPL}:upgrade-fleet" "{\"tenantId\":\"${TENANT_ID}\",\"class\":\"SECURITY\",\"cveId\":\"CVE-2026-31337\",\"templateFixedPre\":true}"
call 404 GET "${T}/upgrades/upg_missing${RUN}"
call 404 POST "${T}/upgrades/upg_missing${RUN}:resolve" '{"event":"CI_PASSED","ciPassed":true,"policyPassed":true,"version":1}' 1
call 400 POST "${T}/upgrades/upg_missing${RUN}:resolve" '{"event":"MERGE"}'
cc_finish
