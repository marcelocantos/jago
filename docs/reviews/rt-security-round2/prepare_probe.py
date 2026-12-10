"""Prepare an overlay of the frozen probe test, leaving the translator untouched."""

import json
import sys
from pathlib import Path

repo, work = map(lambda p: Path(p).resolve(), sys.argv[1:])
source = repo / "rt/security/probe_test.go"
overlay = work / "probe_test.go"
text = source.read_text()
for old, new in [
    ('filepath.Join("testdata", "probe", "src")', 'os.Getenv("REVIEW_MODEL_SRC")'),
    ('for _, d := range res.Diagnostics {', '''for method, uses := range res.Uses {
        for _, member := range uses {
            owner, _, _ := strings.Cut(member, ".")
            if pm.Pack[owner] == "spring-security" { t.Logf("MEMBER %s %s", method, member) }
        }
    }
    for _, d := range res.Diagnostics {''')
]:
    if text.count(old) != 1:
        raise ValueError("the pinned probe source differs")
    text = text.replace(old, new)
work.mkdir(parents=True, exist_ok=True)
overlay.write_text(text)
(work / "overlay.json").write_text(json.dumps({"Replace": {str(source): str(overlay)}}))
