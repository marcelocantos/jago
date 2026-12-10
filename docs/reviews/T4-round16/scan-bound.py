"""14 and 15 binary choices, with the selected all-b package last in lexical resource order."""
from pathlib import Path
import sys
source=Path(sys.argv.pop(1)).read_text()
cases=[]
for size in (14,15):
    expr="p"+"".join("${key%02d}"%i for i in range(size))
    cases.append((f"bound-{size}",'@PropertySource("classpath:z.properties") @ComponentScan("'+expr+'")',"p"+"b"*size,False))
source=source[:source.index("cases=[")]+"cases="+repr(cases)+"\n"+source[source.index("for case, scan"):]
source=source.replace("        for n,data in loader.items()",'''        for filename,char in [("a","a"),("z","b")]:
            jar.writestr("BOOT-INF/classes/"+filename+".properties","".join(f"key{i:02}={char}\\n" for i in range(int(case.split("-")[1]))))
        for n,data in loader.items()''')
source=source.replace('"-Dreview.scan=pantry",','')
exec(compile(source,"bound-scan-archives","exec"))
