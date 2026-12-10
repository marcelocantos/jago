"""Check each claimed bytecode location and project blockers onto an independent call graph."""

from collections import Counter, defaultdict
from pathlib import Path
import gzip
import json
import os
import re
import subprocess
import sys
from provenance import sample
from recompute import covered, model_index, read_services
from routes import METHOD, inventory


def body_parts(raw):
    before, _, after = raw.partition("\n{\n")
    body, _, tail = after.partition("\n}\n")
    head = before.split("  minor version:", 1)[0].splitlines()[-1]
    parts = {"": head + "\n" + tail}
    starts = list(METHOD.finditer(body))
    for i, m in enumerate(starts):
        sig = m[2]
        if sig.startswith("("):
            match = re.search(r"(\S+)\(", m[1])
            label = match[1] if match else "<clinit>"
            if "." in label:
                label = "<init>"
            k = label + sig
        else:
            k = m[1].rsplit(" ", 1)[-1].rstrip(";")
        parts[k] = body[
            m.start() : starts[i + 1].start() if i + 1 < len(starts) else None
        ]
    return parts


def graph(classes, owner, sig):
    # No speculative subclass fan-out. If an interface or abstract method
    # has a single concrete project implementation, follow it as well.
    derived = defaultdict(set)
    for c, v in classes.items():
        stack = list(v["supers"])
        seen = set()
        while stack:
            parent = stack.pop()
            if parent not in classes or parent in seen:
                continue
            seen.add(parent)
            derived[parent].add(c)
            stack.extend(classes[parent]["supers"])

    def lookup(c, s):
        todo = [c]
        seen = set()
        while todo:
            p = todo.pop(0)
            if p in seen or p not in classes:
                continue
            seen.add(p)
            if s in classes[p]["methods"]:
                return p
            todo.extend(classes[p]["supers"])

    todo = [(owner, sig)]
    methods = set()
    while todo:
        c, s = todo.pop()
        p = lookup(c, s)
        if not p or (p, s) in methods:
            continue
        methods.add((p, s))
        _, calls, flags, _ = classes[p]["methods"][s]
        if "ACC_ABSTRACT" in flags:
            targets = {
                q
                for sub in derived[p]
                if (q := lookup(sub, s))
                and "ACC_ABSTRACT" not in classes[q]["methods"][s][2]
            }
            if len(targets) == 1:
                todo.append((targets.pop(), s))
        for opcode, ref in calls:
            if opcode == "invokedynamic" or not opcode.startswith("invoke"):
                continue
            target, _, desc = ref.partition(":")
            dest, sep, method = target.rpartition(".")
            todo.append(
                (dest.replace("/", ".") if sep else p, method.strip('"') + desc)
            )
    return {(c.replace(".", "/"), s) for c, s in methods}


def normalized(body):
    return body.replace('"', "").replace(".", "/").replace(":", "")


def token_found(b, body):
    name = b["name"]
    kind = b["kind"]
    token = name.removesuffix(" (method reference)").replace(".", "/")
    if kind == "framework-member" and "(" not in name:
        token = token.replace(":", "")
    start = 0
    while (pos := body.find(token, start)) >= 0:
        before = body[pos - 1 : pos] if pos else ""
        after = body[pos + len(token) : pos + len(token) + 1]
        if (
            not before or before == "L" or not (before.isalnum() or before in "_$/")
        ) and (not after or not (after.isalnum() or after in "_$")):
            return True
        start = pos + len(token)
    return False


def check(service, folder, ops, types, javap, out):
    claims = [
        json.loads(l) for l in (folder / "witness.jsonl").read_text().splitlines()
    ]
    pick = sample(service, ops)
    assert len(claims) == len(pick)
    classes = inventory(folder)
    graphs = [
        graph(
            classes, c["operation"]["class"].replace("/", "."), c["operation"]["method"]
        )
        for c in claims
    ]
    requested = defaultdict(set)
    for gr, c, i in zip(graphs, claims, pick):
        assert [b["kind"] + " " + b["name"] for b in c["blockers"]] == ops[i][
            "blockers"
        ]
        for b in c["blockers"]:
            w = b["where"]
            requested[w["class"]].add(w.get("member", ""))
        for owner, s in gr:
            requested[owner].update([s, ""])
    owners = sorted(requested)
    cp = os.pathsep.join([str(folder / "own.jar"), str(folder / "lib/*")])
    bodies = {}
    for i in range(0, len(owners), 50):
        names = owners[i : i + 50]
        proc = subprocess.run(
            [
                javap,
                "-J-Xmx768m",
                "-p",
                "-v",
                "-classpath",
                cp,
                *[n.replace("/", ".") for n in names],
            ],
            capture_output=True,
        )
        for text in re.split(r"(?m)^Classfile ", proc.stdout.decode(errors="replace"))[
            1:
        ]:
            # this_class is authoritative even for a class from the JDK image.
            m = re.search(r"(?m)^  this_class:.*?// (\S+)", text)
            if not m:
                continue
            owner = m[1]
            parts = body_parts(text)
            for member in requested[owner]:
                if member in parts:
                    bodies[owner, member] = normalized(parts[member])
    for gr, c, i in zip(graphs, claims, pick):
        methods = {q for q in gr}
        scope = methods | {(owner, "") for owner, s in gr}
        stats = Counter()
        details = []
        graphbody = "\n".join(bodies.get(q, "") for q in sorted(scope))
        for b in c["blockers"]:
            w = b["where"]
            q = w["class"], w.get("member", "")
            name = b["kind"] + " " + b["name"]
            at = token_found(b, bodies.get(q, ""))
            observed = token_found(b, graphbody)
            model = covered(name, types)
            stats["site"] += at
            stats["graph"] += observed
            stats["model"] += model
            stats["cross"] += bool(b.get("cross_cutting"))
            details.append([name, *q, at, observed, model])
        with gzip.open(folder / f"checked-{i}.json.gz", "wt") as f:
            json.dump(details, f)
        print(
            service,
            i,
            c["operation"]["name"],
            len(details),
            len(details) - stats["cross"],
            stats["site"],
            stats["model"],
            len(gr),
            stats["graph"],
            sep="\t",
            file=out,
            flush=True,
        )


if __name__ == "__main__":
    scratch, out = map(Path, sys.argv[1:])
    data = read_services(Path.cwd())
    types = model_index(Path.cwd())
    java = (
        Path(
            subprocess.check_output(
                ["/usr/libexec/java_home", "-v", "21"], text=True
            ).strip()
        )
        / "bin/javap"
    )
    with (out / "blocker-checks.tsv").open("w") as f:
        print(
            "service index operation full own named_at_reported_member already_modelled strict_methods reported_symbols_in_slice".replace(
                " ", "\t"
            ),
            file=f,
        )
        for s, ops in data.items():
            print(s, flush=True)
            check(s, scratch / s, ops, types, java, f)
