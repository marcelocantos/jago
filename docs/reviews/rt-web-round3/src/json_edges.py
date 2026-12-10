"""Check selected JSON inputs through the review application's public HTTP routes."""
import json
from compare import W, R, freeport, exchange, server

for version in ["3.5.16", "4.0.2"]:
    jp, gp = freeport(), freeport()
    lib = W / f"app-{version}/install/recorder/lib"
    java = ["java", "-XX:ActiveProcessorCount=2", "-XX:TieredStopAtLevel=1",
            "-Duser.timezone=UTC", "-cp", f"{W}/classes/{version}:{lib}/*",
            "review3.ReviewApp", "--spring.profiles.active=extra",
            "--server.address=127.0.0.1", f"--server.port={jp}"]
    rows = []
    with server(java, W/"edge-java.log", jp, "/__rec/info"):
        types = ["java.lang.Integer", "java.lang.String", "java.math.BigDecimal", "java.time.LocalDate",
                 "review3.ReviewApp$Invoice", "java.util.List<java.lang.String>",
                 "java.util.Map<java.lang.String,java.lang.Object>"]
        dump = W / "edges-mapper.json"
        dump.write_text(exchange(jp, "POST", "/__rec/json/describe", {"Content-Type":"application/json"}, json.dumps(types))["body"])
        go = [str(W/"bin/service-v2"), "-boot", version[:3], "-addr", f"127.0.0.1:{gp}",
              "-dump", str(dump), "-extra", "-no-filter"]
        with server(go, W/"edge-go.log", gp, "/entity"):
            cases = [("non-finite", "/decimal", "NaN"), ("infinity", "/decimal", "Infinity"),
                     ("astral", "/list", '["\\uD83D\\uDE00"]'), ("unicode", "/list", '["🌱","三"]'),
                     ("duplicate", "/map", '{"a":1,"a":2}')]
            for depth in [32, 498, 501]:
                cases.append((f"nested-{depth}", "/map", '{"a":'+"["*depth+"0"+"]"*depth+"}"))
            for name, path, data in cases:
                row = {"name":name,"path":path,"input":data}
                for side, port in [("spring", jp), ("go", gp)]:
                    row[side] = exchange(port, "POST", path, {"Content-Type":"application/json"}, data.encode())
                rows.append(row)
    (R/f"results/json-edges-{version}.json").write_text(json.dumps(rows,indent=1)+"\n")
    print(version, [(r["name"],r["spring"]["status"],r["go"]["status"]) for r in rows])
