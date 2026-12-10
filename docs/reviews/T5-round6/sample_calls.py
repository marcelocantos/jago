#!/usr/bin/env python3
"""Pick a spread of resolved calls from jago's exported trees."""

import json
import pathlib
import sys

CLASS_KINDS = {"CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE"}
CALL_KINDS = {"METHOD_INVOCATION", "NEW_CLASS", "MEMBER_REFERENCE"}


def target_of(node):
    sym = node.get("s") or {}
    if node["k"] == "METHOD_INVOCATION":
        sel = (node.get("p") or {}).get("methodSelect")
        if isinstance(sel, dict) and sel.get("s"):
            sym = sel["s"]
    return sym


def has_newline_string(node):
    found = []

    def walk(n):
        if not isinstance(n, dict) or "k" not in n:
            return
        if n["k"] == "STRING_LITERAL":
            v = (n.get("p") or {}).get("value")
            if isinstance(v, str) and "\n" in v:
                found.append(n)
        for val in (n.get("p") or {}).values():
            if isinstance(val, dict):
                walk(val)
            elif isinstance(val, list):
                for item in val:
                    if isinstance(item, dict):
                        walk(item)

    props = node.get("p") or {}
    for key in ("arguments", "identifier", "qualifier"):
        val = props.get(key)
        if isinstance(val, dict):
            walk(val)
        elif isinstance(val, list):
            for item in val:
                if isinstance(item, dict):
                    walk(item)
    return bool(found)


def lambda_has_unnamed(anc):
    for n in anc:
        if n["k"] != "LAMBDA":
            continue
        for p in (n.get("p") or {}).get("parameters") or []:
            if isinstance(p, dict) and (p.get("p") or {}).get("name") == "_":
                return True
    return False


def class_anc(anc):
    found = [n for n in anc if n["k"] in CLASS_KINDS]
    return found


def collect(node, anc, encl, file, out):
    if not isinstance(node, dict) or "k" not in node:
        return
    kind = node["k"]
    if kind in CLASS_KINDS and (node.get("s") or {}).get("o"):
        encl = node["s"]["o"]
    if kind in CALL_KINDS:
        sym = target_of(node)
        tags = []
        if any(a["k"] == "LAMBDA" for a in anc):
            tags.append("lambda")
        if lambda_has_unnamed(anc):
            tags.append("unnamed")
        if kind == "MEMBER_REFERENCE":
            tags.append("method_ref")
        if any(a["k"] == "RECORD" for a in anc):
            tags.append("in_record")
        if any(a["k"] in ("SWITCH", "SWITCH_EXPRESSION") for a in anc):
            tags.append("in_switch")
        if any(a["k"] == "SWITCH_EXPRESSION" for a in anc):
            tags.append("switch_expr")
        if any(a["k"] == "INSTANCE_OF" for a in anc):
            tags.append("in_instanceof")
        if any(a["k"] == "BINDING_PATTERN" or a["k"] == "DECONSTRUCTION_PATTERN" for a in anc):
            tags.append("in_pattern")
        if any(a["k"] == "NEW_CLASS" and (a.get("p") or {}).get("classBody") for a in anc):
            tags.append("in_anonymous")
        classes = class_anc(anc)
        if classes:
            inner = classes[-1]
            owner = (inner.get("s") or {}).get("o", "")
            if "$" in owner:
                if (inner.get("s") or {}).get("st"):
                    tags.append("static_nested")
                else:
                    tags.append("inner")
            if inner["k"] == "ENUM":
                tags.append("in_enum")
            if inner["k"] == "RECORD":
                tags.append("in_record")
        if sym.get("va"):
            tags.append("varargs")
        if sym.get("df"):
            tags.append("default_method")
        if sym.get("tp"):
            tags.append("generic_method")
        sel = (node.get("p") or {}).get("methodSelect") or {}
        if (sel.get("p") or {}).get("typeArguments"):
            tags.append("generic_method")
        parent = anc[-1] if anc else None
        if parent and parent["k"] == "VARIABLE" and "type" not in (parent.get("p") or {}):
            if (parent.get("p") or {}).get("initializer") is node:
                tags.append("var_init")
        if has_newline_string(node):
            tags.append("text_block")
        name = (sel.get("p") or {}).get("name") if sel.get("k") == "IDENTIFIER" else ""
        if name == "this" and kind == "METHOD_INVOCATION":
            tags.append("this_call")
        if name == "super" and kind == "METHOD_INVOCATION":
            tags.append("super_call")
        if sym.get("k") in ("METHOD", "CONSTRUCTOR"):
            out.append({
                "file": file,
                "line": node.get("l", 0),
                "kind": kind,
                "owner": sym.get("o", ""),
                "name": sym.get("n", ""),
                "desc": sym.get("d", ""),
                "encl": encl,
                "tags": sorted(set(tags)),
                "sym_kind": sym.get("k", ""),
            })
    anc2 = anc + [node]
    for val in (node.get("p") or {}).values():
        if isinstance(val, dict) and "k" in val:
            collect(val, anc2, encl, file, out)
        elif isinstance(val, list):
            for item in val:
                if isinstance(item, dict) and "k" in item:
                    collect(item, anc2, encl, file, out)


def main():
    tree_dir, out_path = sys.argv[1], sys.argv[2]
    calls = []
    kind_count = {}
    for path in sorted(pathlib.Path(tree_dir).glob("*.json")):
        if path.name == "summary.json":
            continue
        data = json.loads(path.read_text())
        before = len(calls)
        collect(data["tree"], [], data.get("class", ""), data.get("file", ""), calls)
        # kind census is done by compare; count interesting nodes cheaply
        text = path.read_text()
        for kind in ("YIELD", "BINDING_PATTERN", "DECONSTRUCTION_PATTERN", "ANY_PATTERN",
                     "SWITCH_EXPRESSION", "INSTANCE_OF", "LAMBDA", "MEMBER_REFERENCE",
                     "RECORD", "TEXT_BLOCK"):
            kind_count[kind] = kind_count.get(kind, 0) + text.count(f'"k":"{kind}"')
        _ = before
    want = [
        ("unnamed", 3),
        ("method_ref", 4),
        ("in_record", 3),
        ("in_switch", 3),
        ("switch_expr", 2),
        ("in_instanceof", 2),
        ("in_pattern", 2),
        ("in_anonymous", 2),
        ("inner", 2),
        ("static_nested", 2),
        ("var_init", 2),
        ("text_block", 2),
        ("varargs", 2),
        ("default_method", 2),
        ("generic_method", 2),
        ("this_call", 1),
        ("super_call", 1),
        ("lambda", 3),
        ("in_enum", 2),
    ]
    chosen = []
    seen = set()

    def add(c):
        key = (c["file"], c["line"], c["kind"], c["owner"], c["name"], c["desc"])
        if key in seen:
            return False
        seen.add(key)
        chosen.append(c)
        return True

    for tag, n in want:
        got = 0
        files = set()
        for c in calls:
            if tag not in c["tags"]:
                continue
            if c["file"] in files and got > 0:
                continue
            if add(c):
                files.add(c["file"])
                got += 1
            if got >= n:
                break
    # Fill so the sample is at least 40 and not all from one package.
    if len(chosen) < 40:
        for c in calls:
            if len(chosen) >= 45:
                break
            add(c)
    flexible = []
    text_blocks = 0

    def scan_extra(node):
        nonlocal text_blocks
        if not isinstance(node, dict) or "k" not in node:
            return
        if node["k"] == "STRING_LITERAL":
            v = (node.get("p") or {}).get("value")
            if isinstance(v, str) and "\n" in v:
                text_blocks += 1
        if node["k"] == "METHOD" and (node.get("s") or {}).get("n") == "<init>":
            body = (node.get("p") or {}).get("body") or {}
            stmts = (body.get("p") or {}).get("statements") or []
            for i, st in enumerate(stmts):
                expr = (st.get("p") or {}).get("expression") if isinstance(st, dict) else None
                sel = (expr.get("p") or {}).get("methodSelect") if isinstance(expr, dict) else None
                name = (sel.get("p") or {}).get("name") if isinstance(sel, dict) else ""
                if expr and expr.get("k") == "METHOD_INVOCATION" and sel and sel.get("k") == "IDENTIFIER" and name in ("this", "super") and i > 0:
                    flexible.append(f"{(node.get('s') or {}).get('o')}:{node.get('l', 0)} {name}() at statement {i}")
        for val in (node.get("p") or {}).values():
            if isinstance(val, dict):
                scan_extra(val)
            elif isinstance(val, list):
                for item in val:
                    if isinstance(item, dict):
                        scan_extra(item)

    for path in sorted(pathlib.Path(tree_dir).glob("*.json")):
        if path.name == "summary.json":
            continue
        scan_extra(json.loads(path.read_text())["tree"])
    payload = {"calls": chosen, "kind_mentions": kind_count, "pool": len(calls),
               "newline_strings": text_blocks, "flexible_constructors": flexible}
    pathlib.Path(out_path).write_text(json.dumps(payload, indent=2) + "\n")
    print(f"pool={len(calls)} chosen={len(chosen)} newline_strings={text_blocks} flexible_constructors={len(flexible)}")
    print("kind mentions", kind_count)
    for row in flexible[:20]:
        print("FLEX", row)
    for c in chosen:
        print(f"{c['file']}:{c['line']} {c['kind']} {c['owner']}.{c['name']}{c['desc']} [{','.join(c['tags'])}]")


if __name__ == "__main__":
    main()
