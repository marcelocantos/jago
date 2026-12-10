"""Locate all classes in the live registry against every nested jar, independently of retention."""
from pathlib import Path
from collections import defaultdict,Counter
import sys,zipfile,json,yaml

w,s,d=map(Path,sys.argv[1:])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
prefix=tuple(p for fw in catalog["frameworks"] for p in fw["prefixes"])
jdk=set((w/"packs/jdk-packages.txt").read_text().splitlines())
for n in ("mall","lite"):
    p=s/n
    inventory=defaultdict(set)
    for path in (p/"BOOT-INF/lib").glob("*.jar"):
        with zipfile.ZipFile(path) as jar:
            for name in jar.namelist():
                if name.endswith(".class") and not name.startswith("META-INF/"):
                    inventory[name[:-6]].add(path.name)
    rep=json.loads((p/"new.json").read_text())
    kept=set(rep["kept_library_classes"])
    scopes={l.split("\t")[1].replace(".","/") for l in (p/"scan-roots.tsv").read_text().splitlines()}
    eligible=set()
    for line in (p/"all-definitions.tsv").read_text().splitlines():
        bean,declared,target,candidate=line.split("\t")
        for name in (declared,target):
            c=name.replace(".","/")
            if c not in inventory or c.startswith(prefix) or c.rpartition("/")[0] in jdk: continue
            eligible.add((c,bean,",".join(sorted(inventory[c])),candidate,any(c.startswith(root+"/") for root in scopes),c in kept))
    missing=[r for r in sorted(eligible) if not r[-1]]
    print(n,"archived non-framework dependency classes in registry",len({r[0] for r in eligible}),"absent",len({r[0] for r in missing}),"in scanned packages",len({r[0] for r in missing if r[-2]}))
    (d/f"{n}-registry-misses.tsv").write_text("class\tbean\tarchive\tconfiguration candidate\tin measured scan\tkept\n"+"".join("\t".join(map(str,r))+"\n" for r in missing))
