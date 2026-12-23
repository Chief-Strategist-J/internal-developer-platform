#!/usr/bin/env bash
# Per-application and Docker host observability. The feature ships switched off, so every route must fail closed with 503.
# Contract: src/api/contracts/openapi/centralized-observability/v1/openapi.yaml.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init centralized-observability-new

# Well-formed ids; the kill switch answers before any lookup.
ID26="$(printf '%s' "${RUN}" | sha256sum | cut -c1-26)"
# shortcut: asserts the default (enable_centralized_observability=false); add 200 assertions once Loki/Prometheus are configured.
for path in "/api/v1/apps/app_${ID26}/health" "/api/v1/apps/app_${ID26}/metrics?stepSeconds=60" "/api/v1/apps/app_${ID26}/logs" \
  "/api/v1/apps/app_${ID26}/alerts" "/api/v1/docker/hosts/host_${ID26}/metrics?stepSeconds=60"; do
  unauth GET "${path}"
  call 503 GET "${path}"
  expect_problem
done
cc_finish
