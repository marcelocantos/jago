"""Direct and hybrid calls to the unmodified seed application and its emitted executable."""
import json
from compare import R, W, freeport, server, exchange

jp, gp = freeport(), freeport()
java = ["java", "-XX:ActiveProcessorCount=2", "-jar", str(W/"seed.jar"),
        "--server.address=127.0.0.1", f"--server.port={jp}"]
go = [str(W/"seed-server"), "--server.address=127.0.0.1", f"--server.port={gp}",
      f"--jago.upstream.url=http://127.0.0.1:{jp}"]
rows = []
with server(java, W/"seed-java.log", jp, "/greeting") as j:
    assert j.poll() is None
    with server(go, W/"seed-go.log", gp, "/greeting") as g:
        for path in ["/greeting", "/env"]:
            row = {"path": path, "spring": exchange(jp, "GET", path), "goExit": g.poll()}
            if g.poll() is None:
                row["go"] = exchange(gp, "GET", path)
            else:
                row["goLog"] = (W/"seed-go.log").read_text()
            rows.append(row)
(R/"results/seed-http.json").write_text(json.dumps(rows, indent=1)+"\n")
