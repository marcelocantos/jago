"""Compare uninstrumented modules emitted by the round-three scripts with two real JDKs."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

def digest(data):
    return hashlib.sha256(data).hexdigest()

def observations(data):
    return re.split(rb"(?m)(?=^#[0-9]+ )", data)

def compare(want, actual):
    w, g = observations(want), observations(actual)
    differences = []
    for i in range(max(len(w), len(g))):
        a = w[i] if i < len(w) else b""
        b = g[i] if i < len(g) else b""
        if a != b:
            differences.append((i, a.decode("utf-8","backslashreplace"), b.decode("utf-8","backslashreplace")))
    return differences

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work",type=Path)
    parser.add_argument("out",type=Path)
    args=parser.parse_args()
    root=args.work.resolve()
    out=args.out.resolve()
    work=root/".review"
    review=root/"docs/reviews/translator-round3"
    own_env=dict(os.environ,TZ="UTC",JAVA_TOOL_OPTIONS="-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8")
    homes={21:Path(os.environ["JAGO_JAVA_HOME"]),25:Path(os.environ["JAGO_JAVA25_HOME"])}
    gen=root/"internal/translate/testdata/gen"
    for group,src in [("maker",gen),("audit",review/"generators"),("walk",review/"stateful"),("flow",review/"flow"),("more",review/"more")]:
        module=work/(group+"-go")
        build=work/"seed-classes"/group
        inputs=sorted(src.glob("*/Main.java"))
        subprocess.run([homes[21]/"bin/javac","-g","-parameters","-encoding","UTF-8","--release","21","-d",build,*sorted((gen/"common").glob("*.java")),*inputs],check=True)
        for source in inputs:
            name=source.parent.name
            count=int((source.parent/"seeds.txt").read_text().split()[1]) if group=="maker" else 128 if group=="audit" else 5000
            binary=work/("seed-bin-"+name)
            proc=subprocess.run(["go","build","-o",binary,"./gen/"+name],cwd=module,capture_output=True)
            diagnostics=""
            if group!="maker":
                log=(work/(group+".log")).read_text()
                run=re.search(r"(?ms)^=== RUN   TestGenerators/"+name+r"\n(.*?)(?=^=== RUN|^--- (?:PASS|FAIL)|\Z)",log)
                if run and "the generator does not translate cleanly" in run[1]:
                    diagnostics=run[1].strip()
            for seed in (347,910,1603):
                if group=="maker":
                    assert str(seed) not in {line.split()[0] for line in (source.parent/"seeds.txt").read_text().splitlines()}
                row=dict(group=group,name=name,seed=seed,count=count)
                vals={}
                for release,home in homes.items():
                    j=subprocess.run([home/"bin/java","-Xss8m","-XX:-OmitStackTraceInFastThrow","-cp",build,"gen."+name+".Main",str(seed),str(count)],env=own_env,capture_output=True,check=True)
                    vals[release]=j.stdout
                if diagnostics:
                    row.update(outcome="REFUSED",diagnostics=diagnostics)
                elif proc.returncode:
                    row.update(outcome="BUILD_FAILURE",compiler=proc.stderr.decode())
                else:
                    g=subprocess.run([binary,str(seed),str(count)],env=own_env,capture_output=True,timeout=240)
                    vals["Go"]=g.stdout
                    row.update(go_exit=g.returncode,stderr=g.stderr.decode("utf8","replace"))
                    for rel in homes:
                        diffs=compare(vals[rel],g.stdout)
                        row["d"+str(rel)]=len(diffs)
                        row["first"+str(rel)]=diffs[:1]
                    row["outcome"]="MATCH" if g.returncode==0 and vals[21]==g.stdout else "MISMATCH"
                row["hash"]={str(k):digest(v) for k,v in vals.items()}
                dest=out/"seed-results"/name
                dest.mkdir(parents=True,exist_ok=True)
                # Identical transcripts are represented once by digest.
                (dest/f"{seed}.json").write_text(json.dumps(row,indent=2)+"\n")
                for key,data in vals.items():
                    if key!=21 and data==vals[21]:continue
                    (dest/f"{seed}.{key}.gz").write_bytes(gzip.compress(data,mtime=0))
                print(group,name,seed,row["outcome"],row.get("d21"),row.get("d25"),flush=True)

if __name__=="__main__":
    main()
