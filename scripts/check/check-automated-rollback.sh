#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import glob
import os
import re
import yaml

ctx = yaml.safe_load(open("src/features/automated-rollback/context.yml"))
assert ctx.get("entities"), "DC-10: automated-rollback/context.yml missing entities"
for ent in ctx["entities"]:
    assert ent.get("invariants"), f"DC-12: entity {ent['entity']} missing invariants"

reg = yaml.safe_load(open("integrations.yml"))
entries = [e for e in reg["integrations"] if e.get("owner_feature") == "automated-rollback" or e.get("provider_feature") == "automated-rollback"]
assert len(entries) == 10, f"expected 10 automated-rollback integrations, got {len(entries)}"
for e in entries:
    for k, v in e.get("parameters", {}).items():
        assert v.get("formula", "").startswith("M-"), f"M-R1: {e['id']}.{k} missing M-xx formula"
        assert v.get("source"), f"I-19a: {e['id']}.{k} missing source"

m1 = open("src/features/automated-rollback/database/migrations/20261208120000_create_automated_rollback_schema.up.sql").read()
m2 = open("src/features/automated-rollback/database/migrations/20261208130000_enforce_automated_rollback_full_rls_and_tenant_isolation.up.sql").read()
assert "PRIMARY KEY (tenant_id, id)" in m1, "DC-17: missing composite tenant-safe primary key"
assert "ON DELETE CASCADE" not in m1 and "ON DELETE CASCADE" not in m2, "DC-18: ON DELETE CASCADE forbidden"
assert "NOT VALID" in m1 and "VALIDATE CONSTRAINT" in m1, "DC-118: missing lock-safe NOT VALID + VALIDATE"
assert "REVOKE ALL ON SCHEMA automated_rollback FROM PUBLIC" in m2, "DC-171: missing PUBLIC revoke"
for tbl in ("tenant_ref", "rollback_events", "service_freezes", "outbox", "processed_events"):
    assert f"ALTER TABLE automated_rollback.{tbl} FORCE ROW LEVEL SECURITY" in m2, f"DC-72: missing FORCE ROW LEVEL SECURITY on {tbl}"

sql_re = re.compile(r'(SELECT\s+.+\s+FROM|INSERT\s+INTO|UPDATE\s+\S+\s+SET|DELETE\s+FROM|sum\(rate\()', re.I)
for gf in sorted(glob.glob("src/features/automated-rollback/**/*.go", recursive=True)):
    norm = gf.replace("\\", "/")
    if "/infrastructure/queries/" in norm or "/database/" in norm:
        continue
    src = open(gf).read()
    for m in sql_re.finditer(src):
        raise AssertionError(f"SQL-0/QUERY-0: query literal {m.group(0)!r} found outside queries/ in {norm}")

print("check-automated-rollback: all contract, RLS, and query-isolation checks OK")
PY

go vet ./src/features/automated-rollback/...
go test -v -race ./src/features/automated-rollback/...
