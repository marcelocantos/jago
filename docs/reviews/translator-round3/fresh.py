"""Record forty extra seeds for each maker family, with the frozen official recorder."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import os
import subprocess

root = Path.cwd()
work = root / ".review"
dest = work / "fresh"
dest.mkdir(exist_ok=True)
env = dict(os.environ, GOWORK="off", GOMAXPROCS="3", JAGO_GEN_TRACES=str(dest), TMPDIR=str(work / "tmp"))
env["JAGO_JAVA_HOME"] = subprocess.check_output(["/usr/libexec/java_home", "-v", "21"],text=True).strip()
env["JAVA_HOME"] = env["JAGO_JAVA_HOME"]
env.pop("JAGO_JAVA25_HOME", None)
env.pop("JDK_JAVA_OPTIONS", None)
binary = work / "recorder"
subprocess.run(["go","build","-o",binary,"./internal/translate/record"],env=env,check=True)
families = sorted((root / "internal/translate/testdata/gen").glob("*/seeds.txt"))
def record(seeds):
    family = seeds.parent.name
    target = dest / family
    target.mkdir(exist_ok=True)
    size = seeds.read_text().split()[1]
    (target / "seeds.txt").write_text("".join(f"{n} {size}\n" for n in range(101,141)))
    with (target / "record.log").open("w") as log:
        return subprocess.run([binary,"-gen",family],env=env,stdout=log,stderr=subprocess.STDOUT).returncode
with ThreadPoolExecutor(max_workers=3) as pool:
    statuses = list(pool.map(record,families))
print("record exits",statuses,flush=True)
if any(statuses):
    raise SystemExit(1)
with (work / "fresh-replay.log").open("w") as log:
    result = subprocess.run(["go","test","-count=1","-v","-timeout=120m","-run","^TestGenerators$","./internal/translate/"],env=env,stdout=log,stderr=subprocess.STDOUT)
raise SystemExit(result.returncode)
