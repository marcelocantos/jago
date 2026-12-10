"""Usage: python census.py CHECKOUT CLASSPATH SCRATCH (requires PyYAML and JDK 21)."""
import collections
import pathlib
import subprocess
import sys
import yaml

root, cp, scratch = pathlib.Path(sys.argv[1]), sys.argv[2], pathlib.Path(sys.argv[3])
types = {}
for pack in ["spring-jdbc", "spring-tx"]:
    spec = yaml.safe_load((root / "packs/models" / (pack + ".yaml")).read_text())["types"]
    print(pack, len(spec), "types,", sum(len(t.get("members", {})) for t in spec.values()), "literal member keys")
    assert not types.keys() & spec.keys()
    types.update(spec)
owners = scratch / "owners.txt"
owners.write_text("\n".join(sorted(types)))
source = pathlib.Path(__file__).with_name("PublicMembers.java")
rows = subprocess.check_output(["java", "-cp", cp, str(source), str(owners)], text=True)
counts = collections.Counter()
for row in rows.splitlines():
    owner, desc = row.split("\t")
    members = types[owner].get("members", {})
    name = desc.split("(")[0].split(":")[0]
    if desc in members or name in members:
        kind = "listed"
    elif types[owner].get("all_members"):
        kind = "all_members"
    else:
        kind = "unlisted"
    counts[kind] += 1
print(dict(counts), "total", sum(counts.values()))
