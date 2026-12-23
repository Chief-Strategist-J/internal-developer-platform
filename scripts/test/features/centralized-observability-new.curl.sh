#!/usr/bin/env bash
# Per-application and Docker host observability. An unknown application or host must answer 404.
# Contract: src/api/contracts/openapi/centralized-observability/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init centralized-observability-new

# Well-formed ids that do not exist.
ID26="$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
# shortcut: no 200 assertions for these routes, they need a deployed application and a Docker host.
for path in "/api/v1/apps/app_${ID26}/health" "/api/v1/apps/app_${ID26}/metrics?stepSeconds=60" "/api/v1/apps/app_${ID26}/logs" \
  "/api/v1/apps/app_${ID26}/alerts" "/api/v1/docker/hosts/host_${ID26}/metrics?stepSeconds=60"; do
  unauth GET "${path}"
  call 404 GET "${path}"
  expect_problem
done
cc_finish
