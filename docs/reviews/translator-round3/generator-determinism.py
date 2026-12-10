"""Compare complete emitted generator modules from separate exports and translations."""
from pathlib import Path
import filecmp
import os
import subprocess
import sys

root = Path.cwd()
work = root / ".review"
home = subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()
env = dict(os.environ, GOWORK="off", JAVA_HOME=home, JAGO_JAVA_HOME=home, TMPDIR=str(work/"tmp"))
for tag in ("audit", "walk", "flow", "more", "maker"):
    cwd = (work/tag if tag!="maker" else root)/"internal/translate"
    binary = work/("audit.test" if tag=="maker" else tag+".test")
    first = work/(tag+"-go")
    second = work/(tag+"-determinism")
    for target in ([first, second] if tag=="maker" else [second]):
        env["JAGO_KEEP"]=str(target)
        subprocess.run([binary, "-test.run=^TestGenerators$/^$"], cwd=cwd, env=env, check=True)
    left = {p.relative_to(first) for p in first.rglob("*") if p.is_file()}
    right = {p.relative_to(second) for p in second.rglob("*") if p.is_file()}
    changed = sorted(left^right) + [p for p in sorted(left&right) if not filecmp.cmp(first/p, second/p, shallow=False)]
    print(tag, len(left), "files", "differ" if changed else "identical", *changed, flush=True)
    if changed:
        sys.exit(1)
