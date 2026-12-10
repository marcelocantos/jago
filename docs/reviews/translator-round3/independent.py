"""Run from the root of the frozen checkout. Supply this evidence directory as argv[1]."""
import gzip
import os
from pathlib import Path
import shutil
import subprocess
import sys

root = Path.cwd()
review = Path(sys.argv[1]).resolve()
work = root / ".review"
mirror = work / "audit"
testdir = mirror / "internal/translate"
gen = testdir / "testdata/gen"
gen.mkdir(parents=True, exist_ok=True)
if not (mirror / "rt").exists():
    (mirror / "rt").symlink_to(root / "rt")
shutil.copytree(root / "internal/translate/testdata/gen/common", gen / "common", dirs_exist_ok=True)
shutil.copytree(review / "generators", gen, dirs_exist_ok=True)
env = dict(os.environ, GOWORK="off", JAVA_HOME=subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip(), TZ="UTC", TMPDIR=str(work / "tmp"))
env["JAGO_JAVA_HOME"] = env["JAVA_HOME"]
env["JAVA_TOOL_OPTIONS"] = "-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8"
env["JAGO_KEEP"] = str(work / "independent-go")
def run(*argv, cwd=root, **kwargs):
    return subprocess.run(argv, cwd=cwd, env=env, check=True, **kwargs)
classes = work / "audit-classes"
jdk = Path(env["JAVA_HOME"]) / "bin"
run(jdk / "javac", "-d", classes, *sorted(gen.glob("*/*.java")))
for family in sorted((review / "generators").iterdir()):
    dest = gen / family.name
    (dest / "seeds.txt").write_text("".join(f"{s} 128\n" for s in range(6)))
    for s in range(6):
        data = run(jdk / "java", "-XX:-OmitStackTraceInFastThrow", "-cp", classes, f"gen.{family.name}.Main", str(s), "128", stdout=subprocess.PIPE).stdout
        (dest / f"trace-{s}.txt.gz").write_bytes(gzip.compress(data, mtime=0))
run("go", "test", "-c", "-o", work / "translate.test", "./internal/translate")
with (work / "independent.log").open("w") as log:
    result = subprocess.run([work / "translate.test", "-test.v", "-test.run=^TestGenerators$"], cwd=testdir, env=env, stdout=log, stderr=subprocess.STDOUT)
print("TestGenerators exit", result.returncode)
sys.exit(result.returncode)
