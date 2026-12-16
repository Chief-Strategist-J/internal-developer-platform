#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

python3 - <<'PY'
import glob
import sys
import yaml

version_label = "idp.io/template-version"
required_limits = ("failureLimit", "inconclusiveLimit", "consecutiveErrorLimit")
violations = []
checked = 0
for path in sorted(glob.glob("deploy/**/*.y*ml", recursive=True)):
    try:
        docs = list(yaml.safe_load_all(open(path, encoding="utf-8")))
    except yaml.YAMLError:
        continue
    for doc in docs:
        if not isinstance(doc, dict) or doc.get("kind") not in ("AnalysisTemplate", "ClusterAnalysisTemplate"):
            continue
        checked += 1
        name = doc.get("metadata", {}).get("name", "?")
        labels = doc.get("metadata", {}).get("labels", {}) or {}
        if not labels.get(version_label):
            violations.append(f"RB-13: {path} {name} missing label {version_label}")
        for metric in doc.get("spec", {}).get("metrics", []) or []:
            for key in required_limits:
                if key not in metric:
                    violations.append(f"RB-13: {path} {name}/{metric.get('name', '?')} missing explicit {key}")
if violations:
    print(f"check-analysis-templates FAILED ({len(violations)} violation(s)):")
    for v in violations:
        print(f"  - {v}")
    sys.exit(1)
print(f"check-analysis-templates OK ({checked} analysis template(s) linted)")
PY
