#!/usr/bin/env python3
"""Writes the portal's "Add" form fields from the OpenAPI spec, or from the Go request struct where the spec has none."""
import json
import pathlib
import re

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
SPEC = ROOT / "src/api/contracts/openapi/v1.yaml"
OUT = ROOT / "typescript-modules/src/shared/create-forms.json"

spec = yaml.safe_load(SPEC.read_text())


def resolve(node):
    while isinstance(node, dict) and "$ref" in node:
        target = spec
        for key in node["$ref"].split("/")[1:]:
            if key not in target:
                print(f"warning: spec has a broken reference {node['$ref']}")
                return {}
            target = target[key]
        node = target
    return node or {}


def field(name, node, required):
    node = resolve(node)
    kind = node.get("type", "object")
    if "enum" in node:
        kind = "enum"
    elif kind == "array":
        kind = "strings" if resolve(node.get("items")).get("type") == "string" else "json"
    elif kind == "object":
        kind = "json"
    out = {"name": name, "type": kind, "required": name in required}
    if "enum" in node:
        out["options"] = node["enum"]
    return out


# POSTs whose body the spec does not describe: path -> (Go file, struct the handler decodes).
GO_REQUESTS = {
    "/v1/flows": ("src/features/environment-management/internal/contracts/environment-management.registry.types.go", "CreateFlowRequest"),
    "/api/v1/clusters": ("src/infra/clients/cluster/types.go", "GKEClusterSpec"),
    "/api/v1/identity/issuers": ("src/features/identity-integration/internal/contracts/identity-integration.types.go", "IdentityIssuer"),
    "/api/v1/deployment-strategies/rollouts": ("src/features/deployment-strategies/internal/contracts/deployment-strategies.types.go", "StartRolloutInput"),
}
SERVER_SET = {"publicId", "version", "correlationId"}
GO_TYPES = {"string": "string", "bool": "boolean", "int": "integer", "int64": "integer", "float64": "number", "[]string": "strings"}


def go_fields(file, struct):
    source = (ROOT / file).read_text()
    body = re.search(rf"^type {struct} struct {{\n(.*?)^}}", source, re.S | re.M).group(1)
    out = []
    for go_type, name in re.findall(r'^\s*\w+\s+(\S+)\s+`json:"(\w+)', body, re.M):
        if name in SERVER_SET:
            continue
        # A named type declared as `type X string` is still typed as text.
        is_text = re.search(rf"\b{re.escape(go_type)}\s+string\b", source)
        # The struct cannot say what is required, so the server validates.
        out.append({"name": name, "type": GO_TYPES.get(go_type, "string" if is_text else "json"), "required": False})
    return out


# Which feature owns each path, from the per-feature specs.
owners = {}
for file in sorted(SPEC.parent.glob("*/v1/openapi.yaml")):
    for path in (yaml.safe_load(file.read_text()) or {}).get("paths", {}):
        owners.setdefault(path, file.parts[-3])

forms, undocumented = {}, []
for path, operations in spec["paths"].items():
    if "post" not in operations or path not in owners:
        continue
    post = operations["post"]
    schema = resolve(resolve(post.get("requestBody")).get("content", {}).get("application/json", {}).get("schema"))
    required = schema.get("required", [])
    fields = [field(n, s, required) for n, s in schema.get("properties", {}).items()]
    if not fields and path in GO_REQUESTS:
        fields = go_fields(*GO_REQUESTS[path])
    params = [{"name": n, "type": "string", "required": True, "inPath": True} for n in re.findall(r"{(\w+)}", path)]
    if not fields and not params:
        undocumented.append(path)
        continue
    title = post.get("summary") or path.rsplit("/", 1)[-1].replace(":", " ").replace("-", " ").capitalize()
    forms[path] = {"feature": owners[path], "title": title, "fields": params + fields}

assert "/api/v1/services" in forms, "spec parsing broke: the service catalog create form is missing"
OUT.write_text(json.dumps(forms, indent=1, sort_keys=True) + "\n")
print(f"wrote {len(forms)} forms to {OUT.relative_to(ROOT)}")
print(f"no form, the spec does not describe the body: {undocumented}")
