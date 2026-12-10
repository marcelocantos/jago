"""Record the maker's two challenge ranges. Reuse the actual first 520 JVM/Go comparisons."""
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
classes=work/"seed-classes/maker"
homes={21:Path(os.environ["JAGO_JAVA_HOME"]),25:Path(os.environ["JAGO_JAVA25_HOME"])}
env=dict(os.environ,TZ="UTC",JAVA_TOOL_OPTIONS="-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
def digest(data):return hashlib.sha256(data).hexdigest()
def run(home,name,seed,count):
    heap = ["-Xmx512m"] if home == homes[25] and name == "misc" else []
    return subprocess.run([home/"bin/java",*heap,"-Xss8m","-XX:-OmitStackTraceInFastThrow","-cp",classes,"gen."+name+".Main",str(seed),count],env=env,capture_output=True,timeout=240,check=True).stdout
def first(a,b):
    op=""
    for i,(x,y) in enumerate(zip(a.splitlines(),b.splitlines()),1):
        if x!=y:return [i,op,x.decode("utf8","backslashreplace"),y.decode("utf8","backslashreplace")]
        if x.startswith(b"#"):op=x.decode("utf8","backslashreplace")
    return ["length",len(a),len(b)]
# A scratch checkpoint lets an interrupted run reuse already recorded programs.
checkpoint = work / "historical-resume.jsonl"
prior = {}
if checkpoint.is_file():
    for line in checkpoint.read_text().splitlines():
        record = json.loads(line)
        prior[(record["name"], record["seed"])] = record
controls = []
with gzip.open(out/"historical.jsonl.gz","wt") as stream:
    for seeds in sorted((root/"internal/translate/testdata/gen").glob("*/seeds.txt")):
        name=seeds.parent.name
        count=seeds.read_text().split()[1]
        for seed in [*range(101,141),*range(201,261)]:
            previous = prior.get((name, seed))
            if previous and name != "misc":
                stream.write(json.dumps(previous)+"\n")
                continue
            a=gzip.decompress((work/"fresh"/name/f"trace-{seed}.txt.gz").read_bytes()) if seed<200 else run(homes[21],name,seed,count)
            b=run(homes[25],name,seed,count)
            p=subprocess.run([work/("seed-bin-"+name),str(seed),count],capture_output=True,timeout=240)
            row=dict(name=name,seed=seed,operations=count,jvm21=digest(a),jvm25=digest(b),go=digest(p.stdout),exit=p.returncode)
            for rel,data in [(21,a),(25,b)]:
                if data!=p.stdout or p.returncode:
                    row["diff"+str(rel)]=first(data,p.stdout)
            if name == "misc":
                row["jdk25_heap"] = "512 MiB"
                if previous:
                    controls.append(dict(seed=seed, original=previous, bounded=row, same=previous["jvm25"]==row["jvm25"]))
            stream.write(json.dumps(row)+"\n")
        print(name,"100 pairs",flush=True)
if controls:
    (out/"misc-heap-control.json").write_text(json.dumps(controls,indent=2)+"\n")
