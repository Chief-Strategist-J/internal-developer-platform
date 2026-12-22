#!/usr/bin/env bash
# Policy-as-Code Terraform Plan Policy Check: POST /api/v1/terraform/plans/{planId}/policy-check.
# Contract: src/api/contracts/openapi/policy-as-code/v1/openapi.yaml & src/features/policy-as-code.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init policy-as-code-tfp

MISS_PLAN="pln_missing_${RUN}"

echo "== unauthenticated, forbidden, validation, and missing plan"
unauth POST "/api/v1/terraform/plans/${MISS_PLAN}/policy-check"
forbidden POST "/api/v1/terraform/plans/${MISS_PLAN}/policy-check"
call 400 POST "/api/v1/terraform/plans/${MISS_PLAN}/policy-check" "" "" auth none
expect_problem
call 400 POST "/api/v1/terraform/plans/bad!plan/policy-check"
expect_problem
call "404 503" POST "/api/v1/terraform/plans/${MISS_PLAN}/policy-check"
expect_problem

echo "== existing workspace plan policy-check (if workspace has currentPlanId)"
call "200 403" GET "/api/v1/terraform/workspaces?limit=10"
if [[ "${CODE}" == "200" ]]; then
  REAL_PLAN="$(field '.data.items[]?.currentPlanId // empty' | head -n 1)"
  if [[ -n "${REAL_PLAN}" ]]; then
    call "200 409 410" POST "/api/v1/terraform/plans/${REAL_PLAN}/policy-check"
    if [[ "${CODE}" == "200" ]]; then
      expect_envelope
      expect_keys '.data' tenantId planId status evaluatedAt results
      replay 200 POST "/api/v1/terraform/plans/${REAL_PLAN}/policy-check" ""
    fi
  else
    note "no existing Terraform workspace with currentPlanId found for ${TENANT_ID}; 404/400/401/403 paths verified"
  fi
fi
cc_finish
