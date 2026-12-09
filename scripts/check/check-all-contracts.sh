#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import glob
import os
import re
import sys

violations = []

active_features = sorted(
    d for d in glob.glob("src/features/*")
    if os.path.isdir(d) and glob.glob(f"{d}/**/*.go", recursive=True)
)
if not active_features:
    violations.append("no active Go features found under src/features/")

for feat in active_features:
    ctx_path = os.path.join(feat, "context.yml")
    if not os.path.isfile(ctx_path) or os.path.getsize(ctx_path) == 0:
        violations.append(f"DC-10: {ctx_path} missing or empty")
        continue
    ctx_lines = open(ctx_path, encoding="utf-8").read().splitlines()
    in_entities = False
    cur_entity = None
    entity_count = 0
    ent_crit = False
    ent_hist = ""
    section = ""
    cur_field = None
    field_keys = set()
    cur_inv_text = False
    cur_inv_enforcer = False
    has_inv_text = False
    req_field_keys = {"type", "null", "default", "normalize", "constraints", "mutability", "data_class"}

    def flush_field():
        if cur_field is not None:
            missing = sorted(req_field_keys - field_keys)
            if missing:
                violations.append(f"DC-11: {ctx_path} {cur_entity}.{cur_field} missing {missing}")

    def flush_inv():
        if cur_inv_text and not cur_inv_enforcer:
            violations.append(f"DC-12: {ctx_path} entity '{cur_entity}' invariant missing enforced_by")

    def flush_entity():
        flush_field()
        flush_inv()
        if cur_entity is not None:
            if not has_inv_text:
                violations.append(f"DC-12: {ctx_path} entity '{cur_entity}' missing invariants")
            if ent_crit and ent_hist == "current-only":
                violations.append(f"DC-18: {ctx_path} critical entity '{cur_entity}' cannot use history: current-only")

    for line in ctx_lines:
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        if indent == 0:
            if in_entities:
                flush_entity()
                cur_entity = None
                cur_field = None
                cur_inv_text = False
                in_entities = False
            if stripped == "entities:":
                in_entities = True
            elif stripped == "entities: []":
                violations.append(f"DC-10: {ctx_path} entities list cannot be empty")
            continue
        if in_entities:
            m_ent = re.match(r"^\s{2}-\s+entity:\s*(.+)$", line)
            if m_ent:
                flush_entity()
                cur_entity = m_ent.group(1).strip().strip('"\'')
                entity_count += 1
                ent_crit = False
                ent_hist = ""
                section = ""
                cur_field = None
                field_keys = set()
                cur_inv_text = False
                cur_inv_enforcer = False
                has_inv_text = False
                continue
            if cur_entity is not None:
                if indent == 4:
                    flush_field()
                    flush_inv()
                    cur_field = None
                    cur_inv_text = False
                    if stripped.startswith("criticality:"):
                        ent_crit = stripped.split(":", 1)[1].strip().strip('"\'') == "critical"
                    elif stripped.startswith("history:"):
                        ent_hist = stripped.split(":", 1)[1].strip().strip('"\'')
                    if stripped == "fields:":
                        section = "fields"
                    elif stripped == "invariants:":
                        section = "invariants"
                    else:
                        section = ""
                elif section == "fields":
                    m_fld = re.match(r"^\s{6}-\s+name:\s*(.+)$", line)
                    if m_fld:
                        flush_field()
                        cur_field = m_fld.group(1).strip().strip('"\'')
                        field_keys = set()
                    elif cur_field is not None and indent == 8 and ":" in stripped:
                        field_keys.add(stripped.split(":", 1)[0].strip().strip('"\''))
                elif section == "invariants":
                    if stripped.startswith("- text:"):
                        flush_inv()
                        cur_inv_text = True
                        cur_inv_enforcer = False
                        has_inv_text = True
                    elif cur_inv_text and indent == 8 and stripped.startswith("enforced_by:"):
                        if stripped.split(":", 1)[1].strip().strip('"\''):
                            cur_inv_enforcer = True
    if in_entities:
        flush_entity()
    if entity_count == 0:
        violations.append(f"DC-10: {ctx_path} missing populated entities section")

if not os.path.isfile("integrations.yml") or os.path.getsize("integrations.yml") == 0:
    violations.append("I-01: integrations.yml missing or empty")
else:
    lines = open("integrations.yml", encoding="utf-8").read().splitlines()
    in_params = False
    param_indent = -1
    cur_param = None
    has_formula = False
    has_source = False
    cur_id = "<unknown>"

    def flush_param():
        if cur_param is not None:
            if not has_formula:
                violations.append(f"M-R1: integrations.yml {cur_id}.{cur_param} missing M-xx formula")
            if not has_source:
                violations.append(f"I-19a: integrations.yml {cur_id}.{cur_param} missing source")

    for line in lines:
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        m_id = re.match(r"^\s*-\s+id:\s*(.+)$", line)
        if m_id:
            flush_param()
            cur_param = None
            in_params = False
            cur_id = m_id.group(1).strip().strip('"\'')
            continue
        if stripped == "parameters:":
            flush_param()
            cur_param = None
            in_params = True
            param_indent = indent
            continue
        if in_params:
            if indent <= param_indent:
                flush_param()
                cur_param = None
                in_params = False
                continue
            if indent == param_indent + 2 and stripped.endswith(":"):
                flush_param()
                cur_param = stripped[:-1].strip()
                has_formula = False
                has_source = False
            elif cur_param is not None:
                if stripped.startswith("formula:"):
                    val = stripped.split(":", 1)[1].strip().strip('"\'')
                    if val.startswith("M-"):
                        has_formula = True
                elif stripped.startswith("source:"):
                    val = stripped.split(":", 1)[1].strip().strip('"\'')
                    if val:
                        has_source = True
    flush_param()

if not os.path.isfile("contracts/openapi/v1.yaml") or os.path.getsize("contracts/openapi/v1.yaml") == 0:
    violations.append("OpenAPI: contracts/openapi/v1.yaml missing or empty")

sql_guards = [
    ("src/features/identity-integration/database/migrations/20261202160000_create_identity_integration_schema.up.sql", True, True, False),
    ("src/features/image-security/database/migrations/20261130163000_upgrade_image_security_v2.up.sql", False, True, False),
    ("src/features/image-security/database/migrations/20261202140000_add_vex_and_quarantine.up.sql", True, True, False),
    ("src/features/environment-management/database/migrations/20261207132000_replace_em_transitions_cascade.up.sql", False, True, True),
    ("src/features/environment-management/database/migrations/20261207132050_force_em_tenant_projects_rls.up.sql", False, True, True),
    ("src/features/role-based-access-control/database/migrations/20261207132100_replace_rbac_user_bindings_cascade.up.sql", False, False, True),
    ("src/features/role-based-access-control/database/migrations/20261207132200_replace_rbac_role_hierarchy_cascade.up.sql", False, False, True),
    ("src/features/cost-allocation/database/migrations/20261207152500_create_tenant_billing_accounts.up.sql", True, True, True),
    ("src/features/environment-management/database/migrations/20261207164500_add_ipam_cidr_and_soak_columns.up.sql", True, True, True),
]
for sql_path, require_pk, require_rls, require_bundle in sql_guards:
    if not os.path.isfile(sql_path):
        violations.append(f"SQL: missing required migration {sql_path}")
        continue
    sql = open(sql_path, encoding="utf-8").read()
    sql_code = re.sub(r"--[^\n]*", "", re.sub(r"/\*.*?\*/", "", sql, flags=re.S))
    if require_pk and "PRIMARY KEY (tenant_id, id)" not in sql_code:
        violations.append(f"DC-17: {sql_path} missing PRIMARY KEY (tenant_id, id)")
    if require_rls and "FORCE ROW LEVEL SECURITY" not in sql_code:
        violations.append(f"DC-72: {sql_path} missing FORCE ROW LEVEL SECURITY")
    if "ON DELETE CASCADE" in sql_code.upper():
        violations.append(f"DC-18: {sql_path} contains forbidden ON DELETE CASCADE")
    if require_bundle:
        down_path = sql_path[:-7] + ".down.sql"
        if not os.path.isfile(down_path) or os.path.getsize(down_path) == 0:
            violations.append(f"DC-117: missing or empty companion {down_path}")
        if "SET lock_timeout" not in sql_code or "SET statement_timeout" not in sql_code:
            violations.append(f"DC-117: {sql_path} missing lock_timeout/statement_timeout")
        if "-- lock_impact:" not in sql or "-- replica_impact:" not in sql or "-- compatibility:" not in sql:
            violations.append(f"DC-117: {sql_path} missing lock_impact/replica_impact/compatibility metadata")
        if "NOT VALID" not in sql_code and "FORCE ROW LEVEL SECURITY" not in sql_code:
            violations.append(f"DC-118: {sql_path} missing NOT VALID lock-safe FK recipe")

for feat in active_features:
    ups = sorted(glob.glob(f"{feat}/database/migrations/*.up.sql"))
    active_cascades = {}
    for u in ups:
        base = os.path.basename(u)
        ts = base.split("_", 1)[0]
        sql = open(u, encoding="utf-8").read()
        sql_code = re.sub(r"--[^\n]*", "", re.sub(r"/\*.*?\*/", "", sql, flags=re.S))
        if ts >= "20261207000000" and "ON DELETE CASCADE" in sql_code.upper():
            violations.append(f"DC-18: new migration {u} contains forbidden ON DELETE CASCADE")
        for m in re.finditer(r"CREATE TABLE(?:\s+IF NOT EXISTS)?\s+([^\s(]+)\s*\((.*?)\);", sql_code, re.S | re.I):
            tbl = m.group(1).split(".")[-1]
            if "ON DELETE CASCADE" in m.group(2).upper():
                active_cascades[tbl] = u
        for m in re.finditer(r"ALTER TABLE(?:\s+ONLY)?\s+([^\s]+)\s+(.*?);", sql_code, re.S | re.I):
            tbl = m.group(1).split(".")[-1]
            body = m.group(2).upper()
            if "ON DELETE RESTRICT" in body and tbl in active_cascades:
                del active_cascades[tbl]
            elif "ON DELETE CASCADE" in body:
                active_cascades[tbl] = u
    for tbl, src_file in sorted(active_cascades.items()):
        violations.append(f"DC-18: unresolved ON DELETE CASCADE on table '{tbl}' (from {src_file})")

sql_re = re.compile(r'"\s*(SELECT\s+.+\s+FROM|INSERT\s+INTO|UPDATE\s+\S+\s+SET|DELETE\s+FROM)\b', re.I)
raw_go_re = re.compile(r'(^|[\s;{}])go\s+(func\b|[a-zA-Z_][a-zA-Z0-9_.]*\s*\()')

for f in sorted(glob.glob("src/**/*.go", recursive=True)):
    if f.endswith("_test.go") or f.endswith(".pb.go"):
        continue
    lines = open(f, encoding="utf-8").read().splitlines()
    allow_sql = ("/queries/" in f) or ("/database/" in f) or f.endswith(".queries.go")
    depth = 0
    in_func = False
    func_start = 0
    func_name = ""
    non_blank = 0
    in_block = False

    for i, raw in enumerate(lines, 1):
        s = raw.strip()
        if in_block:
            if in_func:
                violations.append(f"CMT-0: {f}:{i} block comment inside {func_name}")
            if "*/" in s:
                in_block = False
            continue
        if s.startswith("/*"):
            if in_func:
                violations.append(f"CMT-0: {f}:{i} block comment inside {func_name}")
            if "*/" not in s:
                in_block = True
            continue
        if s.startswith("//"):
            if in_func:
                violations.append(f"CMT-0: {f}:{i} mid-function comment in {func_name}")
            continue

        code = s.split("//")[0]
        if in_func and "//" in s and "http://" not in s and "https://" not in s and "://" not in s:
            violations.append(f"CMT-0: {f}:{i} inline comment in {func_name}")

        if raw_go_re.search(code) and f != "src/infra/observability/instrument/launch.go":
            violations.append(f"OB-50: {f}:{i} raw goroutine must use instrument.Launch")
        if "&http.Client{" in code and f != "src/infra/clients/resilience/http_client.go":
            violations.append(f"I-146: {f}:{i} direct &http.Client must use resilience.NewHTTPClient")
        if ("os.Getenv(" in code or "os.LookupEnv(" in code) and not f.startswith("src/infra/config/"):
            violations.append(f"CFG-01: {f}:{i} direct env access outside src/infra/config")
        if f.startswith("src/features/environment-management/") and "NewMemory" in code:
            violations.append(f"P0: {f}:{i} references forbidden production NewMemory adapter")
        if f.startswith("src/features/environment-management/internal/") and any(m in code for m in ('"https://', '"http://', '"/v1/', '"/v2/', '"/v3/', '"/compute/v1/', '"/repos/', '"/api/v4/')):
            violations.append(f"G-09: {f}:{i} hardcoded external endpoint literal must come from config/endpoints.yaml")
        if not allow_sql and sql_re.search(code):
            violations.append(f"SQL-0: {f}:{i} inline SQL statement outside queries/")

        if not in_func and depth == 0 and s.startswith("func ") and ")" in s:
            rest = s[5:]
            if rest.startswith("("):
                rest = rest[rest.find(")") + 1:].strip()
            pstart = rest.find("(")
            pend = rest.find(")", pstart + 1) if pstart != -1 else -1
            if pstart != -1 and pend != -1:
                params = rest[pstart + 1:pend].strip()
                if params:
                    cnt, br = 1, 0
                    for ch in params:
                        if ch in "([{":
                            br += 1
                        elif ch in ")]}":
                            br -= 1
                        elif ch == "," and br == 0:
                            cnt += 1
                    if cnt > 5:
                        violations.append(f"PARAM-5: {f}:{i} function exceeds 5 parameters ({cnt})")

        if not in_func and depth == 0 and s.startswith("func ") and "{" in code:
            in_func = True
            func_start = i
            func_name = code.split("{")[0].strip()
            non_blank = 1
            depth += code.count("{") - code.count("}")
            if depth <= 0:
                in_func = False
                depth = 0
            continue

        if in_func:
            if s != "":
                non_blank += 1
            depth += code.count("{") - code.count("}")
            if depth <= 0:
                if non_blank > 30:
                    violations.append(f"LEN-30: {f}:{func_start} exceeds 30 lines ({non_blank}L): {func_name[:60]}")
                in_func = False
                depth = 0
        else:
            depth += code.count("{") - code.count("}")

if violations:
    print(f"check-all-contracts FAILED ({len(violations)} violation(s)):", file=sys.stderr)
    for v in violations:
        print(f"  - {v}", file=sys.stderr)
    sys.exit(1)

print(f"check-all-contracts OK ({len(active_features)} active features verified)")
PY

bash "${REPO_ROOT}/scripts/check/check-analysis-templates.sh"

go vet ./src/...
