"""Join MemberSites.java's TSV with the JSON written by jago sweep."""
import collections
import json
import pathlib
import sys

sites = {}
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    cls, wrapper, owner, sig = line.split("\t")
    sites[cls, wrapper] = owner + "." + sig.replace(":", "")
report = json.loads(pathlib.Path(sys.argv[2]).read_text())
seen = {}
for member in report["seam_members"] + report["jdk_members"]:
    for site in member["sites"]:
        key = site["class"], site["member"]
        if key in sites:
            assert sites[key] == member["member"], (sites[key], member["member"])
            seen[key] = member["status"]
print(dict(collections.Counter(seen.values())), "without a named entry", len(sites.keys() - seen.keys()))
