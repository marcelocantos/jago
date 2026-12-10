"""Change only scanner declarations and packaged resources in the round-13 JVM fixture."""
from pathlib import Path
import sys

source = Path(sys.argv.pop(1)).read_text()
start, stop = source.index("cases=["), source.index("for case, scan")
cases = [
    ("nested-default", '@ComponentScan("pan${review.outer:${review.tail:try}}")', "pantry", False),
    ("pattern", '@ComponentScan("shelf.pa?try")', "shelf.pantry", False),
    ("repeated", '@ComponentScan("unused") @ComponentScan("ignored,pantry")', "pantry", False),
    ("many-values", '@PropertySource("classpath:zz.properties") @ComponentScan("pan${review.tail}")', "pantry", False),
]
source = source[:start] + "cases=" + repr(cases) + "\n" + source[stop:]
marker = "        for n,data in loader.items()"
source = source.replace(marker, '''
        if case == "many-values":
            for i in range(64):
                jar.writestr(f"BOOT-INF/classes/profile-{i:02}.properties", f"review.tail=unused{i}\\n")
            jar.writestr("BOOT-INF/classes/zz.properties", "review.tail=try\\n")
''' + marker)
source = source.replace('"-Dreview.scan=pantry",', '')
exec(compile(source, "packaged-scan-cases", "exec"))
