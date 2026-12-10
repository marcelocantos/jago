"""Replay the published fixtures from a frozen checkout into fresh scratch."""
import os
from pathlib import Path
import subprocess
import sys
import zipfile

build, work, old = map(Path, sys.argv[1:])
if work.exists():
    raise SystemExit("use an empty destination")
work.mkdir()
env = dict(os.environ, GOWORK="off", PYTHONDONTWRITEBYTECODE="1")
new = build / "bin/jago"
pet = Path("/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
with zipfile.ZipFile(pet) as jar:
    for entry in jar.namelist():
        if entry.startswith("org/springframework/boot/loader/"):
            jar.extract(entry, work / "loader")
previous = build / "docs/reviews/T4-round11"
script = (previous / "pack.py").read_text()
script = script[:script.index('PIN = Path(')] + f"JAGO = Path({str(new)!r})\nPARENT = Path({str(old)!r})\nLOADER = Path({str(work / 'loader')!r})\n" + script[script.index('JAVA_HOME = Path'):]
script = script.replace('REPO = Path("/Users/marcelo/work/github.com/marcelocantos/jago")', f'REPO = Path({str(build)!r})')
script = script.replace('p.get("where") or {}', 'p.get("where") or p')
# Add the directory entries required by JarLauncher, before the same bodies.
script = script.replace("for name, data, stored in entries:", """for directory in sorted({str(directory) + "/" for name, _, _ in entries
                                 for directory in Path(name).parents if str(directory) != "."}):
            z.writestr(directory, b"")
        for name, data, stored in entries:""")
script = script.replace('"spring-aop-7.1.0.jar",\n', '"spring-aop-7.1.0.jar", "commons-logging-1.4.0.jar",\n', 1)
script = script.replace('"spring-data-commons-4.2.0.jar",\n    ))', '"spring-data-commons-4.2.0.jar", "commons-logging-1.4.0.jar",\n    ))')
(work / "pack.py").write_text(script)
with (work / "pack.log").open("w") as log:
    subprocess.run([sys.executable, work / "pack.py", work / "round11"], stdout=log, stderr=subprocess.STDOUT, env=env, cwd=build, check=True)
hist = (previous / "recheck.sh").read_text()
hist = hist[:hist.index("BUILD=")] + f'BUILD="{build}"\nDEST="{work / "historical"}"\nPET="{pet}"\nJAGO="{new}"\nPARENT="{old}"\n' + hist[hist.index('REPO="$BUILD"'):]
hist = hist.replace("/Users/marcelo/work/github.com/marcelocantos/jago/docs", str(build / "docs"))
with (work / "historical.log").open("w") as log:
    subprocess.run(["bash", "-c", hist], stdout=log, stderr=subprocess.STDOUT, env=env, cwd=build, check=True)
