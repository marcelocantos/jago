"""Intersect classfile declarations, live JVM annotation values and javac source positions."""
from collections import Counter
import json
from pathlib import Path
import sys
import yaml

work, build = map(Path, sys.argv[1:])
catalog = yaml.safe_load((build / "packs/catalog.yaml").read_text())
prefixes = tuple(p for fw in catalog["frameworks"] for p in fw["prefixes"])
def parts(target, kind):
    if kind == "annotation element":
        path, args = target.split("(", 1)
        owner, name = path.rsplit(".", 1)
        return owner.replace(".", "/"), name, "(" + args
    # The descriptor begins with L followed by its own binary class name.
    owner, suffix = target.rsplit(".", 1)
    desc = "L" + owner.replace(".", "/") + ";"
    assert suffix.endswith(desc)
    return owner.replace(".", "/"), suffix[:-len(desc)], desc
def frozen(store, kind):
    return store.split("(")[0] if kind == "annotation element" else store

stored = Counter(tuple(line.split("\t")) for line in (work / "stored.tsv").read_text().splitlines())
models = {}
for path in sorted((build / "packs/models").glob("*.yaml")):
    for key, rule in (yaml.safe_load(path.read_text()).get("types") or {}).items():
        models[key] = rule or {}
report = json.loads((work / "rest.json").read_text())
listed = {m["member"]:m for m in report["seam_members"]}
print("class\tdeclaration\tsource line\tencoded reference\tframework member\tmodel coverage\tsweep")
for line in (work / "annotation-sites.tsv").read_text().splitlines():
    cls, decl, number, kind, target = line.split("\t")
    owner, name, desc = parts(target, kind)
    key = cls, decl, kind, frozen(target, kind)
    assert stored[key] > 0, ("source/runtime reference missing from archive", key)
    stored[key] -= 1
    if owner.startswith("org/springframework/samples/") or not owner.startswith(prefixes): continue
    sig = owner + "." + name + desc
    rule = models.get(owner, {})
    match = rule.get("all_members") or name in (rule.get("members") or {}) or name+desc in (rule.get("members") or {})
    if sig in listed:
        field = "member listed elsewhere; annotation site absent"
    else:
        field = "member absent"
    print(cls, decl, number, kind, sig, "modelled" if match else "unmodelled", field, sep="\t")

assert not any(stored.values()), "archive contains unmatched runtime-visible annotation references"
