"""Extract first-party scan patterns and component/mapper candidates from actual Spring TRACE logs."""
import re
import sys
from pathlib import Path
from collections import Counter

work,dest=map(Path,sys.argv[1:])
for svc,prefix in (("mall","com/macro/mall/"),("lite","org/linlinjava/litemall/")):
    p=work/svc
    archive=dict(l.split("\t") for l in (p/"modules.tsv").read_text().splitlines())
    calls=sorted(set((p/"scan-roots.tsv").read_text().splitlines()))
    (dest/f"{svc}-scan-roots.tsv").write_text("scanner\tpackage\n"+"\n".join(calls)+"\n")
    rows=set()
    for line in (p/"boot.log").read_text(errors="replace").splitlines():
        if line.startswith("SCANROOT "): rows.add(("Boot package",line[9:],"-"))
        for pat in re.findall(r'(?:location pattern|pattern) \[([^\]]+)\]',line):
            if prefix.rstrip("/") in pat and ".class" in pat:
                rows.add(("scan pattern",pat,"-"))
        if "Identified candidate component" in line:
            for c in re.findall(r'('+prefix+r'[\w/$]+)\.class',line):
                rows.add(("scanner candidate",c,archive.get(c,"unknown")))
        if "Creating MapperFactoryBean" in line:
            for c in re.findall(r"'([\w.$]+)'",line):
                key=c.replace(".","/")
                if key in archive: rows.add(("mapper scanner",key,archive[key]))
    (dest/f"{svc}-scans.tsv").write_text("observation\tpackage or class\tarchive\n"+"".join("\t".join(r)+"\n" for r in sorted(rows)))
    print(svc,Counter(r[0] for r in rows),sorted(r[1] for r in rows if r[0] in ("scan pattern","Boot package")))
