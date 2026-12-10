"""Run against an unmodified frozen source tree. Write Go build overlays and test output to the supplied scratch directory."""
import json
import os
import pathlib
import subprocess
import sys

tree, scratch = map(lambda p: pathlib.Path(p).resolve(), sys.argv[1:])
fixture = tree / "rt/jdbc/jdbctest/harness/fixture.go"
suite = tree / "rt/jdbc/jdbctest/suite.go"
for label in ("list", "reset", "both", "strict"):
    overlay = {}
    if label in ("list", "both", "strict"):
        replacement = scratch / ("fixture-" + label + ".go")
        text = "".join(line for line in fixture.read_text().splitlines(True)
                       if not ("MustCompile" in line and "List(12|N)" in line))
        if label == "strict":
            text = text.replace('c.Class = ""', '// retain the concrete collection class')
        replacement.write_text(text)
        overlay[str(fixture)] = str(replacement)
    if label in ("reset", "both"):
        replacement = scratch / ("suite-" + label + ".go")
        replacement.write_text(suite.read_text().replace("s.resetPool(main)", "// omit the per-scenario pool reset"))
        overlay[str(suite)] = str(replacement)
    mapping = scratch / (label + ".json")
    mapping.write_text(json.dumps({"Replace": overlay}))
    cmd = ["go", "test", "-json", "-count=1", "-tags", "jagoreview", "-overlay", str(mapping),
           "./docs/reviews/rt-jdbc-round2/jdbcr2"]
    with (scratch / ("mask-" + label + ".jsonl")).open("w") as out:
        status = subprocess.run(cmd, cwd=tree, env=dict(os.environ, GOWORK="off", JAGO_JDBC_BOOT_LINE="4.2"),
                                stdout=out).returncode
    print(label, status)
