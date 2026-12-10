"""Rebuild the published round-10 jars and compare both product binaries."""
import os
from pathlib import Path
import runpy
import shutil
import sys

build, dest, old, history = map(Path, sys.argv[1:])
loader = history / "loader"
if dest.exists():
    raise SystemExit("use an empty destination")
os.environ["GOWORK"] = "off"
mod = runpy.run_path(str(build / "docs/reviews/T4-round10/pack.py"))
g = mod["compile_all"].__globals__
src = build / "docs/reviews/T4-round10"
g.update(REPO=build, BUILD=build, SRC=src / "src", EMIT=src / "emit.go", SP=loader, HIST=history / "historical")
dest.mkdir()
local_lib = loader / "BOOT-INF/lib"
local_lib.mkdir(parents=True, exist_ok=True)
for file in (history / "historical/extract/BOOT-INF/lib").glob("*.jar"):
    shutil.copyfile(file, local_lib / file.name)
lib = g["extract_libs"](dest / "lib")
g["compile_all"](dest / "classes", lambda *names: ":".join(str(lib[n]) for n in names))
g["emit"](dest / "craft")
built = g["package"](dest, dest / "classes", dest / "jars", lib)
for label, binary in (("old", old), ("new", build / "bin/jago")):
    g["JAGO"] = binary
    out = dest / label
    out.mkdir()
    g["sweep_all"](out, built)
    if list(out.glob("*.err")):
        raise SystemExit(f"failed sweep under {out}")
