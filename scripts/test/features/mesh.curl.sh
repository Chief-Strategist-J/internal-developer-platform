#!/usr/bin/env bash
# Calls every mesh endpoint against a running API (API_BASE, RBAC_BOOTSTRAP_SECRET) and the cluster in KUBECONFIG.
set -euo pipefail
# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/curl_helpers.sh"

: "${API_BASE:?}" "${RBAC_BOOTSTRAP_SECRET:?}"
ADMIN="$(mint_tenant_admin_token "${API_BASE}" "${RBAC_BOOTSTRAP_SECRET}" system-admin mesh-curl)"
MESH="/api/v1/clusters/${MESH_CLUSTER_ID:-local}/mesh"
SETTINGS="/api/v1/mesh/settings"
NS="mesh-curl-$(date +%s)"
BODY_FILE="$(mktemp)"
FAILED=0
kubectl create namespace "${NS}" >/dev/null
trap 'kubectl delete namespace "${NS}" --wait=false >/dev/null; rm -f "${BODY_FILE}"' EXIT

# call <expected status> <method> <path> [json body]; the body of the answer is left in BODY_FILE.
call() {
  local expected="$1" method="$2" path="$3" body="${4:-}" trace status headers
  trace="$(printf '%016x%016x' "$(date +%s)" "$((RANDOM * RANDOM + 1))")"
  headers="$(mktemp)"
  local args=(--noproxy "*" -s -o "${BODY_FILE}" -D "${headers}" -w '%{http_code}' -X "${method}" "${API_BASE}${path}"
    -H "Authorization: Bearer ${TOKEN:-${ADMIN}}" -H "traceparent: 00-${trace}-0011223344556677-01")
  [ "${method}" = "GET" ] || args+=(-H "Idempotency-Key: mesh-${trace}")
  [ -z "${body}" ] || args+=(-H "Content-Type: application/json" -d "${body}")
  status="$(command curl "${args[@]}")"
  if [ "${status}" = "${expected}" ] && grep -qi "x-trace-id: ${trace}" "${headers}"; then
    echo "[PASS] ${method} ${path} ${status}"
  else
    echo "[FAIL] ${method} ${path} expected ${expected} got ${status}: $(head -c 400 "${BODY_FILE}")"
    FAILED=1
  fi
  rm -f "${headers}"
}

value() { jq -r "$1" "${BODY_FILE}"; }

call 200 GET "${SETTINGS}"
if [ "$(value .data.configured)" = "false" ]; then
  call 409 GET "${MESH}/status"
fi
SAVE="$(jq -nc --argjson v "$(value .data.version)" '{requestTimeoutSeconds: 10, maxItems: 500, defaultWindowSeconds: 300, maxWindowSeconds: 3600, windowChoicesMinutes: [5, 15, 60], version: $v}')"
call 200 PUT "${SETTINGS}" "${SAVE}"
call 412 PUT "${SETTINGS}" "${SAVE}"
call 422 PUT "${SETTINGS}" "$(jq -c '.maxItems = 0 | .version += 1' <<<"${SAVE}")"

for path in "" /status /version /capabilities /control-plane /namespaces /workloads /topology /services; do
  call 200 GET "${MESH}${path}"
done
ID="$(value '.data[] | select(.name == "istiod") | .id')"
for path in "" /versions /endpoints /dependencies /callers /traffic /routes /health; do
  call 200 GET "${MESH}/services/${ID}${path}"
done
call 400 GET "${MESH}/services/${ID}/health?window=999999"
call 404 GET "/api/v1/clusters/no-such-cluster/mesh/status"

call 200 POST "${MESH}/namespaces/${NS}/validate"
call 422 POST "${MESH}/namespaces/${NS}/enroll" '{"confirmNamespace":"wrong"}'
call 200 POST "${MESH}/namespaces/${NS}/enroll" "{\"confirmNamespace\":\"${NS}\"}"
call 200 POST "${MESH}/namespaces/${NS}/unenroll"
call 422 POST "${MESH}/namespaces/istio-system/enroll" '{"confirmNamespace":"istio-system"}'

TOKEN="$(command curl --noproxy "*" -s -X POST "${API_BASE}/api/v1/auth/token" -H "Content-Type: application/json" \
  -H "X-Bootstrap-Secret: ${RBAC_BOOTSTRAP_SECRET}" \
  -d '{"subjectId":"mesh-dev","tenantId":"mesh-curl-tenant","roles":["Developer"],"ttlSeconds":600}' | jq -r '.data.accessToken // .accessToken')"
[ "${TOKEN}" != "null" ] || TOKEN="missing"
call 404 GET "${MESH}/services/${ID}"
call 403 PUT "${SETTINGS}" "${SAVE}"
call 403 POST "${MESH}/namespaces/${NS}/enroll" "{\"confirmNamespace\":\"${NS}\"}"

[ "${FAILED}" -eq 0 ] || exit 1
echo "[PASS] mesh"
