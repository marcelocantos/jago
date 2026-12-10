"""Independently enumerate explicit seam references along the narrower application call graph."""

from pathlib import Path
import json
import re
import sys
import yaml
from check_sites import graph
from recompute import covered, model_index
from routes import inventory


def calculate(classes, methods, cat, types, jdk):
    app = {c.replace(".", "/") for c in classes}
    prefixes = tuple(p for f in cat["frameworks"] for p in f["prefixes"])
    primitives = {(r["owner"], r["name"]) for r in cat["primitives"]}
    denied_types = set(cat["dynamic_types"])
    denied_prefixes = tuple(p["prefix"] for p in cat["dynamic_packages"])
    benign = set(cat["benign_members"])
    blocked = set()

    def framework(owner):
        return (
            owner not in app
            and owner.startswith(prefixes)
            and owner.rpartition("/")[0] not in jdk
        )

    def use(owner):
        if framework(owner) and owner not in types:
            blocked.add("framework-type " + owner)

    def descriptor(desc):
        for owner in re.findall(r"L([\w$/]+);", desc):
            use(owner)

    for cls, sig in sorted(methods):
        c = classes[cls.replace("/", ".")]
        anns, ops, _, _ = c["methods"][sig]
        for annotation, _ in anns + c["annotations"]:
            use(annotation.replace(".", "/"))
        descriptor(sig)
        for opcode, ref in ops:
            target, sep, desc = ref.partition(":")
            if not sep:
                use(target.strip('"'))
                continue
            if opcode == "invokedynamic":
                continue
            target = target.replace('"', "")
            owner, sep, member = target.rpartition(".")
            if not sep:
                owner = cls
            use(owner)
            descriptor(desc)
            name = owner + "." + member
            if framework(owner) and owner in types:
                token = "framework-member " + name + desc
                if not covered(token, types):
                    blocked.add(token)
            if (
                opcode.startswith("invoke")
                and (name not in benign and owner + ".*" not in benign)
                and (
                    (owner, member) in primitives
                    or owner in denied_types
                    or owner.startswith(denied_prefixes)
                )
            ):
                blocked.add("jvm-primitive " + name)
    return blocked


if __name__ == "__main__":
    scratch, out = map(Path, sys.argv[1:])
    root = Path.cwd()
    types = model_index(root)
    cat = yaml.safe_load((root / "packs/catalog.yaml").read_text())
    jdk = set((root / "packs/jdk-packages.txt").read_text().splitlines())
    with (out / "strict.tsv").open("w") as f:
        print(
            "service",
            "operation",
            "full",
            "own",
            "methods",
            "independent_explicit",
            "overlap_with_full",
            "only_independent_examples",
            sep="\t",
            file=f,
        )
        for module in json.loads((scratch / "modules.json").read_text()):
            s = module["service"]
            folder = scratch / s
            classes = inventory(folder)
            for line in (folder / "witness.jsonl").read_text().splitlines():
                c = json.loads(line)
                op = c["operation"]
                methods = graph(classes, op["class"].replace("/", "."), op["method"])
                blocked = calculate(classes, methods, cat, types, jdk)
                full = {b["kind"] + " " + b["name"] for b in c["blockers"]}
                print(
                    s,
                    op["name"],
                    len(full),
                    sum(not b.get("cross_cutting") for b in c["blockers"]),
                    len(methods),
                    len(blocked),
                    len(blocked & full),
                    " | ".join(sorted(blocked - full)[:3]) or "—",
                    sep="\t",
                    file=f,
                )
