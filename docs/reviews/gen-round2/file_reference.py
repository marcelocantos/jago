# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Compare the same file-configured reference directly and through wiringcheck."""
from live import serve
from probe import BIN, RAW, WORK, build, decision, qs, read, run, save

m = read(WORK / "factory-build/jago.yaml")
jar = m["jar"]
ref = WORK / "file-reference"
ref.mkdir(exist_ok=True)
(ref / "application.properties").write_text("review.extension=on\n")
facts = WORK / "file-reference-facts"
facts.mkdir(exist_ok=True)
run([BIN, "witness", "-config", "default", "-work", ref, "-timeout", "12m",
     "-o", facts / "default.json", jar, "--server.port=0"], tag="file-reference-witness")
# Keep the reference directory's inputs limited to its external configuration.
config = WORK / "external-config"
config.mkdir(exist_ok=True)
(config / "application.properties").write_bytes((ref / "application.properties").read_bytes())
m["facts"] = str(facts)
m["reference_configs"][0]["dir"] = str(config)
qid = "key:review.extension"
d = decision({"id": qid, "fingerprint": "uninitialised"}, "constrain", {"allowed": ["on"]})
q = qs(build("file-key-question", m, [d]))[qid]
d["fingerprint"] = q["fingerprint"]
build("file-reference-build", m, [d])
binary = WORK / "file-reference-build/out/bin/review"
serve("file-reference-direct", [binary], files={"application.properties": "review.extension=on\n"})
actual = run([binary, "--jago.beans"], cwd=config)
(RAW / "file-reference-direct.txt").write_text(actual.stdout)
r = run([BIN, "wiringcheck", "-bin", binary, "-o", RAW / "file-reference-wiring.json",
         WORK / "file-reference-build/jago.yaml", facts / "default.json"], cwd=config, check=False, tag="file-reference-check")
(RAW / "file-reference-wiring.txt").write_text(f"exit {r.returncode}\n" + r.stdout + r.stderr)
