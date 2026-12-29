#!/usr/bin/env python3
"""校验 OpenAPI 契约与配置单一事实源一致（无第三方依赖）。"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SPEC = json.loads((ROOT / "common/go/config/spec.json").read_text(encoding="utf-8"))
API = json.loads((ROOT / "docs/openapi/netbar.json").read_text(encoding="utf-8"))
errors = []


def err(msg):
    errors.append(msg)


if not str(API.get("openapi", "")).startswith("3."):
    err("openapi 字段必须为 3.x")
if not API.get("info", {}).get("version"):
    err("缺少 info.version")

# 端口必须与 config/spec.json 的单一事实源一致
listener_ports = sorted({
    key["port"]
    for mod in SPEC["modules"]
    for key in mod["keys"].values()
    if key.get("role") == "listener" and isinstance(key.get("port"), int)
})
expected_ports = {21000, 22000, 22001, 22002, 22003, 22004, 22005, 24000}
if not expected_ports.issubset(set(listener_ports)):
    err(f"config/spec.json 缺少 HTTP 服务端口: {sorted(expected_ports - set(listener_ports))}")
server_ports = []
for s in API.get("servers", []):
    m = re.search(r":(\d+)(?:/|$)", s.get("url", ""))
    if not m:
        err(f"servers 条目 URL 缺少端口: {s}")
    else:
        server_ports.append(int(m.group(1)))
if set(server_ports) != expected_ports or len(server_ports) != len(expected_ports):
    err(f"servers 端口 {sorted(server_ports)} 与预期 {sorted(expected_ports)} 不一致")

# 遍历所有 operation：responses、operationId 唯一、路径参数声明
operation_ids = set()
methods = {"get", "post", "put", "patch", "delete", "head", "options"}


def check_refs(node, where):
    if isinstance(node, dict):
        ref = node.get("$ref")
        if isinstance(ref, str):
            if not ref.startswith("#/"):
                err(f"{where}: 仅支持本地 $ref: {ref}")
            else:
                cur = API
                for part in ref[2:].split("/"):
                    if not isinstance(cur, dict) or part not in cur:
                        err(f"{where}: 无法解析 $ref {ref}")
                        return
                    cur = cur[part]
        for k, v in node.items():
            check_refs(v, f"{where}.{k}")
    elif isinstance(node, list):
        for i, v in enumerate(node):
            check_refs(v, f"{where}[{i}]")


for path, item in API.get("paths", {}).items():
    placeholders = set(re.findall(r"\{([^}]+)\}", path))
    for method, op in item.items():
        if method not in methods:
            err(f"{path}: 非法的 HTTP 方法键 {method}")
            continue
        where = f"{method.upper()} {path}"
        op_id = op.get("operationId")
        if not op_id:
            err(f"{where}: 缺少 operationId")
        elif op_id in operation_ids:
            err(f"{where}: 重复 operationId {op_id}")
        else:
            operation_ids.add(op_id)
        responses = op.get("responses", {})
        if not responses or not any(k.startswith("2") for k in responses):
            err(f"{where}: 缺少 2xx 响应")
        def resolve_param(p):
            if isinstance(p, dict) and isinstance(p.get("$ref"), str) and p["$ref"].startswith("#/"):
                cur = API
                for part in p["$ref"][2:].split("/"):
                    cur = cur.get(part, {}) if isinstance(cur, dict) else {}
                return cur
            return p

        declared = {
            resolve_param(p).get("name")
            for p in op.get("parameters", []) + item.get("parameters", [])
            if resolve_param(p).get("in") == "path"
        }
        missing = placeholders - declared
        if missing:
            err(f"{where}: 路径参数未声明 {sorted(missing)}")
        for sec in op.get("security", []):
            for name in sec:
                if name not in API.get("components", {}).get("securitySchemes", {}):
                    err(f"{where}: 未定义 securityScheme {name}")
        for srv in op.get("servers", []):
            m = re.search(r":(\d+)(?:/|$)", srv.get("url", ""))
            if m and int(m.group(1)) not in listener_ports:
                err(f"{where}: operation servers 端口 {m.group(1)} 不在 config/spec.json 中")

check_refs(API, "root")

if errors:
    print("OpenAPI 契约校验失败:")
    for e in errors:
        print("  FAIL", e)
    sys.exit(1)
print(f"==> OpenAPI 契约校验通过: {len(API['paths'])} paths, {len(operation_ids)} operations, {len(server_ports)} servers")
