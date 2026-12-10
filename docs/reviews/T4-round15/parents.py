import csv
import json
from pathlib import Path
import subprocess
import sys
import zipfile

s,d=map(Path,sys.argv[1:])
j=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())/"bin"
asm=s/"scantrace/asm.jar"
subprocess.run([j/"javac","-proc:none","-cp",f"{s}/visitor:{asm}","-d",s/"visitor",d/"ExplainParents.java"],check=True)
with (d/"losses.tsv").open() as f: losses=list(csv.reader(f,delimiter="\t"))[1:]
with (d/"retained-ancestry.tsv").open("w") as out:
    print("archive","class","lost via","current via","descendant explaining former via",sep="\t",file=out)
    for n in sorted({r[0] for r in losses}):
        p=s/n
        if n=="lite":
            archive=s.parent/"jago-census/litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar"
            with zipfile.ZipFile(archive) as z:
                for item in z.namelist():
                    if item.startswith("BOOT-INF/lib/") and item.endswith(".jar"): z.extract(item,p)
        roles={v["class"]:v for v in json.loads((p/"new.json").read_text())["participants"]}
        lines=[]
        for svc,_,family,c,lost in losses:
            if svc!=n: continue
            assert family=="via"
            lines.append("\t".join((c,lost,",".join(roles[c]["via"]))))
        result=subprocess.run([j/"java","-cp",f"{s}/visitor:{asm}:{p}/BOOT-INF/lib/*","review.ExplainParents"],input="\n".join(lines)+"\n",check=True,capture_output=True,text=True)
        for row in result.stdout.splitlines(): print(n,row,sep="\t",file=out)
