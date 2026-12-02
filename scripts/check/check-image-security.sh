#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import yaml, sys

ctx = yaml.safe_load(open("src/features/image-security/context.yml"))
assert ctx.get("entities"), "DC-10: image-security/context.yml missing entities:"
for ent in ctx["entities"]:
    assert ent.get("invariants"), f"DC-12: entity {ent['entity']} missing invariants"

reg = yaml.safe_load(open("integrations.yml"))
img_entries = [e for e in reg["integrations"] if e.get("owner_feature") == "image-security" or e.get("provider_feature") == "image-security"]
assert len(img_entries) == 6, f"expected 6 image-security integrations, got {len(img_entries)}"
for e in img_entries:
    for k, v in e.get("parameters", {}).items():
        assert v.get("formula", "").startswith("M-"), f"M-R1: {e['id']}.{k} missing M-xx formula"
        assert v.get("source"), f"I-19a: {e['id']}.{k} missing source"

v2_sql = open("src/features/image-security/database/migrations/20261130163000_upgrade_image_security_v2.up.sql").read()
assert "FORCE ROW LEVEL SECURITY" in v2_sql, "DC-72: missing FORCE ROW LEVEL SECURITY"
assert "ON DELETE CASCADE" not in v2_sql, "DC-18: ON DELETE CASCADE forbidden on critical tables"
assert "enforce_immutable_identity" in v2_sql, "DC-21: missing immutability trigger"

v3_sql = open("src/features/image-security/database/migrations/20261202140000_add_vex_and_quarantine.up.sql").read()
assert "PRIMARY KEY (tenant_id, id)" in v3_sql, "DC-17: missing composite tenant-safe primary key"
assert "FORCE ROW LEVEL SECURITY" in v3_sql, "DC-72: missing FORCE ROW LEVEL SECURITY in v3"
assert "ON DELETE CASCADE" not in v3_sql, "DC-18: ON DELETE CASCADE forbidden in v3"
print("check-image-security: contract checks OK")
PY

go vet ./src/features/image-security/...
go test -v -race ./src/features/image-security/...
