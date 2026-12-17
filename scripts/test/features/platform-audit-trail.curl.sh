#!/usr/bin/env bash
# Platform audit trail: GET /api/v1/audit/events.
# Contract: src/api/contracts/openapi/platform-audit-trail/v1/openapi.yaml (closed query schema: limit, cursor).
# Writes a few audited actions first (secret create) so the tenant has events to page through.
set -Eeuo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/../lib/contract_curl.sh"
cc_init platform-audit-trail

A=/api/v1/audit/events
echo "== unauthenticated, forbidden, closed query schema"
unauth GET "${A}"
call 403 GET "${A}" "" "" developer
expect_problem
call 403 GET "${A}" "" "" auth "" "X-Tenant-Id: some-other-tenant"
expect '.code == "TENANT_MISMATCH"' "foreign tenant header is TENANT_MISMATCH"
call 400 GET "${A}?foo=bar"
expect_problem
call 400 GET "${A}?limit=1&limit=2"
call 400 GET "${A}?limit=0"
call 400 GET "${A}?limit=100000"
call 400 GET "${A}?cursor=forged.cursor"
call 405 POST "${A}" '{}'
expect_problem

echo "== events are returned in ascending (occurred_at, id) order and page with a keyset cursor"
call "200 201 409" POST /api/v1/secrets/tenant-key "{\"keyUri\":\"${SECRETS_KEY_URI:-dev://${TENANT_ID}}\"}"
call 201 POST /api/v1/secrets "{\"path\":\"audit/probe/api-key-${RUN}\",\"value\":\"probe-$(printf '%s' "${RUN}" | sha256sum | cut -c1-24)\"}"
call 200 GET "${A}?limit=2"
expect_envelope
expect '(.data|type=="array") and (.data|length) <= 2' "page size honoured"
expect '[.data[].occurredAt] == ([.data[].occurredAt] | sort)' "ascending occurredAt"
CUR="$(field '.meta.page.nextCursor // empty')"
if [[ -n "${CUR}" ]]; then
  call 200 GET "${A}?limit=2&cursor=${CUR}"
  expect_envelope
  call 400 GET "${A}?limit=3&cursor=${CUR}"
fi
cc_finish
