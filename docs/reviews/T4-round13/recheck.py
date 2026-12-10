"""Run round 12's historical shell recipe as an independent stage in fresh scratch."""
import os
from pathlib import Path
import subprocess
import sys

build,history,pet,old=map(Path,sys.argv[1:])
source=(build/"docs/reviews/T4-round11/recheck.sh").read_text()
body=source[:source.index("BUILD=")] + f'BUILD="{build}"\nDEST="{history / "historical"}"\nPET="{pet}"\nJAGO="{build / "bin/jago"}"\nPARENT="{old}"\n' + source[source.index('REPO="$BUILD"'):]
body=body.replace("/Users/marcelo/work/github.com/marcelocantos/jago/docs",str(build/"docs"))
with (history/"historical.log").open("w") as log:
    subprocess.run(["bash","-c",body],cwd=build,stdout=log,stderr=subprocess.STDOUT,check=True,env=dict(os.environ,GOWORK="off"))
