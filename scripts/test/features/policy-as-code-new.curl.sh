#!/usr/bin/env bash
# PATCH /api/v1/policies/{id} and POST /api/v1/terraform/plans/{planId}/policy-check.
# Contract: src/api/contracts/openapi/policy-as-code/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
# Policy rows are keyed by a UUID tenant.
TENANT_ID="$(cat /proc/sys/kernel/random/uuid)"
cc_init policy-as-code-new

echo "== create -> read -> update"
call 201 POST /api/v1/policies "{\"externalId\":\"SEC-${RUN}\",\"name\":\"Restricted Pod Security ${RUN}\",\"description\":\"Disallow privileged containers\",\"severity\":\"CRITICAL\",\"enforcementPoint\":\"CEL\",\"ruleExpression\":\"privileged == false\",\"exceptable\":true,\"detectionPair\":\"DET-01\",\"source\":\"API\"}"
ID="$(field '.data.id // .data.ID')"
VER="$(field '.data.version // .data.Version')"
P="/api/v1/policies/${ID}?tenantId=${TENANT_ID}"
call 200 GET "${P}"
expect "(.data.id // .data.ID) == \"${ID}\"" "policy read"
# The contract requires this operation; the router mounts only GET and POST today, so this fails with 405 until it is built.
call 200 PATCH "${P}" '{"description":"Disallow privileged containers in every namespace"}' "${VER}"
call 200 GET "${P}"
expect '(.data.description // .data.Description) == "Disallow privileged containers in every namespace"' "update persisted"

echo "== terraform plan policy check"
# A real plan needs a Terraform runner, so only the fail-closed paths are asserted.
CHECK="/api/v1/terraform/plans/pln_missing_${RUN}/policy-check"
unauth POST "${CHECK}"
forbidden POST "${CHECK}"
call 404 POST "${CHECK}"
expect_problem
call 400 POST '/api/v1/terraform/plans/bad!plan/policy-check'
expect_problem
cc_finish
