"""Run the round-two live model comparison on Boot 4.2, using a Go build overlay."""
import json
import os
import pathlib
import subprocess
import sys

tree, scratch = map(lambda p: pathlib.Path(p).resolve(), sys.argv[1:])
source = tree / "docs/reviews/rt-jdbc-round2/modelr2/model_probe_r2_test.go"
body = source.read_text().replace('"jago-review-jdbc-r2-step4"', '"jago-review-jdbc-r3-live42"')
body = body.replace('resolveClasspath(t, root, scratch, "3.5.16")', 'resolveClasspath(t, root, scratch, "4.2.0")')
start = body.index("const goRunnerSrc")
pos = body.index("func main() {", start) + len("func main() {")
body = body[:pos] + '''
    if err := jdbc.UseLibraryVersions(&jdbc.LibraryVersions{SpringFramework: "7.1.0", PgJDBC: "42.7.14"}); err != nil { panic(err) }
''' + body[pos:]
temp = scratch / "model-live42.go"
temp.write_text(body)
overlay = scratch / "model-live42.json"
overlay.write_text(json.dumps({"Replace": {str(source): str(temp)}}))
cmd = ["go", "test", "-v", "-count=1", "-timeout", "30m", "-tags", "jagoreview", "-overlay", str(overlay),
       "-run", "^TestModelProbeR2TranslateBuildAndRunLive$", "./docs/reviews/rt-jdbc-round2/modelr2"]
raise SystemExit(subprocess.run(cmd, cwd=tree, env=dict(os.environ, GOWORK="off", JAGO_JDBC_BOOT_LINE="4.2")).returncode)
