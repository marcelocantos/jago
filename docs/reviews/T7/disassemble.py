"""Disassemble independently identified application modules; never visit held-out services."""

import argparse
import glob
import gzip
import hashlib
import io
import json
import subprocess
import zipfile
from pathlib import Path

import yaml


def owned_modules(project):
    # Traverse actual build descriptors, including nested aggregator POMs.
    module_paths = {
        p.parent.resolve()
        for p in project.rglob("pom.xml")
        if not {"target", ".git", "node_modules"} & set(p.relative_to(project).parts)
    }
    outputs = {}
    for folder in module_paths:
        for jar in (folder / "target").glob("*.jar"):
            outputs.setdefault(jar.name, []).append(jar)
    return outputs


def run(repo, work, scratch):
    jdk = Path(
        subprocess.check_output(
            ["/usr/libexec/java_home", "-v", "21"], text=True
        ).strip()
    )
    inventory = []
    for service in yaml.safe_load((repo / "corpus/corpus.yaml").read_text())[
        "services"
    ]:
        if service["held_out"]:
            continue
        name = service["name"]
        project = work / name / "src"
        recipe = service["recipe"]
        pattern = recipe["jar"].replace("$JAGO_CACHE", str(work / name / "cache"))
        jar = Path(sorted(glob.glob(str(project / recipe["subdir"] / pattern)))[0])
        outputs = owned_modules(project)
        folder = scratch / name
        folder.mkdir(exist_ok=True, parents=True)
        cp = folder / "own.jar"
        classes = {}
        modules = {}
        with zipfile.ZipFile(jar) as boot:
            for entry in boot.namelist():
                if entry.startswith(
                    ("BOOT-INF/classes/", "WEB-INF/classes/")
                ) and entry.endswith(".class"):
                    classes[entry.split("/", 2)[2]] = boot.read(entry)
                if not entry.startswith(
                    ("BOOT-INF/lib/", "WEB-INF/lib/")
                ) or not entry.endswith(".jar"):
                    continue
                base = Path(entry).name
                nested = boot.read(entry) if base in outputs else None
                for candidate in outputs.get(base, []):
                    if candidate.read_bytes() != nested:
                        continue
                    modules[base] = str(candidate.relative_to(project))
                    with zipfile.ZipFile(io.BytesIO(nested)) as module:
                        for cls in module.namelist():
                            if cls.endswith(".class") and not cls.startswith(
                                "META-INF/"
                            ):
                                classes.setdefault(cls, module.read(cls))
                    break
        report = json.loads(
            (repo / "docs/census/services" / (name + ".json")).read_bytes()
        )
        expected = set(report.get("modules", []))
        inventory.append(
            dict(
                service=name,
                modules=modules,
                only_census=sorted(expected - modules.keys()),
                only_review=sorted(modules.keys() - expected),
                classes=len(classes),
                jar=str(jar.relative_to(work)),
                sha256=hashlib.file_digest(jar.open("rb"), "sha256").hexdigest(),
            )
        )
        with zipfile.ZipFile(cp, "w", zipfile.ZIP_DEFLATED) as out:
            for cls, data in classes.items():
                out.writestr(cls, data)
        names = sorted(
            k[:-6].replace("/", ".") for k in classes if k != "module-info.class"
        )
        print(
            name,
            len(names),
            inventory[-1]["only_census"],
            inventory[-1]["only_review"],
            flush=True,
        )
        with gzip.open(folder / "javap.gz", "wb", compresslevel=1) as output:
            for start in range(0, len(names), 256):
                raw = subprocess.check_output(
                    [
                        str(jdk / "bin/javap"),
                        "-J-Xmx768m",
                        "-v",
                        "-p",
                        "-classpath",
                        str(cp),
                        *names[start : start + 256],
                    ]
                )
                output.write(raw)
        (scratch / "modules.json").write_text(json.dumps(inventory, indent=1) + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    for arg in ("repo", "work", "scratch"):
        parser.add_argument(arg, type=Path)
    run(**vars(parser.parse_args()))
