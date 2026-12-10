"""Check whether direct/meta participant rules take precedence for each annotation in the six archives."""
from pathlib import Path
import json,subprocess,sys,zipfile
from archives import JARS
w,s,c,d=map(Path,sys.argv[1:])
j=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())/"bin"
asm=c/"reitti/cache/m2/org/ow2/asm"
cp=":".join(str(asm/x/"9.9"/(x+"-9.9.jar")) for x in ("asm","asm-tree"))
for n,jar in JARS.items():
    p=s/"all-probes"/n
    p.mkdir(parents=True,exist_ok=True)
    lib=p/"lib"
    lib.mkdir(exist_ok=True)
    with zipfile.ZipFile(c/jar) as z:
        for path in z.namelist():
            if path.startswith("BOOT-INF/lib/") and path.endswith(".jar"): (lib/Path(path).name).write_bytes(z.read(path))
    names={line.split("\t")[1] for line in (s/"audit"/(n+".tsv")).open() if line.startswith("declaration\t")}
    (p/"names").write_text("".join("annotation\t"+a+"\n" for a in sorted(names)))
    mapping=subprocess.check_output([j/"java","-cp",f"{s}/probes:{cp}:{lib}/*","review.CatalogueSeeds",p/"names",p/"probe.jar"],text=True)
    subprocess.run([w/"bin/jago","sweep","-o",p/"probe.json",p/"probe.jar",*sorted(lib.glob("*.jar"))],check=True)
    roles={x["class"]:x for x in json.loads((p/"probe.json").read_text())["participants"] or []}
    with (p/"results.tsv").open("w") as out:
        for line in mapping.splitlines():
            a,h,pos=line.split("\t")
            z=roles.get(h,{})
            print(a,pos,",".join(z.get("kinds") or [z.get("kind","absent")]),",".join(z.get("via") or []),sep="\t",file=out)
