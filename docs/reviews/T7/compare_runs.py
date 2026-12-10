"""Compare file sets and bytes against the Git objects under review."""

from pathlib import Path
import hashlib
import subprocess
import sys

one, two, output = map(Path, sys.argv[1:])
commit = "fb351c1c"
prefix = "docs/census/"
paths = {
    p.removeprefix(prefix)
    for p in subprocess.check_output(
        ["git", "ls-tree", "-r", "--name-only", commit, "--", prefix], text=True
    ).splitlines()
}
for folder in [one, two]:
    assert {
        str(p.relative_to(folder)) for p in folder.rglob("*") if p.is_file()
    } == paths
with output.open("w") as out:
    print(
        "file",
        "bytes",
        "SHA-256 shared by committed blob and both runs",
        sep="\t",
        file=out,
    )
    for name in sorted(paths):
        reference = subprocess.check_output(["git", "show", f"{commit}:{prefix}{name}"])
        for folder in (one, two):
            assert reference == (folder / name).read_bytes(), (folder, name)
        print(
            name,
            len(reference),
            hashlib.sha256(reference).hexdigest(),
            sep="\t",
            file=out,
        )
