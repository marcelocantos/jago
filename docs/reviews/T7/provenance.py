from pathlib import Path
import json
import subprocess
import sys
from recompute import read_services


def sample(name, ops):
    order = sorted(
        range(len(ops)), key=lambda i: (len(ops[i]["blockers"]), ops[i]["name"], i)
    )
    return [order[0], order[-1]] + (
        [order[len(order) // 2]]
        if name in {"metersphere", "nacos", "ruoyi", "wvp-gb28181-pro"}
        else []
    )


if __name__ == "__main__":
    binary, work, scratch = map(Path, sys.argv[1:4])
    rows = read_services(Path.cwd())
    for svc in json.loads((scratch / "modules.json").read_text()):
        s = svc["service"]
        if sys.argv[4:]:
            with (scratch / s / "declarations.json").open("w") as f:
                subprocess.run(
                    [
                        str(binary),
                        str(work / svc["jar"]),
                        str(work / s / "src"),
                        "--operations",
                    ],
                    stdout=f,
                    check=True,
                )
            continue
        with (scratch / s / "witness.jsonl").open("w") as f:
            subprocess.run(
                [
                    str(binary),
                    str(work / svc["jar"]),
                    str(work / s / "src"),
                    *map(str, sample(s, rows[s])),
                ],
                stdout=f,
                check=True,
            )
        print(s, flush=True)
