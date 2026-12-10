#!/usr/bin/env python3
"""Hand checks the sampler missed: lambdas, unnamed parameters, switch
patterns, a default-method body, and the app's static nested builder.

The automatic sampler looked for kind LAMBDA. javac's kind is
LAMBDA_EXPRESSION, so those tags never fired. This script prints the
calls that sit in those constructs, with their resolved targets.
"""

import json
import pathlib
import sys

CALL_KINDS = {"METHOD_INVOCATION", "NEW_CLASS", "MEMBER_REFERENCE"}
CLASS_KINDS = {"CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE"}


def target_of(node):
    sym = node.get("s") or {}
    if node["k"] == "METHOD_INVOCATION":
        sel = (node.get("p") or {}).get("methodSelect")
        if isinstance(sel, dict) and sel.get("s"):
            sym = sel["s"]
    return sym


def interesting(anc):
    tags = []
    for n in anc:
        k = n["k"]
        if k == "LAMBDA_EXPRESSION":
            tags.append("lambda")
            for p in (n.get("p") or {}).get("parameters") or []:
                if isinstance(p, dict) and (p.get("p") or {}).get("name") == "_":
                    tags.append("unnamed")
        if k in ("SWITCH", "SWITCH_EXPRESSION"):
            # a case label that is a pattern, or a null/default label
            for lab in (n.get("p") or {}).get("cases") or []:
                pass
            tags.append("in_switch")
        if k == "BINDING_PATTERN":
            tags.append("in_pattern")
        if k in CLASS_KINDS:
            owner = (n.get("s") or {}).get("o", "")
            name = (n.get("p") or {}).get("name") or (n.get("s") or {}).get("n", "")
            flags = ((n.get("p") or {}).get("modifiers") or {}).get("p", {}).get("flags") or []
            if "$" in owner or "static" in flags:
                if "static" in flags and n is not anc[0]:
                    tags.append("static_nested:" + name)
        if k == "METHOD":
            flags = ((n.get("p") or {}).get("modifiers") or {}).get("p", {}).get("flags") or []
            mname = (n.get("p") or {}).get("name") or (n.get("s") or {}).get("n", "")
            if "default" in flags:
                tags.append("default_method_body:" + mname)
    return sorted(set(tags))


def walk(node, anc, file, out):
    if not isinstance(node, dict) or "k" not in node:
        return
    if node["k"] in CALL_KINDS:
        tags = interesting(anc)
        if tags:
            sym = target_of(node)
            sel = (node.get("p") or {}).get("methodSelect") or {}
            out.append({
                "file": file,
                "line": node.get("l", 0),
                "kind": node["k"],
                "owner": sym.get("o", ""),
                "name": sym.get("n", ""),
                "desc": sym.get("d", ""),
                "sk": sym.get("k", ""),
                "typed": bool(node.get("t")) and node.get("t") not in ("!",) and not str(node.get("t", "")).startswith("?"),
                "type": node.get("t", ""),
                "tags": tags,
                "sel_name": (sel.get("p") or {}).get("name", "") if isinstance(sel, dict) else "",
            })
    anc2 = anc + [node]
    for val in (node.get("p") or {}).values():
        if isinstance(val, dict) and "k" in val:
            walk(val, anc2, file, out)
        elif isinstance(val, list):
            for item in val:
                if isinstance(item, dict) and "k" in item:
                    walk(item, anc2, file, out)


def lambda_params(tree_dir):
    """Every lambda parameter whose name is '_' , with its type and line."""
    found = []

    def walk(node, file):
        if not isinstance(node, dict) or "k" not in node:
            return
        if node["k"] == "LAMBDA_EXPRESSION":
            params = []
            for p in (node.get("p") or {}).get("parameters") or []:
                if not isinstance(p, dict):
                    continue
                params.append({
                    "name": (p.get("p") or {}).get("name"),
                    "type": p.get("t", ""),
                    "line": p.get("l", 0),
                    "sym": (p.get("s") or {}).get("n", ""),
                })
            if any(x["name"] == "_" for x in params):
                found.append({"file": file, "line": node.get("l", 0), "params": params,
                              "body_kind": ((node.get("p") or {}).get("body") or {}).get("k", "")})
        for val in (node.get("p") or {}).values():
            if isinstance(val, dict):
                walk(val, file)
            elif isinstance(val, list):
                for item in val:
                    if isinstance(item, dict):
                        walk(item, file)

    for path in sorted(pathlib.Path(tree_dir).glob("*.json")):
        if path.name == "summary.json":
            continue
        data = json.loads(path.read_text())
        walk(data["tree"], data.get("file", ""))
    return found


WANT = (
    "SignificantPlaceJdbcService.java",
    "IntervalsIcuHistoricalImportTask.java",
    "NotificationType.java",
    "JobSchedulingService.java",
)


def main():
    tree_dir = sys.argv[1]
    rows = []
    for name in WANT:
        matches = list(pathlib.Path(tree_dir).glob("*" + name.replace(".java", "") + ".json"))
        # class file names are dotted; several classes can share a source
        # file. Match on the exported "file" field instead.
        matches = []
    for path in pathlib.Path(tree_dir).glob("*.json"):
        if path.name == "summary.json":
            continue
        data = json.loads(path.read_text())
        file = data.get("file", "")
        if not any(file.endswith(w) for w in WANT):
            continue
        walk(data["tree"], [], file, rows)
    unnamed = lambda_params(tree_dir)
    print(f"unnamed_lambdas={len(unnamed)}")
    for u in unnamed:
        if "SignificantPlaceJdbcService" in u["file"] or len(unnamed) <= 30:
            print("UNNAMED", u["file"], u["line"], u["params"], "body", u["body_kind"])
    print(f"tagged_calls={len(rows)}")
    for r in rows:
        keep = (
            "unnamed" in r["tags"]
            or "in_pattern" in r["tags"]
            or any(t.startswith("default_method_body") for t in r["tags"])
            or any(t.startswith("static_nested:Builder") for t in r["tags"])
            or ("lambda" in r["tags"] and "SignificantPlaceJdbcService" in r["file"] and r["line"] <= 50)
            or ("in_switch" in r["tags"] and "IntervalsIcuHistoricalImportTask" in r["file"])
        )
        if keep:
            print(
                f"{r['file']}:{r['line']} {r['kind']} {r['owner']}.{r['name']}{r['desc']}"
                f" sk={r['sk']} typed={r['typed']} t={r['type']} sel={r['sel_name']}"
                f" [{','.join(r['tags'])}]"
            )


if __name__ == "__main__":
    main()
