#!/bin/bash
# usage: tdiff.sh [-j] PROBEFILE [ROOT]
#   JVM (T.java, which reads the tree by reflection) against Go (rt/java
#   TestTreeMapProbe) on a file of tree probes; -j prints the JVM's output only.
j=0; if [ "$1" = "-j" ]; then j=1; shift; fi
f=$(python3 -c "import os,sys;print(os.path.abspath(sys.argv[1]))" "$1"); root=${2:-$(cd "$(dirname "$0")/../.." && pwd)}
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
java --add-opens java.base/java.util=ALL-UNNAMED "$here/T.java" -f "$f" > "$tmp/jvm.out" || exit 1
if [ $j = 1 ]; then cat "$tmp/jvm.out"; rm -rf "$tmp"; exit 0; fi
(cd "$root/rt/java" && TREEPROBE="$f" TREEPROBE_OUT="$tmp/go.out" GOWORK=off go test -count=1 -run TestTreeMapProbe . >/dev/null) || { echo "go probe failed"; exit 1; }
python3 - "$f" "$tmp/jvm.out" "$tmp/go.out" <<'PY'
import sys
probes=[l for l in open(sys.argv[1]).read().split('\n') if l.strip()]
def recs(p):
    ls=open(p).read().split('\n'); r=[]
    for i in range(0,len(ls)-2,3): r.append(tuple(ls[i:i+3]))
    return r
jv=recs(sys.argv[2]); go=recs(sys.argv[3]); bad=0
for i,p in enumerate(probes):
    if jv[i]!=go[i]:
        bad+=1
        if bad<=6:
            print(f"== #{i+1} {p[:200]}")
            a=jv[i][0].split(); b=go[i][0].split()
            k=next((j for j in range(min(len(a),len(b))) if a[j]!=b[j]),None)
            print("  first differing op index:",k)
            for n,name in ((1,'shape'),(2,'held')):
                if jv[i][n]!=go[i][n]: print(f"  jvm {name}: {jv[i][n][:300]}\n  go  {name}: {go[i][n][:300]}")
print(f"{bad} of {len(probes)} probes differ" if bad else f"same: {len(probes)} probes")
PY
rm -rf "$tmp"
