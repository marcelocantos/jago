"""Install review inputs in a disposable copy of the frozen tree. Never edits a Git checkout."""
import argparse
import gzip
import json
import pathlib
import shutil
import subprocess

parser = argparse.ArgumentParser()
parser.add_argument("copy", type=pathlib.Path)
args = parser.parse_args()
root = args.copy.resolve()
scratch = pathlib.Path(subprocess.check_output(["scratch-root"], text=True).strip()).resolve()
if not root.is_relative_to(scratch) or any((d / ".git").exists() for d in [root, *root.parents]):
    parser.error("the destination must be an unversioned scratch copy")
review = pathlib.Path(__file__).resolve().parent
data = root / "rt/jdbc/testdata"
src = data / "recorder/src/main/java/jago/recorder"
for name in ("TxAndKeys.java", "PoolAndSync.java"):
    shutil.copyfile(review / name, src / name)
reg = src / "AllScenarios.java"
text = reg.read_text()
if "TxAndKeys.register" not in text:
    reg.write_text(text.replace("return scenarios;", "TxAndKeys.register(scenarios);\n"
                                "        PoolAndSync.register(scenarios, url, username, password);\n"
                                "        return scenarios;"))
matrix = data / "recorder/src/main/resources/binary-matrix.json"
spec = json.loads(matrix.read_text())
spec["types"] = [t for t in spec["types"] if not t["name"].startswith("audit-")] + json.loads((review / "types.json").read_text())
matrix.write_text(json.dumps(spec, indent=2) + "\n")
schema = data / "schema.sql"
if "CREATE EXTENSION IF NOT EXISTS hstore;" not in schema.read_text():
    with schema.open("a") as f:
        f.write("\nCREATE EXTENSION IF NOT EXISTS hstore;\n")
for line in ["3.5", "4.2"]:
    for path in (review / "fixtures" / line / "jdbc").glob("r3-binary-matrix-*.json.gz"):
        target = data / "fixtures" / ("boot-" + line) / path.stem
        target.write_bytes(gzip.decompress(path.read_bytes()))
