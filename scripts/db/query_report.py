#!/usr/bin/env python3
"""Index, join and query report from PostgreSQL's own views and EXPLAIN. Read only.

Usage: scripts/db/query_report.py NAMESPACE POD DATABASE USER > report.html
EXPLAIN runs with GENERIC_PLAN (PostgreSQL 16+) and sequential scans disabled, so a
Seq Scan in a plan means no index can serve that query, however small the table is now.
"""
import collections, html, json, pathlib, re, subprocess, sys

NS, POD, DB, USER = sys.argv[1:5]


def psql(sql):
    cmd = ["kubectl", "-n", NS, "exec", "-i", POD, "--", "psql", "-U", USER, "-d", DB, "-qtA", "-F", "\t"]
    return subprocess.run(cmd, input=sql, capture_output=True, text=True, check=True)


def section(title, header, rows, limit=200):
    print(f"<h2>{html.escape(title)} <span>{len(rows)}</span></h2>")
    if not rows:
        print("<p>None.</p>")
        return
    print("<div class=scroll><table><tr>" + "".join(f"<th>{h}</th>" for h in header) + "</tr>")
    for row in rows[:limit]:
        print("<tr>" + "".join(f"<td>{html.escape(str(c))}</td>" for c in row) + "</tr>")
    print("</table></div>" + (f"<p>Showing {limit} of {len(rows)}.</p>" if len(rows) > limit else ""))


def table(title, header, sql):
    section(title, header, [r.split("\t") for r in psql(sql).stdout.splitlines() if r])


def queries():
    for path in sorted(pathlib.Path("src").rglob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        for name, body in re.findall(r"(\w+)\s*=\s*`\s*((?:SELECT|UPDATE|DELETE|WITH)\b[^`]*)`", path.read_text()):
            if re.search(r"\b(FROM|UPDATE)\s+\w+\.\w+", body):
                feature = path.parts[2] if path.parts[1] == "features" else path.parts[1]
                yield feature, name, body.strip().rstrip(";")


def walk(node):
    yield node
    for child in node.get("Plans", []):
        yield from walk(child)


def explain(found):
    script = "SET enable_seqscan = off;\n" + "".join(
        f"\\echo @@{i}\nEXPLAIN (GENERIC_PLAN, FORMAT JSON) {body};\n" for i, (_, _, body) in enumerate(found))
    chunks = re.split(r"(?m)^@@(\d+)\n", psql(script).stdout)
    plans = dict(zip(map(int, chunks[1::2]), chunks[2::2]))
    return {i: json.loads(text)[0]["Plan"] for i, text in plans.items() if text.strip()}


found = list(queries())
plans = explain(found)
joins, scans, filtered = collections.Counter(), [], []
for i, plan in plans.items():
    feature, name, _ = found[i]
    for node in walk(plan):
        kind = node["Node Type"]
        if kind in ("Nested Loop", "Hash Join", "Merge Join"):
            joins[(feature, name, kind)] += 1
        if kind == "Seq Scan" and node.get("Filter"):
            scans.append((feature, name, f'{node["Schema"] if "Schema" in node else ""}{node["Relation Name"]}', node["Filter"][:90]))
        elif kind.startswith("Index") and node.get("Filter"):
            filtered.append((feature, name, node.get("Index Name", ""), node["Filter"][:90]))

print(f"""<!doctype html><meta charset=utf-8><title>Database report: {DB}</title>
<style>body{{font:14px system-ui;margin:2rem;max-width:90rem}}table{{border-collapse:collapse}}td,th{{border:1px solid #ccc;padding:4px 8px;text-align:left;vertical-align:top}}
th{{background:#f3f3f3}}h2 span{{color:#777;font-weight:400}}.scroll{{overflow-x:auto}}</style><h1>Database report: {DB}</h1>
<p>Queries found in code: {len(found)}. Explained: {len(plans)}. Not explained: {len(found) - len(plans)} (built at run time or rejected without real parameters).</p>
<p>Plans ignore tenant security rules when run as a superuser. Scan counts include test traffic.</p>""")
for title, header, rows in (
    ("Filtered queries no index can serve", ["feature", "query", "table", "filter"], scans),
    ("Index used, rows still filtered afterwards", ["feature", "query", "index", "filter"], filtered),
    ("Joins", ["feature", "query", "join", "count"], [(*k, v) for k, v in joins.items()]),
):
    section(title, header, sorted(rows))

table("Foreign keys without a supporting index", ["table", "constraint"], """
SELECT c.conrelid::regclass, c.conname FROM pg_constraint c WHERE c.contype='f' AND NOT EXISTS (
  SELECT 1 FROM pg_index i WHERE i.indrelid=c.conrelid AND (i.indkey::int2[])[0:cardinality(c.conkey)-1] @> c.conkey) ORDER BY 1,2;""")
table("Indexes with identical columns", ["table", "indexes"], """
SELECT indrelid::regclass, string_agg(indexrelid::regclass::text, ', ') FROM pg_index
GROUP BY indrelid, indkey, indclass, coalesce(pg_get_expr(indpred, indrelid),''), coalesce(pg_get_expr(indexprs, indrelid),'')
HAVING count(*) > 1 ORDER BY 1;""")
table("Invalid indexes", ["index"], "SELECT indexrelid::regclass FROM pg_index WHERE NOT indisvalid;")
table("Tables by sequential scans since statistics reset", ["table", "seq scans", "index scans", "live rows"], """
SELECT schemaname||'.'||relname, seq_scan, coalesce(idx_scan,0), n_live_tup FROM pg_stat_user_tables
WHERE seq_scan > 0 ORDER BY seq_scan DESC LIMIT 15;""")
if psql("SELECT 1 FROM pg_extension WHERE extname='pg_stat_statements';").stdout.strip():
    table("Slowest statements (pg_stat_statements)", ["mean ms", "calls", "query"], """
SELECT round(mean_exec_time::numeric,2), calls, left(regexp_replace(query,'\\s+',' ','g'),120)
FROM pg_stat_statements ORDER BY mean_exec_time DESC LIMIT 15;""")
else:
    print("<h2>Slowest statements</h2><p>Not available: the pg_stat_statements extension is not installed.</p>")
