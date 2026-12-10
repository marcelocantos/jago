from compare import *
for v in ["3.5.16","4.0.2"]:
    port=freeport()
    lib=W/f"app-{v}/install/recorder/lib"
    props=F/"docs/reviews/rt-web-round2/app/src/main/resources"
    args=["java","-XX:ActiveProcessorCount=2","-XX:TieredStopAtLevel=1","-Duser.timezone=UTC","-Duser.language=en","-Duser.country=US","-cp",f"{props}:{W}/classes/{v}:{lib}/*","review2.App","--server.address=127.0.0.1",f"--server.port={port}"]
    with server(args,W/f"r2-{v}.log",port,"/__rec/info") as p:
        assert p.poll() is None
        subprocess.run([W/"bin/drive","-spring",f"http://127.0.0.1:{port}","-boot",".".join(v.split(".")[:2]),"-out",R/f"results/legacy/r2-drive-{v}.json"],cwd=W,check=True)
