from pathlib import Path
import json
from routes import inventory
import os
import subprocess
import sys
import zipfile

if __name__ == "__main__":
    work, scratch = map(Path, sys.argv[1:])
    jdk = Path(
        subprocess.check_output(
            ["/usr/libexec/java_home", "-v", "21"], text=True
        ).strip()
    )
    for svc in json.loads((scratch / "modules.json").read_text()):
        name = svc["service"]
        dest = scratch / name / "lib"
        dest.mkdir(exist_ok=True)
        with zipfile.ZipFile(work / svc["jar"]) as z:
            for entry in z.namelist():
                if entry.startswith(
                    ("BOOT-INF/lib/", "WEB-INF/lib/")
                ) and entry.endswith(".jar"):
                    (dest / Path(entry).name).write_bytes(z.read(entry))
        # The annotations audit already inspects every owned class. Call the
        # actual MVC resolver on the concrete types owning detected HTTP routes.
        folder = dest.parent
        routes = json.loads((folder / "routes.json").read_text())
        owners = {
            x[0]
            for n, handlers in routes.items()
            if n.split()[0]
            in {
                "*",
                "GET",
                "PUT",
                "POST",
                "DELETE",
                "PATCH",
                "HEAD",
                "OPTIONS",
                "TRACE",
            }
            for x in handlers
        }
        classes = inventory(folder)

        def controller(name, seen):
            if name in (
                "org.springframework.stereotype.Controller",
                "org.springframework.web.bind.annotation.RestController",
            ):
                return True
            if name in seen or name not in classes:
                return False
            seen.add(name)
            cls = classes[name]
            return any(
                controller(n, seen)
                for n in cls["supers"] + [a for a, _ in cls["annotations"]]
            )

        owners = sorted(
            owners
            | {
                n
                for n, c in classes.items()
                if "interface " not in c["header"]
                and "abstract " not in c["header"]
                and controller(n, set())
            }
        )
        cp = str(folder / "own.jar") + os.pathsep + str(dest / "*")
        result = subprocess.run(
            [
                str(
                    Path(os.environ["REVIEW_JAVA_25_PLUS"])
                    if name == "reitti"
                    else jdk / "bin/java"
                ),
                "-Xmx512m",
                "-classpath",
                cp,
                str(Path(__file__).with_name("SpringMappings.java")),
                *owners,
            ],
            capture_output=True,
        )
        (folder / "mvc.txt").write_bytes(result.stdout)
        (folder / "mvc.err").write_bytes(result.stderr)
        print(name, result.returncode, len(result.stdout.splitlines()), flush=True)
        result.check_returncode()
