"""Preserve original observations and distinguish a located refusal from a JVM mismatch."""
import collections
import gzip
import json
from pathlib import Path
import re
import sys

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
groups=sys.argv[3:]
for group in groups:
    rows=json.loads((work/(group+"-out")/"results.json").read_text())["cases"]
    for r in rows:
        raw=r["outcome"]
        verdict=raw
        se=r["go_stderr"]
        if "fatal error: all goroutines are asleep - deadlock!" in se or se.startswith("panic: runtime error:"):
            verdict="CRASH"
        elif raw=="MISMATCH" and r["diagnostics"] and "jago: not translated:" in se:
            verdict="REFUSED"
        elif raw=="MISMATCH" and ("has no evidence and is not modelled (D83)" in se or "jago: java.util.regex" in se and "not modelled" in se):
            if r["jvm_stdout"].startswith(r["go_stdout"]):verdict="REFUSED"
        if raw=="MATCH" and r["jvm_exit"]:
            def headline(st):
                m=re.search(r'(?m)^Exception in thread "main" ',st)
                if m is None:return None
                message=st[m.end():].splitlines()
                stop=next((i for i,line in enumerate(message) if line.startswith(("\tat ","\tSuppressed:","Caused by:"))),len(message))
                return "\n".join(message[:stop])
            if headline(r["jvm_stderr"])!=headline(se):
                verdict="MISMATCH"
        # Capturing at a called Java catch is observable. E.g. a varargs program that prints a
        # runtime restriction and carries on stays a difference in the transcript.
        r["review_outcome"]=verdict
    text=json.dumps(rows,indent=2).replace(str(root),"<scratch>")+"\n"
    dest=out/"results"
    dest.mkdir(exist_ok=True)
    (dest/(group+".json.gz")).write_bytes(gzip.compress(text.encode(),mtime=0))
    counts=collections.Counter(r["review_outcome"] for r in rows)
    print(group,dict(counts))
    for r in rows:
        if r["review_outcome"] not in ("MATCH","REFUSED"):
            print(" ",r["name"],r["review_outcome"])
