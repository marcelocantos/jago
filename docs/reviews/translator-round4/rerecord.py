"""Make an independent JVM recording of the sampled hand programs."""
from pathlib import Path
import shutil
import sys
import subprocess

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
# Re-record sampled hand cases into an input mirror, away from the frozen reference.
mirror=work/"sample-recording"
testdata=mirror/"internal/translate/testdata"
shutil.copytree(root/"internal/translate/testdata/fakepack",testdata/"fakepack")
names=sorted({s.split()[1] for s in (work/"witness-bin/needed").read_text().splitlines() if s.startswith("case ")})
for name in names:
    shutil.copytree(root/"internal/translate/testdata/cases"/name,testdata/"cases"/name)
with (work/"sample-rerecord.log").open("w") as log:
    subprocess.run([work/"recorder",*names],cwd=mirror,check=True,stdout=log,stderr=subprocess.STDOUT)
    for name in names:
        old=(root/"internal/translate/testdata/cases"/name/"expected.txt").read_bytes()
        new=(testdata/"cases"/name/"expected.txt").read_bytes()
        print(name,"equal" if old==new else "DIFFERENT",file=log)
