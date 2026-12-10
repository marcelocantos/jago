"""Run the descriptor inventory, reductions, the large NFC witness, and original maker ranges serially."""
import os
from pathlib import Path
import subprocess
import sys
import shutil

root,out=map(lambda p:Path(p).resolve(),sys.argv[1:3])
work=root/".review"
run=lambda argv,**kw:subprocess.run(argv,cwd=root,check=True,**kw)
prior=root/"docs/reviews/translator-round3"
def cases(group,src,release=21):
    env=dict(os.environ)
    if release==25:env["REVIEW_JDK"]=env["JAGO_JAVA25_HOME"]
    run(["sh",prior/"cases.sh",src,group],env=env)
    run([sys.executable,out/"collect.py",root,out,group])
for group,src,release in [("static",work/"final-routes",21),("r4reductions",out/"reductions",21),("deny21",out/"deny21",21),("deny25",out/"deny25",25)]:
    cases(group,src,release)
run([sys.executable,out/"route-audit.py",root,out])
nfc=work/"full-nfc.txt"
with (work/"nfc.log").open("w") as log:
    run([Path(os.environ["JAGO_JAVA_HOME"])/"bin/java",root/"rt/java/gen/nfc/Gen.java",nfc,"2000000"],stdout=log,stderr=subprocess.STDOUT)
    run(["go","test","-timeout","60m","-count=1","-v","-run","^TestNFCMatchesJDK$","./rt/java"],env=dict(os.environ,JAGO_NFC_VECTORS=str(nfc)),stdout=log,stderr=subprocess.STDOUT)
nfc25=work/"full-nfc25.txt"
with (work/"nfc.log").open("a") as log:
    run([Path(os.environ["JAGO_JAVA25_HOME"])/"bin/java",root/"rt/java/gen/nfc/Gen.java",nfc25,"2000000"],stdout=log,stderr=subprocess.STDOUT)
    # Unicode-version-specific decompositions change the generated leading inventory. Align by input.
    # Identical random tapes have identical inputs, in identical order, in the final 2,000,000 lines.
    count21=sum(1 for _ in nfc.open())-1
    count25=sum(1 for _ in nfc25.open())-1
    from itertools import islice
    def portions(path,count):
        with path.open() as stream:
            next(stream)
            prefix=dict(line.rstrip("\n").split("\t") for line in islice(stream,count-2000000))
        return prefix
    p21,p25=portions(nfc,count21),portions(nfc25,count25)
    with nfc.open() as a,nfc25.open() as b:
        for _ in islice(a,count21-2000000+1):pass
        for _ in islice(b,count25-2000000+1):pass
        differences=0
        for la,lb in zip(a,b,strict=True):
            if la!=lb:
                ia,va=la.split("\t");ib,vb=lb.split("\t")
                assert ia==ib
                differences+=1
    print("JDK21 input lines",count21,"JDK25 input lines",count25,"different normalized random inputs",differences,"shared prefix inputs with different NFC",sum(p21[k]!=p25[k] for k in p21.keys()&p25.keys()),file=log)
with (work/"historical.log").open("w") as log:
    run([sys.executable,out/"historical.py",root,out],stdout=log,stderr=subprocess.STDOUT)
run([sys.executable,out/"rerecord.py",root,out])
