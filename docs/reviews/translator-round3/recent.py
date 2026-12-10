"""Run from frozen checkout, with evidence directory as the only argument."""
import os
from pathlib import Path
import shutil
import subprocess
import sys

root = Path.cwd()
work = root / ".review"
review = Path(sys.argv[1]).resolve()
mirror = work / "recent"
testdir = mirror / "internal/translate"
cases = testdir / "testdata/cases"
shutil.copytree(review / "held25", cases, dirs_exist_ok=True)
if not (mirror / "rt").exists():
    (mirror / "rt").symlink_to(root / "rt")
home = Path(os.environ["JAGO_JAVA25_HOME"])
env = dict(os.environ, GOWORK="off", JAVA_HOME=str(home), JAGO_JAVA_HOME=str(home), TMPDIR=str(work / "tmp"))
def run(*argv, **kwargs):
    return subprocess.run(argv, env=env, check=True, **kwargs)
for case in sorted(cases.iterdir()):
    name = "Main" if case.name == "compact_main" else f"cases.{case.name}.Main"
    (case / "release.txt").write_text("25\n")
    if case.name == "compact_main":
        (case / "mainclass.txt").write_text("Main\n")
    out = work / "java25" / case.name
    run(home / "bin/javac", "-d", out, case / "Main.java")
    (case / "expected.txt").write_bytes(run(home / "bin/java", "-cp", out, name, stdout=subprocess.PIPE).stdout)
binary = work / "recent.test"
run("go", "test", "-c", "-o", binary, "./internal/translate")
for n in (1, 2):
    env["JAGO_KEEP"] = str(work / f"recent-go{n}")
    with (work / f"recent{n}.log").open("w") as log:
        rc = subprocess.run([binary, "-test.v", "-test.run=^TestDifferential$"], cwd=testdir, env=env, stdout=log, stderr=subprocess.STDOUT)
        print("TestDifferential", n, rc.returncode)
run("diff", "-qr", work / "recent-go1", work / "recent-go2")
