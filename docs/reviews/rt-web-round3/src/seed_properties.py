"""Exercise public property handling in the same emitted binary and original Spring jar."""
import json
from compare import R, W, exchange, freeport, server

rows = []
for prop in ["spring.jackson.json.read.allow-single-quotes=true", "spring.mvc.contentnegotiation.media-types.review=text/plain",
             "spring.mandatory-file-encoding=US-ASCII", "server.compression.enabled=true"]:
    row = {"property":prop}
    for label in ["spring","go"]:
        port = freeport()
        prefix = ["java","-Dfile.encoding=UTF-8","-XX:ActiveProcessorCount=2","-jar",str(W/"seed.jar")] if label=="spring" else [str(W/"seed-server")]
        cmd = prefix + ["--server.address=127.0.0.1",f"--server.port={port}","--"+prop]
        log = W/f"seed-property-{label}.log"
        with server(cmd,log,port,"/greeting") as proc:
            row[label] = {"exit":proc.poll()}
            if proc.poll() is None:
                row[label]["http"] = exchange(port,"GET","/greeting")
            else:
                row[label]["log"] = log.read_text()[-3000:]
    rows.append(row)
(R/"results/seed-properties.json").write_text(json.dumps(rows, indent=1)+"\n")
