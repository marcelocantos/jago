import subprocess
import sys
from pathlib import Path
import yaml

work = Path(sys.argv[1])
for svc in yaml.safe_load(Path("corpus/corpus.yaml").read_text())["services"]:
    if svc["held_out"]:
        continue
    pin = subprocess.check_output(
        ["git", "-C", str(work / svc["name"] / "src"), "rev-parse", "HEAD"], text=True
    ).strip()
    assert pin == svc["rev"], svc["name"]
    print(svc["name"], pin)
