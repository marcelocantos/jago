#!/usr/bin/env python3
"""Compare two sweep reports. Prints rows in the first that the second lost."""

import json
import sys


def rows(rep):
    out = []
    for p in rep.get("primitives") or []:
        # The sweep emits class and member on the primitive itself.
        # Older notes said "where"; that object is not in this JSON.
        w = p.get("where") or {}
        out.append((
            "prim",
            p.get("class") or w.get("class", ""),
            p.get("member") or w.get("member", ""),
            p.get("primitive", ""),
            p.get("status", ""),
            p.get("value") or "",
        ))
    for m in rep.get("seam_members") or []:
        out.append(("seam-member", m.get("member", ""), m.get("status", ""), "", "", ""))
    for t in rep.get("seam_types") or []:
        out.append(("seam-type", t.get("type", ""), t.get("status", ""), "", "", ""))
    for p in rep.get("participants") or []:
        out.append(("part", p.get("class", ""), p.get("kind", ""), ",".join(p.get("via") or []), "", ""))
    for k in rep.get("kept_library_classes") or []:
        out.append(("kept", k, "", "", "", ""))
    return out


def main():
    old = json.loads(open(sys.argv[1]).read())
    new = json.loads(open(sys.argv[2]).read())
    old_rows = rows(old)
    new_set = set(rows(new))
    # A variant label may be added. Match a lost row if the same call
    # exists with any variant, so a relabel is not counted as a loss.
    def loose(row):
        kind, a, b, c, d, e = row
        if kind != "prim":
            return False
        for n in new_set:
            if n[0] == "prim" and n[1] == a and n[2] == b and n[3] == c and n[4] == d and n[5] == e:
                return True
        return False

    lost = [r for r in old_rows if r not in new_set and not loose(r)]
    added = [r for r in new_set if r not in set(old_rows)]
    print(f"lost {len(lost)} added {len(added)}")
    for r in lost:
        print("LOST", " | ".join(r))
    if "--added" in sys.argv:
        for r in sorted(added):
            print("ADDED", " | ".join(r))


if __name__ == "__main__":
    main()
