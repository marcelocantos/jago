#!/usr/bin/env python3
"""Compare Scan.java's TSV with jago's exported trees, per source file.

Scan columns:
  0 top  1 encl  2 file  3 line  4 kind  5 expr|other  6 call|
  7 typeKind  8 type  9 symKind  10 owner  11 name  12 desc  13 id
  14 parent
"""

import collections
import json
import pathlib
import sys

CALL_KINDS = ("METHOD_INVOCATION", "NEW_CLASS", "MEMBER_REFERENCE")
UNTYPED_KINDS = {"", "ERROR", "OTHER", "NONE"}


def load_scan(path):
    rows = []
    for line in pathlib.Path(path).read_text().splitlines():
        if not line or line.startswith("NOTREE"):
            continue
        p = line.split("\t")
        if len(p) < 14:
            p += [""] * (14 - len(p))
        rows.append(p)
    return rows


def walk_json(node, acc):
    if not isinstance(node, dict) or "k" not in node:
        return
    acc.append(node)
    props = node.get("p") or {}
    for key in props:
        val = props[key]
        if isinstance(val, dict) and "k" in val:
            walk_json(val, acc)
        elif isinstance(val, list):
            for item in val:
                if isinstance(item, dict) and "k" in item:
                    walk_json(item, acc)


def call_target(node):
    sym = node.get("s") or {}
    if node["k"] == "METHOD_INVOCATION":
        sel = (node.get("p") or {}).get("methodSelect")
        if isinstance(sel, dict) and sel.get("s"):
            sym = sel["s"]
    if sym.get("k") not in ("METHOD", "CONSTRUCTOR"):
        return None
    return (sym.get("o", ""), sym.get("n", ""), sym.get("d", ""))


def json_untyped(node):
    t = node.get("t")
    if t is None or t == "" or t == "!" or (isinstance(t, str) and t.startswith("?")):
        return True
    return False


def main():
    scan_path, tree_dir, out_dir = sys.argv[1], sys.argv[2], sys.argv[3]
    out = pathlib.Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    scan = load_scan(scan_path)
    expr_kinds = {r[4] for r in scan if r[5] == "expr"}

    scan_by = collections.defaultdict(list)
    for r in scan:
        scan_by[r[2]].append(r)

    json_by = collections.defaultdict(list)
    files_json = {}
    for path in sorted(pathlib.Path(tree_dir).glob("*.json")):
        if path.name == "summary.json":
            continue
        data = json.loads(path.read_text())
        acc = []
        walk_json(data["tree"], acc)
        file = data.get("file", "")
        files_json.setdefault(file, []).append(data.get("class", ""))
        json_by[file].extend(acc)

    def tally_scan(rows):
        expr = untyped = inv = new = ref = bare = 0
        kinds = collections.Counter()
        calls = collections.Counter()
        bad = []
        for r in rows:
            kinds[r[4]] += 1
            if r[5] == "expr":
                expr += 1
                if r[7] in UNTYPED_KINDS:
                    untyped += 1
                    if len(bad) < 8:
                        bad.append((r[3], r[4], r[7], r[14] if len(r) > 14 else "", r[8][:80]))
            if r[4] == "METHOD_INVOCATION":
                inv += 1
            elif r[4] == "NEW_CLASS":
                new += 1
            elif r[4] == "MEMBER_REFERENCE":
                ref += 1
            if r[6] == "call":
                if r[9] not in ("METHOD", "CONSTRUCTOR"):
                    bare += 1
                calls[(r[4], r[3], r[10], r[11], r[12])] += 1
        return expr, untyped, inv, new, ref, bare, kinds, calls, bad

    def tally_json(nodes):
        expr = untyped = inv = new = ref = bare = 0
        kinds = collections.Counter()
        calls = collections.Counter()
        bad = []
        for n in nodes:
            kinds[n["k"]] += 1
            if n["k"] in expr_kinds:
                expr += 1
                if json_untyped(n):
                    untyped += 1
                    if len(bad) < 8:
                        bad.append((str(n.get("l", 0)), n["k"], n.get("t", ""), ""))
            if n["k"] == "METHOD_INVOCATION":
                inv += 1
            elif n["k"] == "NEW_CLASS":
                new += 1
            elif n["k"] == "MEMBER_REFERENCE":
                ref += 1
            if n["k"] in CALL_KINDS:
                target = call_target(n)
                if target is None:
                    bare += 1
                    calls[(n["k"], str(n.get("l", 0)), "", "", "")] += 1
                else:
                    calls[(n["k"], str(n.get("l", 0)), target[0], target[1], target[2])] += 1
        return expr, untyped, inv, new, ref, bare, kinds, calls, bad

    lines = []
    files = sorted(set(scan_by) | set(json_by))
    differ = []
    totals = collections.Counter()
    kind_scan = collections.Counter()
    kind_json = collections.Counter()
    for f in files:
        s = tally_scan(scan_by.get(f, []))
        j = tally_json(json_by.get(f, []))
        for name, sv, jv in (
            ("expr", s[0], j[0]),
            ("untyped", s[1], j[1]),
            ("invoke", s[2], j[2]),
            ("new", s[3], j[3]),
            ("ref", s[4], j[4]),
            ("bare_call", s[5], j[5]),
        ):
            totals["scan_" + name] += sv
            totals["json_" + name] += jv
        kind_scan.update(s[6])
        kind_json.update(j[6])
        only_s = s[7] - j[7]
        only_j = j[7] - s[7]
        kind_delta = []
        for k in sorted(set(s[6]) | set(j[6])):
            if s[6][k] != j[6][k]:
                kind_delta.append((k, s[6][k], j[6][k]))
        mismatch = (
            s[0] != j[0] or s[1] != j[1] or s[2] != j[2] or s[3] != j[3]
            or s[4] != j[4] or s[5] != j[5] or only_s or only_j or kind_delta
            or f not in scan_by or f not in json_by
        )
        if not mismatch:
            continue
        differ.append(f)
        lines.append(f"FILE {f}")
        if f not in scan_by:
            lines.append("  absent from scanner")
        if f not in json_by:
            lines.append("  absent from jago trees")
        lines.append(
            f"  expr scan={s[0]} json={j[0]}  untyped scan={s[1]} json={j[1]}  "
            f"invoke scan={s[2]} json={j[2]}  new scan={s[3]} json={j[3]}  "
            f"ref scan={s[4]} json={j[4]}  bare_call scan={s[5]} json={j[5]}"
        )
        for k, a, b in kind_delta:
            lines.append(f"  KIND {k} scan={a} json={b}")
        for key, n in list(only_s.items())[:12]:
            lines.append(f"  ONLY_SCAN x{n} {key}")
        if len(only_s) > 12:
            lines.append(f"  ONLY_SCAN ... {len(only_s) - 12} more keys")
        for key, n in list(only_j.items())[:12]:
            lines.append(f"  ONLY_JSON x{n} {key}")
        if len(only_j) > 12:
            lines.append(f"  ONLY_JSON ... {len(only_j) - 12} more keys")
        for row in s[8]:
            lines.append(f"  SCAN_UNTYPED {row}")
        for row in j[8]:
            lines.append(f"  JSON_UNTYPED {row}")

    summary = []
    summary.append(f"files scan={len(scan_by)} json={len(json_by)} union={len(files)} differing={len(differ)}")
    summary.append(
        "totals "
        + " ".join(f"{k}={totals[k]}" for k in sorted(totals))
    )
    summary.append("kind deltas (global):")
    deltas = 0
    for k in sorted(set(kind_scan) | set(kind_json)):
        if kind_scan[k] != kind_json[k]:
            deltas += 1
            summary.append(f"  {k} scan={kind_scan[k]} json={kind_json[k]}")
    if deltas == 0:
        summary.append("  none")
    summary.append("expr kinds: " + " ".join(sorted(expr_kinds)))
    text = "\n".join(summary) + "\n\n" + "\n".join(lines) + "\n"
    (out / "compare.txt").write_text(text)
    (out / "differ-files.txt").write_text("\n".join(differ) + ("\n" if differ else ""))
    print(text[:20000])
    if len(text) > 20000:
        print(f"... written in full to {out / 'compare.txt'} ({len(text)} bytes, {len(differ)} files)")


if __name__ == "__main__":
    main()
