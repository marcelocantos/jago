import json
import subprocess
from compare import R, W, F, server, freeport, exchange

for v, mapper in [("3.5.16","com.fasterxml.jackson.databind.ObjectMapper"), ("4.0.2","tools.jackson.databind.ObjectMapper")]:
    classes = W/f"classes/{v}"
    cp = f"{classes}:{W}/app-{v}/install/recorder/lib/*"
    subprocess.run(["javac", "-parameters", "-cp", cp, "-d", classes,
                    F/"internal/witness/mvc/jago/witness/MvcDump.java", R/"src/ProductionWitness.java"],check=True)
    dump = R/f"results/production-mvc-{v}.json"
    result = subprocess.run(["java", "-XX:ActiveProcessorCount=2", "-cp", cp, "review3.ProductionWitness", mapper, dump],
                            cwd=W, capture_output=True,text=True,check=True)
    port = freeport()
    cmd = [str(W/"bin/service-v2"),"-boot",v[:3],"-addr",f"127.0.0.1:{port}","-mvc",str(dump),"-dump",str(W/f"base-{v}.json")]
    with server(cmd,W/"witness-go.log",port,"/entity") as go:
        out = {"spring": [s for s in result.stdout.splitlines() if s.startswith(("installed ","witness keys "))],
               "goExit":go.poll(),"goResponse":exchange(port,"GET","/entity") if go.poll() is None else None,
               "goLog":(W/"witness-go.log").read_text()}
    (R/f"results/production-witness-{v}.json").write_text(json.dumps(out,indent=1)+"\n")
