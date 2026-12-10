#!/usr/bin/env bash

cleanup_ssp_test_data() {
  if [ -n "${DATABASE_URL:-}" ] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -c "DELETE FROM self_service_provisioning.provisioning_reservations WHERE normalized_name IN ('gke-fedramp-prod-01', 'gov-cloud-production/orders-prod/orders-sa'); DELETE FROM self_service_provisioning.provisioning_intents WHERE target_id IN ('gke-fedramp-prod-01', 'gov-cloud-production/orders-prod/orders-sa');" >/dev/null 2>&1 || true
  fi
}

cleanup_ca_test_data() {
  if [ -n "${DATABASE_URL:-}" ] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -c "ALTER TABLE cost_allocation.statement_lines DISABLE TRIGGER statement_lines_append_only; DELETE FROM cost_allocation.statement_lines WHERE run_id LIKE 'run-2026-10-%' OR run_id LIKE 'k8s-ca-run-%'; ALTER TABLE cost_allocation.statement_lines ENABLE TRIGGER statement_lines_append_only; DELETE FROM cost_allocation.allocation_runs WHERE id LIKE 'run-2026-10-%' OR id LIKE 'k8s-ca-run-%';" >/dev/null 2>&1 || true
  fi
}

cleanup_image_security_test_data() {
  if [ -n "${DATABASE_URL:-}" ] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -c "DELETE FROM image_security.runtime_digest_inventory WHERE tenant_id = 'imgsec-curl-tenant'; DELETE FROM image_security.security_waivers WHERE tenant_id = 'imgsec-curl-tenant'; DELETE FROM image_security.image_scan_transitions WHERE tenant_id = 'imgsec-curl-tenant'; DELETE FROM image_security.image_scans WHERE tenant_id = 'imgsec-curl-tenant'; DELETE FROM image_security.tenant_ref WHERE tenant_id = 'imgsec-curl-tenant';" >/dev/null 2>&1 || true
  fi
}

cleanup_em_test_data() {
  if [ -n "${DATABASE_URL:-}" ] && command -v psql >/dev/null 2>&1; then
    psql "${DATABASE_URL}" -c "SET app.statement_scope='platform'; DELETE FROM environment_management.operation_ledger WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.outbox_events WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.access_requests WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.promotions WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.cross_env_flows WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.ephemeral_previews WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.cidr_allocations WHERE tenant_id LIKE 'em-curl-tenant-%'; DELETE FROM environment_management.environments WHERE tenant_ref LIKE 'em-curl-tenant-%'; DELETE FROM cost_allocation.tenant_billing_accounts WHERE tenant_id LIKE 'em-curl-tenant-%';" >/dev/null 2>&1 || true
  fi
}

probe_traced_route() {
  local base_url="$1" token="$2" tenant="$3" method="$4" path="$5" expected_regex="$6" body="${7:-}" if_match="${8:-}"
  local trace_id
  trace_id="$(printf "%016x%016x" "$(date +%s)" "$RANDOM")"
  local hdrs=(-s -i --max-time 15 --noproxy "*" -X "${method}" "${base_url}${path}"
    -H "Authorization: Bearer ${token}"
    -H "X-Tenant-Id: ${tenant}"
    -H "Traceparent: 00-${trace_id}-0011223344556677-01"
    -H "Idempotency-Key: idem-probe-${trace_id}-${RANDOM}")
  if [ -n "${body}" ]; then
    hdrs+=(-H "Content-Type: application/json" -d "${body}")
  fi
  if [ "${method}" = "PATCH" ]; then
    hdrs+=(-H 'If-Match: "1"')
  fi
  if [ -n "${if_match}" ]; then
    hdrs+=(-H "If-Match: ${if_match}")
  fi
  local resp
  resp="$(command curl "${hdrs[@]}" || true)"
  if echo "${resp}" | grep -qE "HTTP/[0-9.]+ (${expected_regex})" && echo "${resp}" | grep -qi "X-Trace-Id: ${trace_id}"; then
    echo -e "\033[1;32m[PASS]\033[0m ${method} ${path} matched (${expected_regex}) + X-Trace-Id=${trace_id}"
  else
    echo "${resp}"
    echo -e "\033[1;31m[FAIL]\033[0m ${method} ${path} expected (${expected_regex}) + X-Trace-Id=${trace_id}"
    exit 1
  fi
}

probe_sse_stream_route() {
  local base_url="$1" token="$2" tenant="$3" path="$4" expected_regex="${5:-200|403}"
  local trace_id resp
  trace_id="$(printf "%016x%016x" "$(date +%s)" "$RANDOM")"
  resp="$(command curl -s -N -i --max-time 2 --noproxy "*" -X GET "${base_url}${path}" \
    -H "Authorization: Bearer ${token}" \
    -H "X-Tenant-Id: ${tenant}" \
    -H "Traceparent: 00-${trace_id}-0011223344556677-01" || true)"
  if echo "${resp}" | grep -qE "HTTP/[0-9.]+ (${expected_regex})" && echo "${resp}" | grep -qi "X-Trace-Id: ${trace_id}"; then
    echo -e "\033[1;32m[PASS]\033[0m SSE GET ${path} matched (${expected_regex}) + X-Trace-Id=${trace_id}"
  else
    echo "${resp}"
    echo -e "\033[1;31m[FAIL]\033[0m SSE GET ${path} expected (${expected_regex}) + X-Trace-Id=${trace_id}"
    exit 1
  fi
}

mint_tenant_admin_token() {
  local base_url="$1" secret="$2" tenant="$3" subject="${4:-tenant-admin}"
  local resp tok
  resp="$(command curl --noproxy "*" -s -X POST "${base_url}/api/v1/auth/token" \
    -H "Content-Type: application/json" \
    -H "X-Bootstrap-Secret: ${secret}" \
    -d "{\"subjectId\":\"${subject}\",\"tenantId\":\"${tenant}\",\"roles\":[\"PlatformAdmin\",\"Admin\"],\"ttlSeconds\":3600}")"
  tok="$(echo "${resp}" | grep -o '"accessToken":"[^"]*' | cut -d'"' -f4 || true)"
  if [ -z "${tok}" ]; then
    echo "Failed to mint PlatformAdmin JWT for tenant=${tenant}: ${resp}" >&2
    exit 1
  fi
  echo "${tok}"
}

curl() {
  local args=("$@")
  local joined=" ${args[*]} "
  local lower="${joined,,}"
  if [[ "${joined}" == *" 127.0.0.1:"* ]] && [[ "${lower}" != *"traceparent:"* ]]; then
    local tid
    tid="$(printf "%016x%016x" "$(date +%s)" "$((RANDOM * RANDOM + RANDOM))")"
    args+=(-H "Traceparent: 00-${tid}-0011223344556677-01")
  fi
  if [[ "${IDP_SKIP_IDEM:-0}" != "1" ]] && [[ "${joined}" =~ -X[[:space:]]+(POST|PUT|PATCH) ]] && [[ "${lower}" != *"idempotency-key:"* ]] && [[ "${joined}" != *"/api/v1/auth/token"* ]]; then
    args+=(-H "Idempotency-Key: idem-auto-$(date +%s%N)-${RANDOM}")
  fi
  command curl "${args[@]}"
}

# Calls every operation in the API definition. METHODS=ALL also sends writes with an empty body: throwaway server only.
sweep_all_apis() {
  local base_url="$1" token="$2" tenant="$3" methods="${METHODS:-GET}" method path status broken=0 total=0
  while read -r method path; do
    local args=(--noproxy "*" -s -o /dev/null -w '%{http_code}' --max-time 20 -X "${method}" "${base_url}${path}"
      -H "Authorization: Bearer ${token}" -H "X-Tenant-ID: ${tenant}")
    [ "${method}" != "GET" ] && args+=(-H "Content-Type: application/json" -H "Idempotency-Key: sweep-${RANDOM}${RANDOM}" -d '{}')
    status="$(command curl "${args[@]}" || true)"
    if [ "${status}" = "429" ]; then
      sleep 2
      status="$(command curl "${args[@]}" || true)"
    fi
    echo "${status} ${method} ${path}"
    total=$((total + 1))
    case "${status}" in 5* | 000) broken=$((broken + 1)) ;; esac
  done < <(python3 -I -c '
import re, sys, yaml
for path, item in yaml.safe_load(open("src/api/contracts/openapi/v1.yaml"))["paths"].items():
    for method in item:
        if method in ("get", "post", "put", "patch", "delete") and (sys.argv[1] == "ALL" or method == "get"):
            print(method.upper(), re.sub(r"\{[^}]+\}", "probe", path))
' "${methods}")
  echo "swept ${total} APIs, ${broken} server errors"
  [ "${broken}" -eq 0 ]
}
