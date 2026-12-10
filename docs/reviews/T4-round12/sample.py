"""Print a reproducible member/status sample. Select reverse calls before consulting a report."""
import json
from pathlib import Path
import sys

rest, reitti = map(Path, sys.argv[1:])
print("service\tdirection\tstatus\ttarget\tcaller\tmethod\tline\tpc\tbytecode\tmodel coverage")
for work, group, status, count in ((rest, "seam", "pack", 40), (reitti, "jdk", "pack", 20), (reitti, "jdk", "open", 20)):
    unique = {}
    for entry in json.loads((work / "instructions.json").read_text()):
        kind, state, member = entry[:3]
        if (kind, state) == (group, status):
            unique.setdefault(member, entry)
    entries = sorted(unique.values(), key=lambda row: row[2])
    for i in range(count):
        _, _, member, cls, caller, line, pc, matches, op = entries[i * (len(entries)-1) // (count-1)]
        dynamic_note = ""
        if any(dynamic for _, _, dynamic in matches):
            assert member.startswith("org/springframework/jdbc/core/BeanPropertyRowMapper.newInstance(")
            # The verbose disassembly has the class constant immediately before each call.
            import re
            assembly = (work / "javap.txt").read_text()
            calls = re.findall(r"^[ \t]*\d+: invokestatic[^\n]+// Method org/springframework/jdbc/core/BeanPropertyRowMapper.newInstance:", assembly, re.M)
            literal_calls = re.findall(r"^[ \t]*\d+: ldc(?:_w)?[^\n]+// class (\S+)\n[ \t]*\d+: invokestatic[^\n]+// Method org/springframework/jdbc/core/BeanPropertyRowMapper.newInstance:", assembly, re.M)
            assert len(literal_calls) == len(calls) > 0
            dynamic_note = f" (argument 0 is an ldc class at all {len(calls)} calls)"
        assert bool(matches) == (status == "pack")
        coverage = ", ".join(f"{p} {key}" for p, key, _ in matches) or "no model entry"
        print("REST" if work == rest else "Reitti", group, status, member, cls, caller, line, pc, op, coverage + dynamic_note, sep="\t")
reverse = json.loads((reitti / "reverse.json").read_text())
rows = {r["member"]:r for r in json.loads((reitti / "reitti.json").read_text())["jdk_members"]}
keys = sorted(reverse)
for i in range(20):
    signature = keys[i * (len(keys)-1) // 19]
    cls, caller, line, pc, opcode = reverse[signature]
    assert any(s["class"] == cls and s["member"] == caller and s.get("pc",0) == pc for s in rows[signature]["sites"])
    print("Reitti", "javap to sweep", rows[signature]["status"], signature, cls, caller, line, pc, opcode, "site present", sep="\t")
