"""Export from different directories, reversing both case and requested-class order in the test caller."""
import filecmp
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
src=root/"internal/translate/differential_test.go"
original=src.read_text()
env=dict(os.environ,GOWORK="off")
def cmd(args,**kw):
    return subprocess.run(args,env=env,check=True,**kw)
def tree(path):
    return {str(f.relative_to(path)):hashlib.sha256(f.read_bytes()).hexdigest() for f in path.rglob("*") if f.is_file()}
summary={}
for release in (21,25):
    if release==21:
        inputs=[out/"unseen"/k for k in ("close_chain","record_compact","sealed_switch","init_default","inner_capture","ref_default","finally_yield","generic_bridge")]
    else:
        inputs=sorted((out/"held25").iterdir())+[root/"internal/translate/testdata/cases"/n for n in ("unnamed_variables","unnamed_patterns","gatherers_scoped_values","flexible_constructors","record_patterns","sequenced_collections")]
    results={}
    for reverse in (False,True):
        mirror=work/f"order-{release}-{int(reverse)}"
        testdir=mirror/"internal/translate"
        cases=testdir/"testdata/cases"
        (mirror/"rt").parent.mkdir(parents=True,exist_ok=True)
        (mirror/"rt").symlink_to(root/"rt")
        var=original
        if reverse:
            var=var.replace('"sort"', '"sort"\n "slices"') if '"slices"' not in var else var
            var=var.replace("sort.Strings(names)","sort.Sort(sort.Reverse(sort.StringSlice(names)))")
            start,end=var.index("func classesOf("),var.index("// mainClassOf")
            var=var[:start]+var[start:end].replace("return out","slices.Reverse(out); return out")+var[end:]
        try:
            src.write_text(var)
            binary=mirror/"suite"
            cmd(["go","test","-c","-o",binary,"./internal/translate"],cwd=root)
        finally:
            src.write_text(original)
        home=Path(env["JAGO_JAVA_HOME" if release==21 else "JAGO_JAVA25_HOME"])
        for p in (reversed(inputs) if reverse else inputs):
            dest=cases/p.name
            shutil.copytree(p,dest)
            (dest/"release.txt").write_text(str(release)+"\n")
            compiled=mirror/"classes"/p.name
            cmd([home/"bin/javac","-g","-parameters","-d",compiled,*dest.rglob("*.java")],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
            main="Main" if p.name=="compact_main" else f"cases.{p.name}.Main"
            if main=="Main":(dest/"mainclass.txt").write_text("Main\n")
            ref=cmd([home/"bin/java","-cp",compiled,main],stdout=subprocess.PIPE).stdout
            (dest/"expected.txt").write_bytes(ref)
            results[p.name]=ref.decode()
        env["JAGO_KEEP"]=str(mirror/"emitted")
        with (work/f"order-{release}-{int(reverse)}.log").open("w") as log:
            proc=subprocess.run([binary,"-test.v","-test.timeout=60m","-test.run=^TestDifferential$"],cwd=testdir,env=env,stdout=log,stderr=subprocess.STDOUT)
        print(release,reverse,proc.returncode,flush=True)
        if not reverse:first=tree(mirror/"emitted")
        else:
            second=tree(mirror/"emitted")
            summary[release]=dict(results=results,files=len(first),changed=sorted(k for k in first.keys()|second.keys() if first.get(k)!=second.get(k)))
(out/"order.json").write_text(json.dumps(summary,indent=2)+"\n")
