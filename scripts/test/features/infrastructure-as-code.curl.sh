#!/usr/bin/env bash
# Infrastructure as code (implemented API): /api/v1/iac/*.
# Contract: the /api/v1/iac/* operations in src/api/contracts/openapi/v1.yaml and the catalogue in config/default.yaml iac.catalog.
# The per-feature spec openapi/infrastructure-as-code/v1 describes the Terraform / cloud-connection program (cloud-connections,
# infrastructure-templates|projects, terraform/*, iac/regions, apps/{appId}/infrastructure-targets) which has no backend yet: not exercised.
# Planning and applying need the engine, SCM and state adapters (iac.kill_switch.*); when they are not configured the API
# fails closed and the checks accept 503/424 and print a NOTE.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init infrastructure-as-code

I=/api/v1/iac
MODULE="${IAC_MODULE:-postgres-database}"
MODVER="${IAC_MODULE_VERSION:-1.0.0}"
CLOUD="${IAC_CLOUD:-gcp}"
inputs() { printf '{"size_class":"small","data_class":"confidential","justification":"orders-ledger staging database for release rehearsal %s","schedule":"office-hours","backup_class":"standard"}' "${RUN}"; }
req() { printf '{"cloud":"%s","env":"%s","module":"%s","version":"%s","inputs":%s}' "${CLOUD}" "$1" "${MODULE}" "${MODVER}" "$2"; }

echo "== unauthenticated, forbidden"
for p in modules runs resources cost savings drift settings; do unauth GET "${I}/${p}"; done
unauth POST "${I}/requests:plan" "$(req staging "$(inputs)")"
call 403 POST "${I}/requests" "$(req staging "$(inputs)")" "" developer
call 403 PUT "${I}/settings" '{"budgetUsd":5000,"changeThresholdUsd":500}' '"1"' developer

echo "== catalogue and pricing"
call 200 GET "${I}/modules"
expect '.data | length >= 1' "module catalogue is not empty"
call 200 GET "${I}/modules/${MODULE}/versions/${MODVER}/price"
call 404 GET "${I}/modules/unknown-module-${RUN}/versions/${MODVER}/price"
call 400 GET "${I}/modules/${MODULE}/versions/not-semver/price"

echo "== plan preview and request validation"
call 400 POST "${I}/requests:plan" '{"cloud":"gcp"}'
expect_problem
call 422 POST "${I}/requests:plan" "$(req staging '{"size_class":"gigantic","data_class":"confidential"}')"
expect_problem
call 422 POST "${I}/requests:plan" "$(req staging '{"size_class":"small"}')"
call 422 POST "${I}/requests:plan" "$(req staging "$(inputs)" | sed 's/"module":"[^"]*"/"module":"no-such-module"/')"
call 422 POST "${I}/requests:plan" "$(req staging "$(inputs)" | sed 's/"cloud":"gcp"/"cloud":"azure"/')"
external "IaC engine" "iac.kill_switch.engine / runner not configured" POST "${I}/requests:plan" "200 409 422 424 503" "$(req staging "$(inputs)")"
[[ "${CODE}" != "200" ]] || expect 'has("data")' "plan preview carries data"

echo "== create run, replay, approve, cancel"
external "IaC engine, SCM and state adapters" "iac.kill_switch.* / runner not configured" POST "${I}/requests" "202 409 422 424 503" "$(req staging "$(inputs)")"
RUNID=""
if [[ "${CODE}" == "202" ]]; then
  expect 'has("data")' "run accepted with data"
  RUNID="$(field '.data.runId // .data.id // empty')"
  replay 202 POST "${I}/requests" "$(req staging "$(inputs)")"
fi
call 200 GET "${I}/runs"
if [[ -n "${RUNID}" ]]; then
  call 200 GET "${I}/runs/${RUNID}"
  call 400 POST "${I}/runs/${RUNID}:approve" '{}'
  call "200 409 422" POST "${I}/runs/${RUNID}:approve" "{\"planHash\":\"$(digest "${RUNID}")\"}"
  call 200 GET "${I}/runs/${RUNID}/events"
  call "200 409 422" POST "${I}/runs/${RUNID}:cancel" '{"reason":"rehearsal finished"}'
else
  call 404 GET "${I}/runs/run_missing${RUN}"
  call 404 POST "${I}/runs/run_missing${RUN}:approve" "{\"planHash\":\"$(digest missing)\"}"
  call 404 POST "${I}/runs/run_missing${RUN}:cancel" '{"reason":"cleanup"}'
  call 404 GET "${I}/runs/run_missing${RUN}/events"
fi

echo "== resources"
call 200 GET "${I}/resources"
call 400 GET "${I}/resources?env=moonbase"
call 404 PATCH "${I}/resources/res_missing${RUN}" '{"inputs":{"size_class":"medium"}}' '"1"'
call 428 PATCH "${I}/resources/res_missing${RUN}" '{"inputs":{"size_class":"medium"}}'
call 400 PATCH "${I}/resources/res_missing${RUN}" '{}' '"1"'
call 404 DELETE "${I}/resources/res_missing${RUN}" '{"retentionDecision":"snapshot-then-delete"}' '"1"'

echo "== cost, savings, drift, settings"
call 200 GET "${I}/cost"
call 200 GET "${I}/savings"
call 404 POST "${I}/savings/sav_missing${RUN}:accept"
call 200 GET "${I}/drift"
call 404 POST "${I}/drift/drift_missing${RUN}:resolve" '{"action":"codify"}'
call 400 POST "${I}/drift/drift_missing${RUN}:resolve" '{"action":"ignore"}'
call 200 GET "${I}/settings"
ET="$(hdr ETag)"
call 400 PUT "${I}/settings" '{"budgetUsd":"lots"}' "${ET:-1}"
call 428 PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}'
call 412 PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}' '"0"'
call "200 409" PUT "${I}/settings" '{"budgetUsd":8000,"changeThresholdUsd":750}' "${ET:-1}"
cc_finish
