#!/usr/bin/env python3
"""Compare a jago frontend export with Scan.java's TSV.

Scan columns:
  0 top  1 encl  2 file  3 line  4 kind  5 expr|other  6 call|
  7 typeKind  8 type  9 symKind  10 owner  11 name  12 desc  13 id
"""

import collections
import json
import pathlib
import sys

CLASS_KINDS = {"CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE"}
CALL_KINDS = {"METHOD_INVOCATION", "NEW_CLASS", "MEMBER_REFERENCE"}


def load_scan(path):
    rows = []
    for line in pathlib.Path(path).read_text().splitlines():
        if not line or line.startswith("NOTREE"):
            rows.append(("RAW", line))
            continue
        p = line.split("\t")
        if len(p) < 14:
            p += [""] * (14 - len(p))
        rows.append(p)
    return rows


def walk_json(node, encl, acc):
    if not isinstance(node, dict) or "k" not in node:
        return
    sym = node.get("s") or {}
    if node["k"] in CLASS_KINDS and sym.get("o"):
        encl = sym["o"]
    acc.append((encl, node))
    props = node.get("p") or {}
    for key in sorted(props):
        val = props[key]
        if isinstance(val, list):
            for item in val:
                if isinstance(item, dict) and "k" in item:
                    walk_json(item, encl, acc)
                elif isinstance(item, list):
                    acc.append((encl, ("NESTED_LIST", key, node.get("k"), node.get("l", 0))))
        elif isinstance(val, dict) and "k" in val:
            walk_json(val, encl, acc)


def load_plugin(tree_dir):
    units = []
    for path in sorted(pathlib.Path(tree_dir).glob("*.json")):
        if path.name == "summary.json":
            continue
        data = json.loads(path.read_text())
        acc = []
        walk_json(data["tree"], data["class"], acc)
        units.append((data["class"], path.name, data.get("file", ""), acc))
    return units


def call_of(node):
    sym = node.get("s") or {}
    if node["k"] == "METHOD_INVOCATION":
        sel = (node.get("p") or {}).get("methodSelect")
        if isinstance(sel, dict) and sel.get("s"):
            sym = sel["s"]
    if sym.get("k") not in ("METHOD", "CONSTRUCTOR"):
        return None
    return (sym.get("o", ""), sym.get("n", ""), sym.get("d", ""))


def main():
    scan_path, tree_dir = sys.argv[1], sys.argv[2]
    scan = [r for r in load_scan(scan_path) if r and r[0] != "RAW"]
    expr_kinds = {r[4] for r in scan if r[5] == "expr"}
    units = load_plugin(tree_dir)
    primary = [u for u in units if "$" not in u[0]]
    nested = [u for u in units if "$" in u[0]]

    def plugin_rows(unit_list):
        rows = []
        for cls, name, file, acc in unit_list:
            for item in acc:
                if isinstance(item[1], tuple):
                    continue
                encl, node = item
                rows.append((encl, node))
        return rows

    def report(title, unit_list):
        print(f"\n=== {title} ===")
        prows = plugin_rows(unit_list)
        # Counts by (encl, kind)
        sc = collections.Counter((r[1], r[4]) for r in scan)
        pc = collections.Counter((encl, node["k"]) for encl, node in prows)
        kinds = sorted(set(sc) | set(pc))
        missing = [(k, sc[k], pc[k]) for k in kinds if sc[k] != pc[k]]
        print(f"scan nodes {sum(sc.values())} plugin nodes {sum(pc.values())} kind mismatches {len(missing)}")
        for k, a, b in missing[:80]:
            print(f"  COUNT {k[0]} {k[1]} scan={a} plugin={b}")
        if len(missing) > 80:
            print(f"  ... {len(missing) - 80} more")

        # Untyped expressions in the plugin tree.
        untyped = []
        for encl, node in prows:
            if node["k"] not in expr_kinds:
                continue
            t = node.get("t")
            if not t or t == "!" or t.startswith("?"):
                untyped.append((encl, node.get("l", 0), node["k"], t or ""))
        print(f"plugin expression nodes missing a resolved type: {len(untyped)}")
        for row in untyped[:60]:
            print("  UNTYPED", row)

        # Calls: multiset of (encl, line, owner, name, desc)
        def scan_calls():
            c = collections.Counter()
            for r in scan:
                if r[6] != "call":
                    continue
                c[(r[1], r[3], r[10], r[11], r[12])] += 1
            return c

        def plugin_calls():
            c = collections.Counter()
            unresolved = []
            for encl, node in prows:
                if node["k"] not in CALL_KINDS:
                    continue
                target = call_of(node)
                if target is None:
                    unresolved.append((encl, node.get("l", 0), node["k"]))
                    continue
                c[(encl, str(node.get("l", 0)), target[0], target[1], target[2])] += 1
            return c, unresolved

        scalls = scan_calls()
        pcalls, unresolved = plugin_calls()
        print(f"scan calls {sum(scalls.values())} plugin calls {sum(pcalls.values())} plugin calls without a target {len(unresolved)}")
        for row in unresolved[:40]:
            print("  NO_TARGET", row)
        only_scan = scalls - pcalls
        only_plugin = pcalls - scalls
        print(f"call rows only in scan {sum(only_scan.values())} only in plugin {sum(only_plugin.values())}")
        for k, n in list(only_scan.items())[:50]:
            print("  ONLY_SCAN", n, k)
        for k, n in list(only_plugin.items())[:50]:
            print("  ONLY_PLUGIN", n, k)

    report("primary (no $ in file class)", primary)
    report("nested ($ files)", nested)

    # Literals and odd constants in every unit.
    print("\n=== literals (plugin JSON) ===")
    for cls, name, file, acc in units:
        for encl, node in acc:
            if isinstance(node, tuple):
                print("  NESTED_LIST", cls, node)
                continue
            props = node.get("p") or {}
            if "value" in props and node["k"].endswith("LITERAL"):
                print(f"  {cls}:{node.get('l', 0)} {node['k']} value={props['value']!r} type={node.get('t')}")
            sym = node.get("s") or {}
            if "cv" in sym:
                print(f"  CONST {cls}:{node.get('l', 0)} {sym.get('n')} cv={sym['cv']!r}")


if __name__ == "__main__":
    main()
