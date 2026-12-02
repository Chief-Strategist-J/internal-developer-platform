#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import yaml

ctx = yaml.safe_load(open("src/features/identity-integration/context.yml"))
assert ctx.get("entities"), "DC-10: identity-integration/context.yml missing entities"
for ent in ctx["entities"]:
    assert ent.get("invariants"), f"DC-12: entity {ent['entity']} missing invariants"

reg = yaml.safe_load(open("integrations.yml"))
id_entries = [
    e for e in reg["integrations"]
    if e.get("owner_feature") == "identity-integration" or e.get("provider_feature") == "identity-integration"
]
assert len(id_entries) == 6, f"expected 6 identity-integration integrations, got {len(id_entries)}"
for e in id_entries:
    for k, v in e.get("parameters", {}).items():
        assert v.get("formula", "").startswith("M-"), f"M-R1: {e['id']}.{k} missing M-xx formula"
        assert v.get("source"), f"I-19a: {e['id']}.{k} missing source"

sql = open("src/features/identity-integration/database/migrations/20261202160000_create_identity_integration_schema.up.sql").read()
assert "PRIMARY KEY (tenant_id, id)" in sql, "DC-17: missing composite tenant-safe primary key"
assert "FORCE ROW LEVEL SECURITY" in sql, "DC-72: missing FORCE ROW LEVEL SECURITY"
assert "ON DELETE CASCADE" not in sql, "DC-18: ON DELETE CASCADE forbidden"
assert "enforce_immutable_identity" in sql, "DC-21: missing immutability trigger"

openapi = yaml.safe_load(open("contracts/openapi/v1.yaml"))
required_paths = [
    "/api/v1/identity/oidc/authorize",
    "/api/v1/identity/oidc/callback",
    "/api/v1/identity/sessions:refresh",
    "/api/v1/identity/sessions:logout",
    "/api/v1/identity/oidc/backchannel-logout",
    "/api/v1/identity/ssf/events",
    "/api/v1/identity/scim/v2/Users",
    "/api/v1/identity/scim/v2/Groups",
    "/api/v1/identity/reconcile:trigger",
    "/api/v1/identity/group-mappings",
    "/api/v1/identity/group-mappings:approve",
    "/api/v1/identity/providers",
    "/api/v1/identity/issuers",
    "/api/v1/identity/ci-trust",
    "/api/v1/identity/tokens:exchange",
    "/api/v1/identity/break-glass:activate",
    "/api/v1/identity/users:approve",
    "/api/v1/identity/mfa:step-up",
    "/api/v1/identity/workload-identities",
    "/api/v1/identity/audit-logs",
]
for p in required_paths:
    assert p in openapi.get("paths", {}), f"OpenAPI missing path: {p}"
print("check-identity-integration: contract checks OK")
PY

go vet ./src/features/identity-integration/... ./src/features/deployment-orchestrator/... ./src/features/kubernetes-workload-provisioning/... ./src/app/bridges/...
go test -v -race ./src/features/identity-integration/... ./src/app/bridges/...
