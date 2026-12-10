"""Independent sensitivity analysis. Run from the repository root."""

from collections import Counter
from itertools import accumulate
from pathlib import Path
import json
import math
import re
import sys
import yaml


def model_index(root):
    types = {}
    for path in sorted((root / "packs/models").glob("*.yaml")):
        for key, value in (yaml.safe_load(path.read_text()).get("types") or {}).items():
            types[key.replace(".", "/")] = value or {}
    return types


def covered(token, types):
    kind, name = token.split(" ", 1)
    owner, _, member = name.partition(".")
    if kind == "framework-type":
        return owner in types
    if kind != "framework-member":
        return False
    todo, seen = [owner], set()
    while todo:
        t = todo.pop()
        if t in seen:
            continue
        seen.add(t)
        spec = types.get(t, {})
        members = spec.get("members") or {}
        field_covered = "(" not in member and any(
            member.startswith(k)
            and re.fullmatch(r"\[*(?:[BCDFIJSZ]|L[\w$/]+;)", member[len(k) :])
            for k in members
        )
        if (
            spec.get("all_members")
            or field_covered
            or member in members
            or member.split("(")[0] in members
        ):
            return True
        todo.extend(spec.get("supers") or [])
    return False


def read_services(root):
    names = [
        s["name"]
        for s in yaml.safe_load((root / "corpus/corpus.yaml").read_text())["services"]
        if not s["held_out"]
    ]
    services = {
        name: json.loads((root / f"docs/census/services/{name}.json").read_bytes())[
            "operations"
        ]
        for name in sorted(names)
    }
    for rows in services.values():
        for op in rows:
            assert op["kind"] in {"http", "listener", "scheduled"}
            verb = op["name"].split(" ", 1)[0]
            write = op["kind"] != "http" or verb in {"POST", "PUT", "PATCH", "DELETE"}
            assert op["write"] == write
            op["write"] = write
            assert op["closes"] == (not op["blockers"])
            if op["blockers"]:
                first = op["first_blocker"]
                assert first["kind"] + " " + first["name"] == op["blockers"][0]
    return services


def counts(rows, supported, field):
    closed = [op for op in rows if all(b in supported for b in op[field])]
    return len(closed), sum(op["write"] for op in closed)


def analyze(services, root, output):
    ops = [op for rows in services.values() for op in rows]
    reach, uses = Counter(), Counter()
    for rows in services.values():
        reach.update({b for op in rows for b in op["blockers"]})
    for op in ops:
        assert len(set(op["blockers"])) == op["blocker_count"] and set(
            op["own_blockers"]
        ) <= set(op["blockers"])
        uses.update(op["blockers"])
    cutoff = max(2, math.ceil(len(services) / 3))
    common = {b for b, n in reach.items() if n >= cutoff}
    order = sorted(reach, key=lambda b: (-reach[b], -uses[b], b))
    print(
        len(services),
        len(ops),
        sum(op["write"] for op in ops),
        len(reach),
        "half uses",
        next(
            i
            for i, n in enumerate(accumulate(sorted(uses.values(), reverse=True)), 1)
            if n * 2 >= uses.total()
        ),
    )
    for t in (2, 3, 4, 5, 6):
        supported = {b for b, n in reach.items() if n >= t}
        print(
            t,
            len(supported),
            counts(ops, supported, "blockers"),
            counts(ops, supported, "own_blockers"),
        )
    if not output:
        return
    (output / "common.txt").write_text("".join(b + "\n" for b in sorted(common)))
    with (output / "nearest.tsv").open("w") as f:
        print(
            "service",
            "full closed",
            "own closed",
            "operation",
            "missing",
            "first three still needed (alphabetical)",
            sep="\t",
            file=f,
        )
        for s, rows in services.items():
            best = min(
                (o for o in rows if set(o["blockers"]) - common),
                key=lambda o: (len(set(o["blockers"]) - common), o["name"]),
            )
            missing = sorted(set(best["blockers"]) - common)
            print(
                s,
                counts(rows, common, "blockers"),
                counts(rows, common, "own_blockers"),
                best["name"],
                len(missing),
                " | ".join(missing[:3]),
                sep="\t",
                file=f,
            )
    catalog = yaml.safe_load((root / "packs/catalog.yaml").read_text())["frameworks"]
    prefixes = sorted(
        ((p, f["name"]) for f in catalog for p in f["prefixes"]),
        key=lambda x: -len(x[0]),
    )

    def family(b):
        kind, name = b.split(" ", 1)
        if kind == "jvm-primitive":
            return "open-jvm"
        return next(f for p, f in prefixes if name.startswith(p))

    fams = {b: family(b) for b in reach}
    service_count, op_count, own_count, writes = (
        Counter(),
        Counter(),
        Counter(),
        Counter(),
    )
    for rows in services.values():
        service_count.update({fams[b] for o in rows for b in o["blockers"]})
        for o in rows:
            op_count.update({fams[b] for b in o["blockers"]})
            own_count.update({fams[b] for b in o["own_blockers"]})
            if o["write"]:
                writes.update({fams[b] for b in o["blockers"]})
    families = sorted(service_count, key=lambda f: (-service_count[f], -op_count[f], f))
    with (output / "families.tsv").open("w") as out:
        print(
            "rank family services operations own_operations writes blockers closed_ops closed_writes own_closed_ops own_closed_writes".replace(
                " ", "\t"
            ),
            file=out,
        )
        supported = set()
        for i, f in enumerate(families, 1):
            supported.update(b for b in reach if fams[b] == f)
            print(
                i,
                f,
                service_count[f],
                op_count[f],
                own_count[f],
                writes[f],
                sum(ff == f for ff in fams.values()),
                *counts(ops, supported, "blockers"),
                *counts(ops, supported, "own_blockers"),
                file=out,
                sep="\t",
            )
    for title, allowed in [
        (
            "whole families in 5+ services, including all JVM primitives",
            {b for b, f in fams.items() if service_count[f] >= 5},
        ),
        (
            "whole common framework families; only common JVM primitives",
            {b for b, f in fams.items() if f != "open-jvm" and service_count[f] >= 5}
            | common,
        ),
        (
            "every framework family; only common JVM primitives",
            {b for b, f in fams.items() if f != "open-jvm"} | common,
        ),
        (
            "every framework family; all JVM primitives remain open",
            {b for b, f in fams.items() if f != "open-jvm"},
        ),
    ]:
        print(
            title,
            len(allowed),
            counts(ops, allowed, "blockers"),
            counts(ops, allowed, "own_blockers"),
        )
    for tie in ["alphabetic", "reverse alphabetic"]:
        alpha = sorted(service_count, reverse=tie == "reverse alphabetic")
        ordered = sorted(alpha, key=lambda f: -service_count[f])
        posf = {f: i for i, f in enumerate(ordered, 1)}
        needs = sorted(
            max(posf[fams[b]] for b in o["blockers"]) for o in ops if o["write"]
        )
        print(
            "family tie order",
            tie,
            needs[math.ceil(len(needs) / 10) - 1],
            needs[math.ceil(len(needs) / 2) - 1],
        )
    pos = {b: i for i, b in enumerate(order, 1)}
    for field in ("blockers", "own_blockers"):
        need = sorted(
            max((pos[b] for b in o[field]), default=0) for o in ops if o["write"]
        )
        print(
            field,
            "tenth and half",
            need[math.ceil(len(need) / 10) - 1],
            need[math.ceil(len(need) / 2) - 1],
        )
    types = model_index(root)
    supported = {b for b in reach if covered(b, types)}
    print(
        "declared model types, extra tokens",
        len(types),
        sorted(supported),
        counts(ops, supported, "blockers"),
        counts(ops, supported | common, "blockers"),
    )
    print(
        "zero supported",
        counts(ops, set(), "blockers"),
        counts(ops, set(), "own_blockers"),
    )
    print(
        "blocker occurrences",
        sum(uses.values()),
        "own",
        sum(len(o["own_blockers"]) for o in ops),
    )


if __name__ == "__main__":
    root = Path.cwd()
    data = read_services(root)
    analyze(data, root, Path(sys.argv[1]))
    largest = sorted(data, key=lambda s: -len(data[s]))[:3]
    print("excluding", largest)
    analyze({s: r for s, r in data.items() if s not in largest}, root, None)
