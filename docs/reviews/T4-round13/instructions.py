"""Apply round 12's javap oracle, excluding the new declaration-only rows from bytecode-PC matching."""
from pathlib import Path
import sys

original=Path(sys.argv[1])/"docs/reviews/T4-round12/bytecode.py"
source=original.read_text()
marker='        for site in row["sites"]:\n'
assert source.count(marker)==1
source=source.replace(marker,marker+'            if not site.get("member") or ("line" not in site and "pc" not in site):\n                continue\n')
exec(compile(source,str(original),"exec"))
