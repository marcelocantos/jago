"""Check the precise disposition of sites lost through closure using unchanged class bytes."""
import csv,json,subprocess,sys,zipfile
from pathlib import Path
w,s,d=map(Path,sys.argv[1:])
cases=[("routes",s/"routes/targets.jar",["hidden/Maker","hidden/Made"])]
for n,pkg in [("ant-zero","shelf/pantry"),("unicode","épicerie"),("escaped-value","pantry"),("bound-15","p"+"b"*15)]:
    p=s/("scan-"+n)
    with zipfile.ZipFile(p/"app.jar") as jar:(p/"kitchen.jar").write_bytes(jar.read("BOOT-INF/lib/kitchen.jar"))
    cases.append((n,p/"kitchen.jar",[pkg+"/Pan"]))
with (d/"closure-controls.tsv").open("w") as f:
    t=csv.writer(f,delimiter="\t",lineterminator="\n")
    t.writerow(["case","identical dependency promoted to input","class","method","line","member","status"])
    for n,p,hosts in cases:
        report=p.parent/"control.json"
        subprocess.run([w/"bin/jago","sweep","-o",report,p,*sorted((s/"seed-libs").glob("*.jar"))],check=True)
        data=json.loads(report.read_bytes())
        for host in hosts:
            observed=[(site,m) for m in data["seam_members"] if "StringUtils.trimAllWhitespace(" in m["member"] for site in m["sites"] if site["class"]==host]
            assert len(observed)==1 and observed[0][1]["status"]=="open"
            site,m=observed[0]
            t.writerow([n,p.name,host,site["member"],site["line"],m["member"],m["status"]])
