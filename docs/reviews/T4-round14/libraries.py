"""Join actual first-entry stacks, the registry, and independent application references to excluded archives."""
from collections import Counter, defaultdict
from pathlib import Path
import csv
import json
import re
import sys
import zipfile
import yaml

w, s, dest = map(Path, sys.argv[1:4])
catalog = yaml.safe_load((w/"packs/catalog.yaml").read_text())
framework = tuple(p for f in catalog["frameworks"] for p in f["prefixes"])
platform = set((w/"packs/jdk-packages.txt").read_text().splitlines())
def eligible(c):
    return not c.startswith(framework) and c.rpartition("/")[0] not in platform
for service in sys.argv[4:]:
    p = s/service
    excluded = {x["jar"]: x["classes"] for x in json.loads((p/"new.json").read_text())["unreferenced_libraries"]}
    # Select by actual binary name and owner. A jar can carry framework classes as well.
    archive = {}
    for jar in excluded:
        with zipfile.ZipFile(p/"BOOT-INF/lib"/jar) as z:
            for n in z.namelist():
                n = re.sub(r"^META-INF/versions/\d+/", "", n)
                if n.endswith(".class") and not n.startswith("META-INF/"):
                    archive[n[:-6]] = jar
    modules = dict(csv.reader((p/"modules.tsv").open(), delimiter="\t"))
    defs = list(csv.reader((p/"all-definitions.tsv").open(), delimiter="\t"))
    beans = defaultdict(set)
    for key, declared, target, candidate, factory, method in defs:
        for c in (declared,target):
            jar = archive.get(c.replace(".","/"))
            if jar: beans[jar].add(f"{key}={c} ({factory}.{method})")
    hits, loads, methods, init = (defaultdict(set) for _ in range(4))
    for line in (p/"boot.log").open(errors="replace"):
        for jar,name in re.findall(r"TRACE_CLASS\t([^\s]+)\t([\w/$]+)",line):
            if archive.get(name) == jar: loads[jar].add(name)
    edges, direct, resources = (defaultdict(set) for _ in range(3))
    for row in csv.reader((p/"executions.tsv").open(),delimiter="\t"):
        jar,c,m,*stack = row
        if archive.get(c) != jar: continue
        hits[jar].add(c)
        methods[jar].add((c,m))
        if m.startswith("<init>"): init[jar].add(c)
        external = []
        for frame in stack[1:]:
            cls = frame.partition("(")[0].rpartition(".")[0].replace(".","/")
            if archive.get(cls) == jar: continue
            if cls.startswith(("jdk/","java/","sun/","org/springframework/boot/loader/")): continue
            external.append(frame)
        if external:
            caller = external[0]
            if not caller.startswith("review."):
                # Keep one genuine method and stack example per calling method.
                first = caller.partition("(")[0]
                bucket = edges[jar]
                if first not in {x[0] for x in bucket}:
                    bucket.add((first,c,m," <- ".join(external[:6])))
    for c,loc,kind,ref in csv.reader((p/"attrs.tsv").open(),delimiter="\t"):
        if kind=="type" and ref in archive and eligible(ref): direct[archive[ref]].add((c,ref))
    # Original first-party resources, including those in private application modules.
    libs = p/"BOOT-INF/lib"
    tokens = re.compile(rb"[A-Za-z_$][A-Za-z0-9_$]*(?:[./][A-Za-z_$][A-Za-z0-9_$]*)+")
    def look(location, data):
        for token in set(tokens.findall(data)):
            name=token.decode().replace(".","/")
            if name in archive and eligible(name): resources[archive[name]].add((location,name))
    for path in (p/"BOOT-INF/classes").rglob("*"):
        if path.is_file() and path.suffix!=".class": look(str(path.relative_to(p)),path.read_bytes())
    for lib in set(modules.values())-{"BOOT-INF/classes"}:
        with zipfile.ZipFile(libs/lib) as z:
            for n in z.namelist():
                if not n.endswith((".class","/")): look(lib+"!/"+n,z.read(n))
    def write(name, header, rows):
        with (dest/f"{service}-{name}.tsv").open("w") as f:
            print(header,file=f)
            for row in rows: print(*row,sep="\t",file=f)
    write("libraries","jar\tnon-framework classes\tloaded\tran\tran outside frameworks/JDK\tconstructed\tmethods entered\tregistered beans\tfirst-party typed edges\tresource class literals",
          [(j,excluded[j],len(loads[j]),len(hits[j]),sum(map(eligible,hits[j])),len(init[j]),len(methods[j]),"; ".join(sorted(beans[j])),len(direct[j]),len(resources[j])) for j in sorted(excluded)])
    write("origins","jar\touter caller\texecuted class\tmethod\tobserved outer frames",[(j,*row) for j in sorted(edges) for row in sorted(edges[j])])
    write("library-refs","jar\tkind\tsource\tclass",[(j,k,*row) for j in sorted(excluded) for k,coll in (("type",direct),("resource",resources)) for row in sorted(coll[j])])
