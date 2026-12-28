#!/usr/bin/env bash
# Routing reads and refusals against a running API (API_BASE, RBAC_BOOTSTRAP_SECRET); nothing is written to Git or the cluster.
set -euo pipefail
# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/curl_helpers.sh"

: "${API_BASE:?}" "${RBAC_BOOTSTRAP_SECRET:?}"
ADMIN="$(mint_tenant_admin_token "${API_BASE}" "${RBAC_BOOTSTRAP_SECRET}" system-admin routing-curl)"
CLUSTER="/api/v1/clusters/${MESH_CLUSTER_ID:-default}/mesh"
UNKNOWN="routing-curl-unknown"
BODY_FILE="$(mktemp)"
FAILED=0
trap 'rm -f "${BODY_FILE}"' EXIT

# call <expected status> <method> <path> [json body]
call() {
  local expected="$1" method="$2" path="$3" body="${4:-}" status
  local args=(--noproxy "*" -s -o "${BODY_FILE}" -w '%{http_code}' -X "${method}" "${API_BASE}${path}"
    -H "Authorization: Bearer ${TOKEN:-${ADMIN}}")
  [ "${method}" = "GET" ] || args+=(-H "Idempotency-Key: routing-$(date +%s)-${RANDOM}")
  [ -z "${body}" ] || args+=(-H "Content-Type: application/json" -d "${body}")
  status="$(command curl "${args[@]}")"
  if [[ "${status}" =~ ^(${expected})$ ]]; then
    echo "[PASS] ${method} ${path} ${status}"
  else
    echo "[FAIL] ${method} ${path} expected ${expected} got ${status}: $(head -c 400 "${BODY_FILE}")"
    FAILED=1
  fi
}

call 200 GET "/api/v1/routing/platform-settings"
call 200 GET "/api/v1/routing/git-hosts"
for kind in gateways virtual-services destination-rules service-entries egress-gateways; do
  call 200 GET "${CLUSTER}/${kind}"
  call 404 GET "${CLUSTER}/${kind}/${UNKNOWN}"
  call "400|422" POST "${CLUSTER}/${kind}" '{}'
done
call "200|404" GET "${CLUSTER}/delivery-settings"
call 200 GET "/api/v1/network-changes"
for view in "" /diff /status; do
  call 404 GET "/api/v1/network-changes/${UNKNOWN}${view}"
done
for view in "" /history; do
  call "400|404" GET "/api/v1/apps/${UNKNOWN}/traffic-policy${view}"
done

TOKEN="$(command curl --noproxy "*" -s -X POST "${API_BASE}/api/v1/auth/token" -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{"subjectId":"routing-dev","tenantId":"routing-curl-tenant","roles":["Developer"],"ttlSeconds":600}' | jq -r '.data.accessToken // .accessToken')"
[ "${TOKEN}" != "null" ] || TOKEN="missing"
call 403 PUT "/api/v1/routing/platform-settings" '{}'
call 403 POST "/api/v1/routing/git-hosts" '{}'

[ "${FAILED}" -eq 0 ] || exit 1
echo "[PASS] routing"
