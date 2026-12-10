"""Spring resource patterns and properties not used to design the change."""
import sys
from pathlib import Path

source = Path(sys.argv.pop(1)).read_text()
cases = [
    ("ant-zero", '@ComponentScan("shelf.**.pantry")', "shelf.pantry", False),
    ("ant-one", '@ComponentScan("shelf.**.pantry")', "shelf.middle.pantry", False),
    ("unicode", '@ComponentScan("épicerie")', "épicerie", False),
    ("nested-key", '@ComponentScan("${review.${which:scan}:pantry}")', "pantry", False),
    ("escaped-value", '@PropertySource("classpath:review.properties") @ComponentScan("${review.scan}")', "pantry", False),
]
start, end = source.index("cases=["), source.index("for case, scan")
source = source[:start] + "cases=" + repr(cases) + "\n" + source[end:]
source = source.replace("for n,data in loader.items()", 'if case == "escaped-value": jar.writestr("BOOT-INF/classes/review.properties",b"review.scan=pan\\\\u0074ry\\n")\n        for n,data in loader.items()')
source = source.replace('"-Dreview.scan=pantry",', '')
exec(compile(source, "additional-scan-archives", "exec"))
