"""Run D82 challenges in a disposable copy of the frozen product, restoring its bytes on exit."""
import os
from pathlib import Path
import subprocess
import sys

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
coverage=root/"internal/translate/coverage_test.go"
table=root/"packs/models/jdk-coverage.tsv"
strings=root/"rt/java/string.go"
big=root/"rt/java/bigdecimal.go"
saved={p:p.read_bytes() for p in (coverage,table,strings,big)}
def gate(name,**extra):
    with (work/("gate-"+name+".log")).open("wb") as log:
        result=subprocess.run(["go","test","-timeout","60m","-count=1","-v","-run","^TestJDKCoverage$","./internal/translate"],cwd=root,stdout=log,stderr=subprocess.STDOUT,env=dict(os.environ,**extra))
        print(name,result.returncode,flush=True)
def restore():
    for path,content in saved.items():path.write_bytes(content)
try:
    # Save the already compiled witnesses at the beginning of the original verification loop.
    mark="\t// Unmutated: each program agrees"
    content=coverage.read_text()
    assert mark in content
    coverage.write_text(content.replace(mark,(out/"retain-witnesses.txt").read_text()+"\n"+mark))
    gate("sample",REVIEW_WITNESSES=str(work/"witness-bin"))
    restore()
    rows=table.read_text().splitlines()
    selected=[i for i,l in enumerate(rows) if l.startswith(("java/lang/String.isBlank(","java/math/BigInteger.abs(","java/time/Instant.getNano("))]
    assert len(selected)==3
    for i in selected:
        rows[i]=rows[i].split("\t")[0]+"\tcase\tcase boxing skip"
    table.write_text("\n".join(rows)+"\n")
    gate("three-rows")
    restore()
    old='func StringIsEmpty(s string) bool { return s == "" }'
    assert old in strings.read_text()
    strings.write_text(strings.read_text().replace(old,'func StringIsEmpty(s string) bool { return false }'))
    oldbig='return &BigInteger{new(big.Int).Abs(b.v)}'
    assert oldbig in big.read_text()
    big.write_text(big.read_text().replace(oldbig,'return b'))
    gate("two-implementations")
    restore()
    # Real wrong output reachable by an ordinary string; also test a malformed mode/duplicate row.
    strings.write_text(strings.read_text().replace(old,'func StringIsEmpty(s string) bool { return s == "" || s == "invoice/D82" }'))
    rows=table.read_text().splitlines()
    i=next(i for i,l in enumerate(rows) if l.endswith(" perturb"))
    reference=rows[i].split("\t")[0]
    rows.insert(i,reference+"\tcase\tcase invented skip")
    rows[i+1]=rows[i+1].removesuffix(" perturb")+" unrecognized-mode"
    table.write_text("\n".join(rows)+"\n")
    (work/"weak-tamper.txt").write_text(reference+"\n")
    gate("blind-controls")
    env=dict(os.environ,JAGO_REVIEW_WORK=str(work/"blind-work"))
    subprocess.run([work/"harness",out/"mutation-control",root,work/"blind-out"],check=True,env=env)
finally:
    restore()
