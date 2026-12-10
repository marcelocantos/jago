"""Compare both bean identities in the real witness with the archive and the CLI."""
from pathlib import Path
from io import BytesIO
import csv,json,sys,zipfile,yaml
from archives import JARS
w,s,c,d=map(Path,sys.argv[1:])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
prefix=tuple(p for group in catalog["frameworks"] for p in group["prefixes"])
jdk=set((w/"packs/jdk-packages.txt").read_text().splitlines())
rows=[]
for svc,jar in [("rest",c/JARS["rest"]),("reitti",c/"reitti/src/target/reitti-app.jar")]:
    beans=json.loads((s/(svc+"-facts.json")).read_bytes())["beans"]
    kept=set(json.loads((s/(svc+"-reconciled.json")).read_bytes())["kept_library_classes"])
    origins={}
    with zipfile.ZipFile(jar) as z:
        for p in z.namelist():
            if p.startswith("BOOT-INF/classes/") and p.endswith(".class"):origins[p[17:-6]]="app"
            if p.startswith("BOOT-INF/lib/") and p.endswith(".jar"):
                with zipfile.ZipFile(BytesIO(z.read(p))) as nested:
                    for f in nested.namelist():
                        if f.endswith(".class") and not f.startswith("META-INF/"): origins.setdefault(f[:-6],Path(p).name)
    for name,b in beans.items():
        for key in ("type","definition_class"):
            cl=b[key].replace(".","/")
            if cl not in origins or origins[cl]=="app" or cl in kept or cl.startswith(prefix) or cl.rpartition("/")[0] in jdk:continue
            factory=beans.get(b["factory_bean"],{}).get("type","").replace(".","/")
            rows.append([svc,name,key,cl,origins[cl],factory,b["factory_method"],factory.startswith(prefix)])
with (d/"real-unkept-definitions.tsv").open("w") as f:
    writer=csv.writer(f,delimiter="\t",lineterminator="\n")
    writer.writerow(["service","bean","facts field","archived class","jar","factory type","method","framework factory"]);writer.writerows(sorted(rows))
