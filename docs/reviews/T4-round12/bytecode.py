"""Compare archived application classes to sweep rows by caller, descriptor and PC."""
import collections
import json
from pathlib import Path
import re
import sys

import yaml

build, work, report_file = map(Path, sys.argv[1:])
report = json.loads(report_file.read_text())
prefixes = tuple(p for fw in yaml.safe_load((build / "packs/catalog.yaml").read_text())["frameworks"] for p in fw["prefixes"])
jdk = set((build / "packs/jdk-packages.txt").read_text().splitlines())
models = collections.defaultdict(list)
for path in sorted((build / "packs/models").glob("*.yaml")):
    model = yaml.safe_load(path.read_text())
    for owner, rule in (model.get("types") or {}).items():
        models[owner].append((model["pack"], rule or {}))

def model_match(owner, name, desc):
    matches = []
    for pack, rule in models[owner]:
        members = rule.get("members") or {}
        for key in (name + desc, name):
            if key in members:
                matches.append((pack, key, (members[key] or {}).get("dynamic", [])))
                break
        else:
            if rule.get("all_members"):
                matches.append((pack, "all_members", []))
    return matches

classes = {}
for chunk in (work / "javap.txt").read_text().split("Classfile ")[1:]:
    owner = chunk.splitlines()[0].split("/BOOT-INF/classes/")[1].removesuffix(".class")
    classes[owner] = chunk

def family(owner):
    if owner in classes:
        return "app"
    if owner.rpartition("/")[0] in jdk:
        return "jdk"
    if owner.startswith(prefixes):
        return "seam"
    return "other"

members = {"seam": {}, "jdk": {}}
all_sites = {}
for kind in members:
    for row in report[kind + "_members"] or []:
        members[kind][row["member"]] = row
        for site in row["sites"]:
            key = (site["class"], site["member"], site.get("pc", 0), row["member"])
            all_sites[key] = row

audit = []
reverse = {}
issues = []
direct = collections.Counter()
handles = set()
for cls, chunk in classes.items():
    bootstrap = collections.defaultdict(list)
    section = chunk.partition("BootstrapMethods:\n")[2].split("\nInnerClasses:")[0]
    for index, body in re.findall(r"^  (\d+): (.*?)(?=^  \d+: |\Z)", section, re.S | re.M):
        for path, desc in re.findall(r"REF_\w+ (\S+?):(\S+)", body):
            owner, _, target = path.rpartition(".")
            if family(owner) == "seam":
                bootstrap[index].append(owner + "." + target.strip('"') + desc)
    for method in re.split(r'\n(?=  \S)', chunk):
        lines = method.splitlines()
        if not lines or not any(line.strip() == "Code:" for line in lines):
            continue
        decl = lines[0].strip()
        desc = re.search(r'^    descriptor: (\S+)', method, re.M).group(1)
        name = decl.partition("(")[0].split()[-1]
        if name == cls.replace("/", "."):
            name = "<init>"
        if decl == "static {};":
            name = "<clinit>"
        caller = name + desc
        numbers = [(int(pc), int(line)) for line, pc in re.findall(r'^\s+line (\d+): (\d+)', method, re.M)]
        for pc, index in re.findall(r"^[ \t]*(\d+): invokedynamic[^\n]+// InvokeDynamic #(\d+):", method, re.M):
            for target in bootstrap[index]:
                handles.add((cls, caller, int(pc), target))
                if (cls, caller, int(pc), target) not in all_sites:
                    issues.append(("handle", cls, caller, int(pc), target))
        for pc, opcode, path, desc in re.findall(r'^[ \t]*(\d+): (\w+)[ \t]+[^\n]*?// (?:InterfaceMethod|Method|Field) ([^:\s]+):(\S+)', method, re.M):
            owner, _, name = path.rpartition(".")
            owner = owner or cls
            kind = family(owner)
            if kind not in members:
                continue
            name = name.strip('"')
            pc = int(pc)
            line = next((line for start, line in reversed(numbers) if start <= pc), 0)
            sig = owner + "." + name + desc
            if kind == 'jdk' and opcode.startswith('invoke'):
                reverse.setdefault(sig, (cls, caller, line, pc, opcode))
            row = all_sites.get((cls, caller, pc, sig))
            direct[kind] += 1
            if row is None:
                issues.append(("member", cls, caller, line, pc, sig))
                continue
            if line != next(s.get("line", 0) for s in row["sites"] if s["class"] == cls and s["member"] == caller and s.get("pc", 0) == pc):
                issues.append(("line", cls, caller, line, pc, sig))
            matching = model_match(owner, name, desc)
            if row["status"] == "pack" and not any(pack == row["pack"] for pack, key, dyn in matching):
                issues.append(("pack mismatch", cls, caller, line, pc, sig))
            audit.append((kind, row["status"], sig, cls, caller, line, pc, matching, opcode))
if (work / "jdeps.txt").exists():
    want = {(a.replace(".", "/"), b.replace(".", "/")) for a, b in
            re.findall(r'^[ \t]+(\S+)[ \t]+->[ \t]+(\S+)[ \t]+', (work / "jdeps.txt").read_text(), re.M)
            if family(b.replace(".", "/")) == "seam"}
    got = {(cls, t["type"]) for t in report["seam_types"] for cls in t["referenced_by"]}
    issues.extend(("type", *pair) for pair in sorted(want - got))
    print("jdeps", len(want), "edges", len({t for _, t in want}), "types")
print("classes", len(classes), "instructions", direct, "framework bootstrap sites", len(handles))
print("distinct direct members", dict(collections.Counter(k for k, s in {(r[0], r[2]) for r in audit})))
print("distinct status", collections.Counter((k, st) for k, st, sig in {(r[0], r[1], r[2]) for r in audit}))
print("issues", len(issues))
for issue in issues:
    print(*issue, sep="\t")
(work / "instructions.json").write_text(json.dumps(audit))
(work / "issues.json").write_text(json.dumps(issues))

(work / "reverse.json").write_text(json.dumps(reverse))
