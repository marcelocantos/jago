"""Record each experiment with one JVM and one Go process bound to loopback."""
import base64
import contextlib
import http.client
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import time
from urllib.parse import quote

W = Path(os.environ["W"])
R = Path(os.environ["R"])
F = Path(os.environ["F"])
TYPES = ["java.lang.String", "java.lang.Integer", "java.math.BigDecimal",
         "java.time.LocalDate", "review3.ReviewApp$Invoice"]
HARMLESS = [
    "server.compression.excluded-user-agents=Review", "server.compression.mime-types=text/plain",
    "server.compression.min-response-size=1B", "server.tomcat.processor-cache=0",
    "server.tomcat.resource.cache-ttl=1s", "server.tomcat.threads.min-spare=2",
    "server.tomcat.additional-tld-skip-patterns=review*.jar", "server.tomcat.accesslog.buffered=false",
    "server.tomcat.mbeanregistry.enabled=true", "spring.mvc.async.request-timeout=2s",
    "spring.mvc.log-request-details=true", "spring.mvc.log-resolved-exception=true",
    "spring.mvc.servlet.load-on-startup=2", "spring.mvc.view.suffix=.html",
    "spring.mandatory-file-encoding=US-ASCII", "spring.mvc.publish-request-handled-events=false"]
HONOURED = [
    "server.servlet.context-path=/recheck", "server.servlet.session.cookie.name=R3",
    "server.servlet.session.cookie.domain=review.example", "server.servlet.session.cookie.path=/reading",
    "server.servlet.session.cookie.secure=true", "server.servlet.session.cookie.http-only=false",
    "server.servlet.session.cookie.max-age=3m", "server.servlet.session.timeout=7m",
    "server.tomcat.use-relative-redirects=true", "spring.mvc.problemdetails.enabled=true",
    "server.max-http-request-header-size=12KB"]
JSON_PROPERTIES = [
    "spring.jackson.date-format=yyyy/MM/dd", "spring.jackson.default-property-inclusion=non_null",
    "spring.jackson.deserialization.fail-on-unknown-properties=true",
    "spring.jackson.mapper.accept-case-insensitive-properties=true",
    "spring.jackson.property-naming-strategy=KEBAB_CASE", "spring.jackson.serialization.indent-output=true",
    "spring.jackson.time-zone=Asia/Tokyo", "spring.jackson.default-leniency=false",
    "spring.jackson.locale=fr_FR", "spring.jackson.constructor-detector=use-properties-based",
    "spring.jackson.visibility.field=any"]

def freeport():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]

def exchange(port, method, path, headers=None, body=None):
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=45)
    try:
        h = {"Host":"review.test", "Accept":"application/json", "Connection":"close"}
        h.update(headers or {})
        c.request(method,path,body=body,headers=h)
        res = c.getresponse()
        raw=res.read()
        try:
            return {"status":res.status,"headers":res.getheaders(),"body":raw.decode("utf-8")}
        except UnicodeDecodeError:
            return {"status":res.status,"headers":res.getheaders(),"bodyBase64":base64.b64encode(raw).decode()}
    finally:
        c.close()

@contextlib.contextmanager
def server(args, logfile, port, ready):
    with logfile.open("w") as log:
        p = subprocess.Popen(args, cwd=W, stdout=log, stderr=subprocess.STDOUT)
        try:
            deadline = time.monotonic()+420
            while p.poll() is None:
                try:
                    if exchange(port,"GET",ready)["status"] == 200:
                        break
                except (OSError, http.client.HTTPException):
                    pass
                if time.monotonic()>deadline:
                    raise RuntimeError("readiness deadline: "+str(logfile))
                time.sleep(0.08)
            yield p
        finally:
            if p.poll() is None:
                p.terminate()
                try:
                    p.wait(12)
                except subprocess.TimeoutExpired:
                    p.kill()
                    p.wait()

def cases(full):
    cases = []
    def get(name, path, h=None, method="GET"):
        cases.append((name,method,path,h or {},None))
    def post(name,path,data):
        cases.append((name,"POST",path,{"Content-Type":"application/json"},data))
    get("tag","/entity",{"Accept":"text/plain","User-Agent":"Review","Accept-Encoding":"gzip"})
    get("session","/session",{"Accept":"text/plain"})
    get("redirect","/redirect")
    get("missing","/missing")
    get("error-path","/error")
    get("custom-error-path","/issue")
    get("wrong-number","/number/no")
    get("medium-head","/entity",{"X-Padding":"a"*8500})
    post("invoice","/invoice",'{"unitPrice":123.400,"batchNumber":9}')
    post("named","/invoice",'{"unit-price":"12.30"}')
    post("blank-invoice","/invoice",'{}')
    post("unknown","/invoice",'{"UNITPRICE":3.1,"other":7}')
    post("day","/day",'"2024-02-29"')
    if full:
        for name, headers in [
                ("same",{"If-None-Match":'"rev,7"'}), ("weak",{"If-None-Match":'W/"rev,7"'}),
                ("list",{"If-None-Match":'"older", "rev,7"'}), ("star",{"If-None-Match":"*"}),
                ("old",{"If-Modified-Since":"Tue, 01 Jan 2019 00:00:00 GMT"}),
                ("new",{"If-Modified-Since":"Fri, 01 Jan 2021 00:00:00 GMT"}),
                ("old-unmodified",{"If-Unmodified-Since":"Tue, 01 Jan 2019 00:00:00 GMT"})]:
            get(name,"/entity",headers)
        get("head","/entity",method="HEAD")
        get("options","/entity",method="OPTIONS")
        for name, value in [("ascii","27"),("fullwidth","１２"),("arabic","٣"),
                ("thin-space","1\u20032"),("plus","+42"),("matrix","14;m=2")]:
            get(name,"/number/"+quote(value,safe=";=+"))
        get("sum","/sum?n=5",{"X-Count":"3"})
        get("fraction","/sum?n=2.1",{"X-Count":"3"})
        for v in ["text/plain", "text/plain;version=1","text/plain;version=2", "text/*;q=0.7,application/json"]:
            get("media "+v,"/media",{"Accept":v})
        for v in ["1.40000000000000000000000007","1e500","-0.00",'"NaN"']:
            post("decimal "+v,"/decimal",v)
        post("dup","/invoice",'{"unitPrice":1,"unitPrice":2,"batchNumber":null}')
        post("escape","/integer",r'"\uD83D\uDE00"')
        post("integer-text","/integer",'"nine"')
        post("wrong-day","/day",'"2023-02-29"')
    return cases

def run(v,prop,full):
    line = ".".join(v.split(".")[:2])
    lib = W/f"app-{v}/install/recorder/lib"
    key = prop.split("=")[0] or "default"
    jp,gp = freeport(),freeport()
    ctx = "/recheck" if key=="server.servlet.context-path" else ""
    jlog,glog=W/"java-probe.log",W/"go-probe.log"
    args = ["java","-XX:ActiveProcessorCount=2","-XX:TieredStopAtLevel=1","-Duser.timezone=UTC","-Duser.language=en","-Duser.country=US",
            "-Dfile.encoding=UTF-8","-Djava.io.tmpdir="+str(W/"tmp"),"-cp",f"{W}/classes/{v}:{lib}/*",
            "review3.ReviewApp","--server.address=127.0.0.1","--server.port="+str(jp)]
    if prop:
        args += ["--"+prop]
    row={"version":v,"property":prop,"cases":[]}
    with server(args,jlog,jp,ctx+"/__rec/info") as j:
        row["javaExit"]=j.poll()
        dump = W/f"mapper-{v}.json"
        if j.poll() is None:
            live=exchange(jp,"POST",ctx+"/__rec/json/describe",{"Content-Type":"application/json"},json.dumps(TYPES))
            assert live["status"]==200, live
            dump.write_text(live["body"])
            if not prop:
                (W/f"base-{v}.json").write_bytes(dump.read_bytes())
            row["mapper"]=json.loads(live["body"])["mapper"]
        else:
            row["javaLog"]=jlog.read_text()[-4000:]
            dump=W/f"base-{v}.json"
        go=[str(W/"bin/service-v2"),"-boot",line,"-dump",str(dump),"-addr",f"127.0.0.1:{gp}","-prop",prop]
        with server(go,glog,gp,ctx+"/entity") as g:
            row["goExit"]=g.poll()
            row["goStartup"]=glog.read_text()
            if g.poll() is not None:
                row["goLog"]=glog.read_text()[-2000:]
            for name,method,path,h,b in cases(full):
                case={"name":name,"method":method,"path":ctx+path}
                for label,process,port in [("java",j,jp),("go",g,gp)]:
                    if process.poll() is None:
                        case[label]=exchange(port,method,ctx+path,h,b)
                row["cases"].append(case)
    return row

if __name__=="__main__":
    v=sys.argv[1]
    prefix="server.error." if v.startswith("3") else "spring.web.error."
    props = [""] if len(sys.argv)>2 and sys.argv[2]=="base" else HARMLESS + HONOURED + [
        prefix+"include-path=never",prefix+"include-message=always",prefix+"include-exception=true",
        prefix+"include-binding-errors=always",prefix+"path=/issue"] + JSON_PROPERTIES + (
        ["server.servlet.session.cookie.partitioned=true","spring.jackson.generator.write-bigdecimal-as-plain=true","spring.jackson.datatype.enum.write-enums-to-lowercase=true",
         "spring.jackson.parser.allow-single-quotes=true"] if v.startswith("3") else [
        "spring.jackson.json.read.allow-single-quotes=true","spring.jackson.use-jackson2-defaults=true",
        "spring.jackson.find-and-add-modules=false","spring.jackson.datatype.datetime.write-dates-as-timestamps=true",
        "spring.jackson.datatype.enum.write-enums-to-lowercase=true"]) + ["server.compression.enabled=true"]
    for p in props:
        row=run(v,p,p=="")
        with (W/f"pairs-{v}.jsonl").open("a") as out:
            out.write(json.dumps(row)+"\n")
        print(v,p or "default",row["javaExit"],row["goExit"],flush=True)
