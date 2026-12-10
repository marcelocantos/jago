"""Reuse round 13's isolated scan archives; Spring loads packaged values from @PropertySource."""
from pathlib import Path
import sys
source = Path(sys.argv.pop(1)).read_text()
start = source.index("cases=[")
end = source.index("for case, scan", start)
cases = [
    ("default", '@ComponentScan("${review.scan:pantry}")', "pantry", False),
    ("property", '@PropertySource("classpath:review.properties") @ComponentScan("${review.scan}")', "pantry", False),
    ("composite", '@ComponentScan("pan${review.tail:try}")', "pantry", False),
]
cases.append(("delimited", '@ComponentScan("unused,pantry")', "pantry", False))
if len(sys.argv) == 5:
    selected = sys.argv.pop()
    cases = [c for c in cases if c[0] == selected]
source = source[:start] + "cases=" + repr(cases) + "\n" + source[end:]
source = source.replace('for n,data in loader.items()', 'if case == "property": jar.writestr("BOOT-INF/classes/review.properties", b"review.scan=pantry\\n")\n        for n,data in loader.items()')
source = source.replace('"-Dreview.scan=pantry",', '')
# The oracle's classpath contains only the reviewed archive.
exec(compile(source, "round13-scans-with-packaged-values", "exec"))
