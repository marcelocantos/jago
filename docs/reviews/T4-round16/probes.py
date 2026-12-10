"""Replay every round-15 annotation with the original placement generator."""
import csv
import json
import subprocess
import sys
import zipfile
from pathlib import Path
import yaml
from archives import JARS

w,s,c,d = map(Path,sys.argv[1:])
p=s/"probes"
p.mkdir(exist_ok=True)
frozen=w/"docs/reviews/T4-round15"
with (frozen/"catalogue.tsv").open() as f:
    rows=list(csv.DictReader(f,delimiter="\t"))
cat=yaml.safe_load((w/"packs/catalog.yaml").read_text())
ordinary=cat["ordinary_annotations"]
java=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())/"bin"
asm=c/"reitti/cache/m2/org/ow2/asm"
cp=":".join(str(asm/x/"9.9"/(x+"-9.9.jar")) for x in ("asm","asm-tree"))
subprocess.run([java/"javac","-proc:none","-cp",cp,"-d",p,frozen/"CatalogueSeeds.java"],check=True)
with (d/"annotation-probes.tsv").open("w") as out:
    print("service","annotation","placement","disposition","kinds","via","ordinary entry",sep="\t",file=out)
    for svc in ("portal","shenyu","eladmin"):
        lib=p/svc
        lib.mkdir(exist_ok=True)
        with zipfile.ZipFile(c/JARS[svc]) as jar:
            for name in jar.namelist():
                if name.startswith("BOOT-INF/lib/") and name.endswith(".jar"):
                    (lib/Path(name).name).write_bytes(jar.read(name))
        candidates=sorted({r["API"] for r in rows if r["classpath"]==svc and r["position"] in ("method","type")})
        (p/"operands").write_text("".join("annotation-literal\t"+api+"\n" for api in candidates))
        mapping=subprocess.check_output([java/"java","-cp",f"{p}:{cp}:{lib}/*","review.CatalogueSeeds",p/"operands",p/"app.jar"],text=True)
        subprocess.run([w/"bin/jago","sweep","-o",p/"out.json",p/"app.jar",*sorted(lib.glob("*.jar"))],check=True)
        report=json.loads((p/"out.json").read_text())
        hosts={h["class"]:h for h in report["participants"]}
        for api,host,pos in (line.split("\t") for line in mapping.splitlines()):
            h=hosts.get(host,{})
            kinds=h.get("kinds") or ([h["kind"]] if h else [])
            o=next((p for p in ordinary if p==api or (p.endswith("/") and api.startswith(p))),"")
            result="classified" if set(kinds)-{"unclassified"} else "unclassified" if kinds else "ordinary" if o else "unexplained"
            print(svc,api,pos,result,",".join(kinds),",".join(h.get("via",[])) or "-",o or "-",sep="\t",file=out)
