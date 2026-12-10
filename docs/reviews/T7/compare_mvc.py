from collections import Counter
from pathlib import Path
import re
import sys
from recompute import read_services

scratch, out = map(Path, sys.argv[1:])
rows = read_services(Path.cwd())
with (out / "spring-mvc.tsv").open("w") as f:
    print(
        "service",
        "unique methods",
        "JVM mappings",
        "reported",
        "only JVM",
        "only report",
        sep="\t",
        file=f,
    )
    for service, ops in rows.items():
        folder = scratch / service
        err = (folder / "mvc.err").read_text()
        if "Exception in thread" in err or "error:" in err:
            raise RuntimeError(err)
        jvm = Counter()
        methods = set()
        for line in (folder / "mvc.txt").read_text().splitlines():
            match = re.fullmatch(r"([\w.$]+)\t([^\t]+)\t\[(.*?)\]\t(.*)", line)
            if not match:
                continue
            cls, m, vs, p = match.groups()
            methods.add((cls, m))
            for v in vs.split(", ") if vs else ["*"]:
                jvm[v + " " + (p or "/")] += 1
        measured = Counter(o["name"] for o in ops if o["kind"] == "http")
        print(
            service,
            len(methods),
            jvm.total(),
            measured.total(),
            " | ".join(sorted((jvm - measured).elements())) or "—",
            " | ".join(sorted((measured - jvm).elements())) or "—",
            sep="\t",
            file=f,
        )
