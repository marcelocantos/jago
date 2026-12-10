"""Send a large legal JSON request body with both standard HTTP/1.1 framing choices."""
import hashlib
import json
from compare import W, R, server, freeport, exchange

for v in ["3.5.16","4.0.2"]:
    jp,gp=freeport(),freeport()
    line=".".join(v.split(".")[:2])
    lib=W/f"app-{v}/install/recorder/lib"
    java=["java","-XX:ActiveProcessorCount=2","-XX:TieredStopAtLevel=1","-Duser.timezone=UTC",
          "-Duser.language=en","-Duser.country=US","-cp",f"{W}/classes/{v}:{lib}/*","review3.ReviewApp","--server.address=127.0.0.1",f"--server.port={jp}"]
    go=[str(W/"bin/service-v2"),"-addr",f"127.0.0.1:{gp}","-boot",line,"-dump",str(W/f"base-{v}.json")]
    results=[]
    headers={"Content-Type":"application/json"}
    body= b" "*(256*1024)+b'{"unitPrice":12.30,"batchNumber":5}'
    with server(java,W/"large-java.log",jp,"/__rec/info"),server(go,W/"large-go.log",gp,"/entity"):
        for frame in ["length","chunked"]:
            row={"framing":frame,"bodyBytes":len(body),"sha256":hashlib.sha256(body).hexdigest()}
            for who,port in [("spring",jp),("go",gp)]:
                content=body if frame=="length" else (body[i:i+2048] for i in range(0,len(body),2048))
                row[who]=exchange(port,"POST","/invoice",headers,content)
            results.append(row)
    (R/f"results/large-{v}.json").write_text(json.dumps(results,indent=2)+"\n")
