"""Continue the published round-13 oracles in a populated private scratch directory."""
import os
from pathlib import Path
import subprocess
import sys

w, s, c, old = map(Path,sys.argv[1:5])
case = sys.argv[5]
r = w/"docs/reviews/T4-round13"
r12 = w/"docs/reviews/T4-round12"
pet = s.parent/"jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
rest = c/"spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
def run(*args, **kwargs):
    return subprocess.run(args,check=True,**kwargs)
if case=="history":
    os.environ["T4_RESUME"]="1"
    h=s/"history"
    run(sys.executable,h/"pack.py",h/"round11",cwd=w)
    run(sys.executable,r/"recheck.py",w,h,pet,old)
    run(sys.executable,r12/"round10.py",w,s/"ten",old,h)
    e=h/"round11"
    run(sys.executable,r12/"historical_witness.py",e,w/"bin/jago")
    for name in ["app","boot-extra-idx","boot-extra-noidx","boot-sub-idx","boot-sub-noidx","boot-deep","boot-dup","boot-ver","war-ver"]:
        jars=[e/"jars"/(name+".jar")]
        if name=="app": jars.append(e/"jars/lib.jar")
        run(old,"sweep","-o",e/"reports"/("parent-"+name+".json"),*jars)
elif case=="baseline":
    # PetClinic's original report and jdeps inventory finished before the handover.
    script=(r/"baseline.sh").read_text()
    body=script[:script.index('mkdir "$work/pet"')]+script[script.index('"$old" sweep'):]
    body=body.replace('here=$(cd "$(dirname "$0")" && pwd)',f'here="{r}"')
    run("bash","-c",body,"baseline",w,s,pet,rest,old)
else:
    jar,prefix={
        "lite":(c/"litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar","litemall-"),
        "mall":(c/"mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar","mall-"),
        "eladmin":(c/"eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar","eladmin-"),
    }[case]
    source=(r/"prepare.py").read_text()
    assert (s/case/"modules.tsv").exists()
    # Use the already extracted independent first-party inventory.
    source=source[:source.index("work.mkdir()")]+source[source.index('j = Path'):source.index('with zipfile.ZipFile(archive)')]+ 'classes = work / "BOOT-INF/classes"\n'+source[source.index('print("SHA256"'):]
    sys.argv=["prepare.py",str(s/case),str(w),str(jar),str(old),prefix]
    exec(compile(source,"round13-prepare-resumed","exec"),{})
    with (s/case/"bytecode.log").open("w") as out:
        run(sys.executable,r/"instructions.py",w,s/case,s/case/"new.json",stdout=out)
