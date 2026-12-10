"""Verify the exact reactor artifacts against the Maven module declarations."""

import json
import sys
from pathlib import Path
import xml.etree.ElementTree as ET
import zipfile

work, out = map(Path, sys.argv[1:])
with (out / "reactor.tsv").open("w") as f:
    print(
        "service",
        "module artifacts",
        "listed in an aggregator",
        "census adopted",
        "extra contents",
        sep="\t",
        file=f,
    )
    for svc in json.loads((out / "modules.json").read_text()):
        n = svc["service"]
        project = work / n / "src"
        listed = set()
        for p in project.rglob("pom.xml"):
            if {"target", "node_modules", ".git"} & set(p.relative_to(project).parts):
                continue
            for child in ET.parse(p).getroot().findall(".//{*}modules/{*}module"):
                if child.text:
                    listed.add((p.parent / child.text.strip()).resolve())
        verified = []
        extra = []
        for name, target in svc["modules"].items():
            artifact = project / target
            module = artifact.parent.parent
            if module.resolve() in listed:
                verified.append(name)
            if name in svc["only_review"]:
                with zipfile.ZipFile(artifact) as z:
                    entries = [
                        c
                        for c in z.namelist()
                        if c.endswith(".class") and not c.startswith("META-INF/")
                    ]
                    compiled = sum(
                        (module / "target/classes" / c).is_file() for c in entries
                    )
                extra.append(
                    f"{name}: {compiled} compiled here / {len(entries)} packaged classes"
                )
        print(
            n,
            len(svc["modules"]),
            len(verified),
            len(svc["modules"]) - len(svc["only_review"]) + len(svc["only_census"]),
            "; ".join(extra) or "—",
            sep="\t",
            file=f,
        )
        if len(verified) != len(svc["modules"]):
            print(
                n,
                "no literal module entry",
                sorted(svc["modules"].keys() - set(verified)),
            )
