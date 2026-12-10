"""Collect JVM and Go transcripts for independent inputs after TestGenerators emitted its module."""
import collections
import gzip
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys

root = Path.cwd()
review, tag = Path(sys.argv[1]).resolve(), sys.argv[2]
work = root / ".review"
module = work / (tag+"-go")
if tag=="audit" and not module.exists():
    module=work / "independent-go"
inputs = work / tag / "internal/translate/testdata/gen"
out = review / "traces" / tag
out.mkdir(parents=True,exist_ok=True)
env = dict(os.environ,GOWORK="off",GOMAXPROCS="3")
def operations(data):
    lines=data.splitlines(keepends=True)
    result={}
    n=0
    for l in lines:
        m=re.match(rb"^#(\d+) ",l)
        if m:n=int(m[1])
        result[n]=result.get(n,b"")+l
    return result
for p in sorted(inputs.glob("*/seeds.txt")):
    name=p.parent.name
    dest=out / name
    dest.mkdir(exist_ok=True)
    for pattern in ("go-*.txt.gz", "stderr-*.txt", "diff-*.json", "timeout-*", "build.txt"):
        for previous in dest.glob(pattern):
            previous.unlink()
    shutil.copy2(p,dest/p.name)
    binary=work/(name+"-review-bin")
    proc=subprocess.run(["go","build","-o",binary,"./gen/"+name],cwd=module,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    if proc.returncode:
        (dest/"build.txt").write_bytes(proc.stdout)
    for seed,count in (line.split() for line in p.read_text().splitlines()):
        trace=p.parent/f"trace-{seed}.txt.gz"
        shutil.copy2(trace,dest/trace.name)
        if proc.returncode:continue
        try:
            actual=subprocess.run([binary,seed,count],env=env,capture_output=True,timeout=180)
        except subprocess.TimeoutExpired as e:
            (dest/f"timeout-{seed}").write_text("180 s")
            continue
        want=gzip.decompress(trace.read_bytes())
        if actual.returncode==0 and actual.stdout==want:
            print(name,seed,"MATCH")
            continue
        (dest/f"go-{seed}.txt.gz").write_bytes(gzip.compress(actual.stdout,mtime=0))
        (dest/f"stderr-{seed}.txt").write_bytes(actual.stderr.replace(str(root).encode(),b"<frozen>"))
        j,g=operations(want),operations(actual.stdout)
        diffs=[]
        for n in sorted(j.keys()|g.keys()):
            if j.get(n)==g.get(n):continue
            if n not in g:break
            diffs.append(n)
        gone=next((n for n in sorted(j) if n not in g),None)
        (dest/f"diff-{seed}.json").write_text(json.dumps(dict(exit=actual.returncode,operations=diffs,first_missing=gone))+"\n")
        print(name,seed,"diffs",len(diffs),"first",diffs[:1],"missing",gone)

