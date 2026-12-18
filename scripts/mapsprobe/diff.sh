#!/bin/bash
# usage: diff.sh SCRIPT [ROOT]
# Runs a probe script (see P.java) on the JVM and on this runtime's maps
# (ROOT, default this checkout) and prints the first lines where the two
# differ, each with the command that was running; "same: N lines" if none.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=${2:-$(cd "$here/../.." && pwd)}
f=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
tmp=$(mktemp -d)
"$here/run-jvm.sh" "$f" > "$tmp/jvm.txt"
(cd "$root/rt/java" && GOWORK=off MAPSPROBE="$f" MAPSPROBE_OUT="$tmp/go.txt" go test -count=1 -run TestMapsProbe . > "$tmp/test.log" 2>&1) || { cat "$tmp/test.log"; exit 1; }
python3 - "$tmp/jvm.txt" "$tmp/go.txt" "${SHOW:-3}" <<'PY'
import sys
j=open(sys.argv[1],encoding='utf-8').read().split('\n')
g=open(sys.argv[2],encoding='utf-8').read().split('\n')
show=int(sys.argv[3])
def cmds(lines):
    out=[];cur=None
    for l in lines:
        if l.startswith('> '): cur=[l,[]]; out.append(cur)
        elif cur: cur[1].append(l)
    return out
J,G=cmds(j),cmds(g)
bad=0
for a,b in zip(J,G):
    if a!=b:
        bad+=1
        if bad<=show:
            print(a[0])
            ja,gb=a[1],b[1]
            for k in range(max(len(ja),len(gb))):
                x=ja[k] if k<len(ja) else '<none>'; y=gb[k] if k<len(gb) else '<none>'
                if x!=y: print("  jvm:",x[:240]); print("  go: ",y[:240]); break
if len(J)!=len(G): print("command counts differ", len(J), len(G))
print("%d of %d commands differ"%(bad,len(J)) if bad else "same: %d commands"%len(J))
PY
