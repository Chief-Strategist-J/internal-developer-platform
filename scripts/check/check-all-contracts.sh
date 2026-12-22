#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import glob
import os
import re
import sys
import yaml

violations = []

VALID_NATURES = {"entity", "value", "ledger", "lookup", "projection"}
REQ_FIELD_KEYS = {"type", "null", "default", "normalize", "constraints", "mutability", "data_class"}
VALID_DEGRADATIONS = {"fail-closed", "fail-open", "serve-stale", "queue-for-later", "disable-capability"}
VALID_CLASSES = {"cross-feature", "cross-package", "outbound", "inbound", "control-plane", "data", "runtime-infra"}
VALID_CHANNELS = {"ask", "tell", "share", "reconcile"}
BRACE_PLACEHOLDER_RE = re.compile(r"\{[^{}]+\}")


def load_yaml_dict(path, rule_code):
    if not os.path.isfile(path) or os.path.getsize(path) == 0:
        violations.append(f"{rule_code}: {path} missing or empty")
        return None
    try:
        with open(path, encoding="utf-8") as fh:
            doc = yaml.safe_load(fh)
    except yaml.YAMLError as exc:
        violations.append(f"{rule_code}: {path} invalid YAML: {exc}")
        return None
    if not isinstance(doc, dict):
        violations.append(f"{rule_code}: {path} must be a YAML mapping")
        return None
    return doc


def has_brace_placeholder(val):
    if isinstance(val, str):
        return bool(BRACE_PLACEHOLDER_RE.search(val))
    if isinstance(val, list):
        return any(has_brace_placeholder(item) for item in val)
    if isinstance(val, dict):
        return any(has_brace_placeholder(item) for item in val.values())
    return False


def validate_param_block(owner, params):
    if not isinstance(params, dict) or len(params) == 0:
        violations.append(f"M-R1: {owner} missing non-empty parameters block")
        return
    for pk, pv in params.items():
        if not isinstance(pv, dict):
            violations.append(f"M-R1: {owner}.{pk} parameter must be a mapping")
            continue
        formula = str(pv.get("formula") or "").strip()
        if not formula.startswith("M-"):
            violations.append(f"M-R1: {owner}.{pk} missing M-xx formula")
        source = str(pv.get("source") or "").strip()
        if not source:
            violations.append(f"I-19a: {owner}.{pk} missing source")


active_features = sorted(
    d for d in glob.glob("src/features/*")
    if os.path.isdir(d) and glob.glob(f"{d}/**/*.go", recursive=True)
)
if not active_features:
    violations.append("no active Go features found under src/features/")

ctx_paths = sorted(set(
    [os.path.join(feat, "context.yml") for feat in active_features]
    + glob.glob("src/features/*/context.yml")
))
for ctx_path in ctx_paths:
    doc = load_yaml_dict(ctx_path, "DC-10")
    if doc is None:
        continue
    entities = doc.get("entities")
    if not isinstance(entities, list) or len(entities) == 0:
        violations.append(f"DC-10: {ctx_path} missing populated entities section")
        continue
    for ent in entities:
        if not isinstance(ent, dict):
            violations.append(f"DC-10: {ctx_path} entity entry must be a mapping")
            continue
        ename = str(ent.get("entity") or "<unknown>")
        nature = ent.get("nature")
        if nature not in VALID_NATURES:
            violations.append(f"DC-10: {ctx_path} entity '{ename}' invalid nature '{nature}'")
        if ent.get("criticality") == "critical" and ent.get("history") == "current-only":
            violations.append(f"DC-18: {ctx_path} critical entity '{ename}' cannot use history: current-only")
        fields = ent.get("fields")
        if fields is not None and not isinstance(fields, list):
            violations.append(f"DC-11: {ctx_path} entity '{ename}' fields must be a list")
        else:
            for fld in fields or []:
                if not isinstance(fld, dict):
                    violations.append(f"DC-11: {ctx_path} entity '{ename}' field must be a mapping")
                    continue
                fname = str(fld.get("name") or "<unknown>")
                fkeys = {"null" if k is None else str(k) for k in fld.keys()}
                missing = sorted(REQ_FIELD_KEYS - fkeys)
                if missing:
                    violations.append(f"DC-11: {ctx_path} {ename}.{fname} missing {missing}")
        invs = ent.get("invariants")
        if not isinstance(invs, list) or len(invs) == 0:
            violations.append(f"DC-12: {ctx_path} entity '{ename}' missing invariants")
        else:
            for inv in invs:
                if isinstance(inv, dict) and inv.get("text") and not str(inv.get("enforced_by") or "").strip():
                    violations.append(f"DC-12: {ctx_path} entity '{ename}' invariant missing enforced_by")

integ_doc = load_yaml_dict("integrations.yml", "I-01")
if integ_doc is not None:
    entries = integ_doc.get("integrations")
    if not isinstance(entries, list) or len(entries) == 0:
        violations.append("I-01: integrations.yml missing populated integrations list")
    else:
        for entry in entries:
            if not isinstance(entry, dict):
                violations.append("I-01: integrations.yml entry must be a mapping")
                continue
            eid = str(entry.get("id") or "<unknown>")
            cls = entry.get("class")
            if cls not in VALID_CLASSES:
                violations.append(f"I-00: integrations.yml {eid} invalid class '{cls}'")
            chn = entry.get("channel")
            if chn not in VALID_CHANNELS:
                violations.append(f"I-00: integrations.yml {eid} invalid channel '{chn}'")
            validate_param_block(f"integrations.yml {eid}", entry.get("parameters"))
            if any(re.search(r"(?i)fake|mock|stub|in-?memory", str(a)) for a in entry.get("adapters") or []):
                violations.append(f"NO-FAKES: integrations.yml {eid} registers a fake adapter")
            deg = entry.get("degradation")
            if deg not in VALID_DEGRADATIONS:
                violations.append(f"H-104: integrations.yml {eid} invalid degradation '{deg}'")
            idem = entry.get("idempotency")
            if idem is None or (isinstance(idem, str) and not idem.strip()):
                violations.append(f"H-07: integrations.yml {eid} missing idempotency")
            elif has_brace_placeholder(idem):
                violations.append(f"H-07: integrations.yml {eid} idempotency uses forbidden {{name}} placeholder")
    for proc in integ_doc.get("processes") or []:
        if isinstance(proc, dict) and "parameters" in proc:
            pid = str(proc.get("id") or "<unknown>")
            validate_param_block(f"integrations.yml {pid}", proc.get("parameters"))

policy_doc = load_yaml_dict("integration-policy.yml", "I-06")
if policy_doc is not None:
    policy_params = policy_doc.get("parameters")
    if not isinstance(policy_params, dict) or len(policy_params) == 0:
        violations.append("I-06: integration-policy.yml missing non-empty parameters block")
    else:
        for pk, pv in policy_params.items():
            if not isinstance(pv, dict) or pv.get("value") is None or not str(pv.get("source") or "").strip():
                violations.append(f"I-06: integration-policy.yml {pk} missing value or source")

meta_doc = load_yaml_dict(".package-meta.yaml", "PKG-01")
if meta_doc is not None:
    for req_key in ("name", "language", "structure_contract"):
        if not str(meta_doc.get(req_key) or "").strip():
            violations.append(f"PKG-01: .package-meta.yaml missing {req_key}")

if not os.path.isfile("contracts/openapi/v1.yaml") or os.path.getsize("contracts/openapi/v1.yaml") == 0:
    violations.append("OpenAPI: contracts/openapi/v1.yaml missing or empty")
if not os.path.isfile("CODEOWNERS") or os.path.getsize("CODEOWNERS") == 0:
    violations.append("I-02: CODEOWNERS file missing or empty")
for smoke_path in sorted(glob.glob("scripts/**/*smoke*", recursive=True)):
    violations.append(f"LIVE-ONLY: smoke script forbidden {smoke_path}")
for feat in active_features:
    if not glob.glob(f"{feat}/tests/*architecture_test.go"):
        violations.append(f"ARCH-01: {feat}/tests missing *_architecture_test.go")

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
dm01_re = re.compile(r'(?:\b(?:time\.(?:Now|Since|Until)|uuid\.New(?:String|Random|V4|V6|V7)?|os\.(?:Getenv|LookupEnv))\b|"math/rand(?:/v2)?")')

for f in sorted(glob.glob("src/**/*.go", recursive=True)):
    if f.endswith("_test.go") or f.endswith(".pb.go"):
        continue
    lines = open(f, encoding="utf-8").read().splitlines()
    allow_sql = ("/queries/" in f) or ("/database/" in f) or f.endswith(".queries.go")
    is_domain = f.startswith("src/features/") and "/internal/domain/" in f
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
        code_no_block = re.sub(r"/\*.*?\*/", "", code)
        if in_func and "//" in s and "http://" not in s and "https://" not in s and "://" not in s:
            violations.append(f"CMT-0: {f}:{i} inline comment in {func_name}")

        if is_domain and dm01_re.search(code_no_block):
            violations.append(f"DM-01: {f}:{i} forbidden non-deterministic or env call in domain package")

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

# No new fakes: only the types already listed in the baseline may exist, and the list only shrinks.
fake_type = re.compile(r"^type\s+(\w*(?:[Ff]ake|[Mm]ock|[Ss]tub|[Ii]n[Mm]emory)\w*)", re.MULTILINE)
with open("scripts/check/test-fakes-baseline.txt", encoding="utf-8") as fh:
    allowed_fakes = set(fh.read().split("\n"))
for path in sorted(glob.glob("src/**/*.go", recursive=True)):
    with open(path, encoding="utf-8") as fh:
        for name in fake_type.findall(fh.read()):
            if f"{path} {name}" not in allowed_fakes:
                violations.append(f"NO-FAKES: {path} declares {name}; use the real system")

if violations:
    print(f"check-all-contracts FAILED ({len(violations)} violation(s)):", file=sys.stderr)
    for v in violations:
        print(f"  - {v}", file=sys.stderr)
    sys.exit(1)

print(f"check-all-contracts OK ({len(active_features)} active features verified)")
PY

bash "${REPO_ROOT}/scripts/check/check-analysis-templates.sh"

go vet ./src/...
