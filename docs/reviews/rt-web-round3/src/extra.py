"""Replay published ratchet inputs on normal controller routes with error messages visible."""
from compare import F, R, TYPES, W, exchange, freeport, server
import base64
import json
import subprocess

TYPED = {"java.lang.Integer":"/integer", "java.time.LocalDate":"/day",
         "java.util.List<java.lang.String>":"/list",
         "java.util.Map<java.lang.String,java.lang.Object>":"/map"}

def sample():
    root=F/"rt/json/testdata"
    wanted=set((root/"jackson3-wording.txt").read_text().splitlines())
    selected=[]
    for file in sorted((root/"fixtures/boot-4.0").glob("gen*/*.json")):
        if file.name.startswith("witness"):
            continue
        used=set()
        for c in json.loads(file.read_bytes()).get("cases",[]):
            key="boot-4.0/"+file.parent.name+" "+c["id"]
            if key in wanted and c["type"] in TYPED and c["type"] not in used:
                selected.append((key,c))
                used.add(c["type"])
    return selected

def extras(version, profile):
    line=".".join(version.split(".")[:2])
    prop=("server.error." if line=="3.5" else "spring.web.error.")+"include-message=always"
    jp,gp=freeport(),freeport()
    args=["java","-XX:ActiveProcessorCount=2","-XX:TieredStopAtLevel=1","-Duser.timezone=UTC","-Duser.language=en","-Duser.country=US","-cp",f"{W}/classes/{version}:{W}/app-{version}/install/recorder/lib/*",
          "review3.ReviewApp","--spring.profiles.active="+profile,"--server.address=127.0.0.1",f"--server.port={jp}","--"+prop]
    out=[]
    with server(args,W/"extra-java.log",jp,"/__rec/info") as j:
        assert j.poll() is None
        mvc=W/"extra-mvc.json"
        mvc.write_text(exchange(jp,"GET","/__rec/mvc/describe")["body"])
        dump=W/"extra-mapper.json"
        dump.write_text(exchange(jp,"POST","/__rec/json/describe",{"Content-Type":"application/json"},json.dumps(sorted(set(TYPES)|set(TYPED))))["body"])
        go=[str(W/"bin/service-v2"),"-addr",f"127.0.0.1:{gp}","-boot",line,"-dump",str(dump),"-mvc",str(mvc),"-prop",prop]
        if profile.startswith("extra"):
            go+=["-extra"]
        if "ratchet" in profile:
            go+=["-no-filter"]
        with server(go,W/"extra-go.log",gp,"/entity") as g:
            if profile=="converter":
                out.append({"spring":exchange(jp,"GET","/entity"),"converters":json.loads(mvc.read_bytes())["messageConverters"],
                            "goExit":g.poll(),"goLog":(W/"extra-go.log").read_text()})
            else:
                assert g.poll() is None, (W/"extra-go.log").read_text()
                for path in ["/dispatch","/advice","/error"]:
                    out.append({"path":path,"spring":exchange(jp,"GET",path),"go":exchange(gp,"GET",path)})
                if profile=="extra,ratchet":
                    for key,c in sample():
                        inp=base64.b64decode(c["jsonBase64"]) if "jsonBase64" in c else c["json"].encode()
                        path=TYPED[c["type"]]
                        out.append({"ratchet":key,"path":path,"type":c["type"],"inputBase64":base64.b64encode(inp).decode(),
                                    "spring":exchange(jp,"POST",path,{"Content-Type":"application/json"},inp),
                                    "go":exchange(gp,"POST",path,{"Content-Type":"application/json"},inp),
                                    "converter":json.loads(exchange(jp,"POST","/__rec/json/roundtrip",{"Content-Type":"application/json"},
                                        json.dumps({"type":c["type"],"jsonBase64":base64.b64encode(inp).decode()}))["body"])})
            if profile.startswith("extra"):
                shape_cases=[("Bag","/bag",'{"label":"ink","sheets":80}'),("Flat","/flat",'{"title":"one"}'),("Medium","/medium",'{"kind":"print","edition":"first"}'),("Code","/code",'"14"')]
                qrows=[]
                for name,path,data in shape_cases:
                    typ="review3.Shapes$"+name
                    out.append({"path":path,"type":typ,"input":data,"spring":exchange(jp,"POST",path,{"Content-Type":"application/json"},data)})
                    qrows.append({"id":path,"type":typ,"input":base64.b64encode(data.encode()).decode()})
                out.append({"path":"/view","spring":exchange(jp,"GET","/view")})
                for row in out:
                    if "ratchet" in row:
                        qrows.append({"id":row["ratchet"],"type":row["type"],"input":row["inputBase64"]})
                td=W/"types-extra.json"
                td.write_text(exchange(jp,"POST","/__rec/json/describe",{"Content-Type":"application/json"},json.dumps(sorted({i["type"] for i in qrows})))["body"])
                probed=subprocess.run([W/"bin/mapper",td],input=json.dumps(qrows),text=True,capture_output=True,check=True)
                out.append({"mapper":json.loads(probed.stdout)})
    (R/f"results/{profile.replace(',', '-')}-{version}.json").write_text(json.dumps(out,indent=2)+"\n")

if __name__=="__main__":
    for v in ["3.5.16","4.0.2"]:
        for profile in (["extra","converter","extra,ratchet"] if v=="4.0.2" else ["extra","converter"]):
            extras(v,profile)
