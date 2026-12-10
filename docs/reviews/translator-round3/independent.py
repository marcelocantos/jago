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
group = sys.argv[2] if len(sys.argv) > 2 else "generators"
tag = {"generators": "audit", "stateful": "walk", "flow": "flow", "more": "more"}[group]
seeds = range(6) if tag == "audit" else [7717, 7733]
count = 128 if tag == "audit" else 5000
mirror = work / tag
testdir = mirror / "internal/translate"
gen = testdir / "testdata/gen"
gen.mkdir(parents=True, exist_ok=True)
if not (mirror / "rt").exists():
    (mirror / "rt").symlink_to(root / "rt")
shutil.copytree(root / "internal/translate/testdata/gen/common", gen / "common", dirs_exist_ok=True)
shutil.copytree(review / group, gen, dirs_exist_ok=True)
env = dict(os.environ, GOWORK="off", JAVA_HOME=subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip(), TZ="UTC", TMPDIR=str(work / "tmp"))
env["JAGO_JAVA_HOME"] = env["JAVA_HOME"]
env["JAVA_TOOL_OPTIONS"] = "-Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dstdout.encoding=UTF-8"
env["JAGO_KEEP"] = str(work / f"{tag}-go")
def run(*argv, cwd=root, **kwargs):
    return subprocess.run(argv, cwd=cwd, env=env, check=True, **kwargs)
classes = work / f"{tag}-classes"
jdk = Path(env["JAVA_HOME"]) / "bin"
run(jdk / "javac", "-g", "-parameters", "-encoding", "UTF-8", "--release", "21", "-d", classes, *sorted(gen.glob("*/*.java")))
for family in sorted((review / group).iterdir()):
    dest = gen / family.name
    (dest / "seeds.txt").write_text("".join(f"{s} {count}\n" for s in seeds))
    for s in seeds:
        data = run(jdk / "java", "-Xss8m", "-XX:-OmitStackTraceInFastThrow", "-cp", classes, f"gen.{family.name}.Main", str(s), str(count), stdout=subprocess.PIPE).stdout
        (dest / f"trace-{s}.txt.gz").write_bytes(gzip.compress(data, mtime=0))
run("go", "test", "-c", "-o", work / f"{tag}.test", "./internal/translate")
with (work / f"{tag}.log").open("w") as log:
    result = subprocess.run([work / f"{tag}.test", "-test.v", "-test.run=^TestGenerators$"], cwd=testdir, env=env, stdout=log, stderr=subprocess.STDOUT)
print("TestGenerators exit", result.returncode)
sys.exit(result.returncode)
