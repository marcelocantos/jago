"""Recompute the name sets from the two real recorder classpaths. Pass tree, line and joined classpath."""
import collections
import json
import os
import pathlib
import re
import subprocess
import sys
import zipfile
import yaml

tree, line, cp = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
folder = tree / "rt/jdbc/testdata/config"
expected = json.loads((folder / ("boot-" + line + ".json")).read_text())
audit = yaml.safe_load((folder / "audit.yaml").read_text())
names = collections.defaultdict(set)
prefixes = tuple("spring." + s + "." for s in ("jdbc", "datasource", "jpa", "dao", "sql.init", "transaction"))
for jar in set(cp.split(os.pathsep)):
    with zipfile.ZipFile(jar) as z:
        entry = "META-INF/spring-configuration-metadata.json"
        if entry in z.namelist():
            for prop in json.loads(z.read(entry)).get("properties", []):
                if prop["name"].startswith(prefixes):
                    names["spring"].add(prop["name"])
src = pathlib.Path(__file__).with_name("PropertyNames.java")
for row in subprocess.check_output(["java", "-cp", cp, str(src)], text=True).splitlines():
    group, key = row.split()
    names[group].add(key)
for group, keys in names.items():
    assert keys == {p["name"] for p in expected[group]}, group
    for key in sorted(keys):
        if group == "hikari":
            key = "spring.datasource.hikari." + re.sub(r"([A-Z])", r"-\1", key).lower()
        mapping = audit["pgjdbc" if group == "pgjdbc" else "spring"]
        matches = [mapping[key]] if key in mapping else []
        if group != "pgjdbc":
            matches.extend(v for k, v in audit["groups"].items() if key.startswith(k + "."))
        assert len(matches) == 1, (group, key, matches)
        entry = matches[0]
        assert line in entry.get("lines", [line])
        assert len({"honoured", "refused", "harmless", "map"} & entry.keys()) == 1, (key, entry)
    print(group, len(keys), "exact name set and one applicable classification")
