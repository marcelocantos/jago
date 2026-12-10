"""Trace each executed excluded implementation back to its nearest outside class."""
import csv
import json
import sys
from pathlib import Path
import yaml
import zipfile
import re

w,s,d=map(Path,sys.argv[1:])
framework = tuple(p for f in yaml.safe_load((w/"packs/catalog.yaml").read_text())["frameworks"] for p in f["prefixes"])
jdk = set((w/"packs/jdk-packages.txt").read_text().splitlines())
def name(frame):
    # Java 9 stack elements may start with module/name. Package names inside the frame use dots.
    return frame.partition("(")[0].split("/")[-1].rpartition(".")[0].replace(".","/")
for n in ("mall","lite"):
    work=s/n
    rep=json.loads((work/"new.json").read_text())
    kept=set(rep["kept_library_classes"])
    kept.update(line.partition("\t")[0] for line in (work/"modules.tsv").read_text().splitlines())
    packaged={}
    for item in rep["unreferenced_libraries"]:
        jar=item["jar"]
        with zipfile.ZipFile(work/"BOOT-INF/lib"/jar) as z:
            packaged[jar]={re.sub(r"^META-INF/versions/\d+/", "", n[:-6]) for n in z.namelist() if n.endswith(".class")}
    stacks={}
    for jar,c,m,*frames in csv.reader((work/"executions.tsv").open(),delimiter="\t"):
        if c not in packaged[jar] or c.startswith(framework) or c.rpartition("/")[0] in jdk: continue
        for i,frame in enumerate(frames[1:],1):
            owner=name(frame)
            if owner not in kept and not owner.startswith(framework): continue
            key=(jar,owner,owner in kept)
            stacks.setdefault(key,(c,m," <- ".join(frames[1:i+4])))
            break
        else:
            stacks.setdefault((jar,"<no kept or framework frame>",False),(c,m," <- ".join(frames[1:9])))
    with (d/f"{n}-boundaries.tsv").open("w") as out:
        print("jar","nearest kept or framework caller","kept","executed class","method","stack excerpt",sep="\t",file=out)
        for (j,caller,k),row in sorted(stacks.items()):
            print(j,caller,k,*row,sep="\t",file=out)
