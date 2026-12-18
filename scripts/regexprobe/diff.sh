#!/bin/bash
# usage: diff.sh PROBEFILE [ROOT]
# PROBEFILE has lines "flags<TAB>regex<TAB>input" (\UXXXX stands for a UTF-16
# unit). Runs them on the JVM (P.java, JDK 21) and on this runtime's regex
# engine (ROOT, default this checkout) and prints the lines where the two
# differ. No arguments but a file: the JVM's output alone, to read.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=${2:-$(cd "$here/../.." && pwd)}
f=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
jh=${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}
tmp=$(mktemp -d)
"$jh/bin/java" "$here/P.java" < "$f" > "$tmp/jvm.txt"
(cd "$root/rt/java" && GOWORK=off RXPROBE="$f" RXPROBE_OUT="$tmp/go.txt" go test -count=1 -run TestRegexProbe . > /dev/null)
if diff "$tmp/jvm.txt" "$tmp/go.txt" > "$tmp/d.txt"; then echo "same: $(grep -c '^==' "$tmp/jvm.txt") probes"; else
  python3 - "$tmp/jvm.txt" "$tmp/go.txt" <<'PY'
import sys
def blocks(p):
    out=[];cur=None
    for l in open(p,encoding='utf-8'):
        l=l.rstrip('\n')
        if l.startswith('== '): cur=[l]; out.append(cur)
        elif cur is not None: cur.append(l)
    return out
j,g=blocks(sys.argv[1]),blocks(sys.argv[2])
bad=0
for a,b in zip(j,g):
    if a!=b:
        bad+=1
        print(a[0])
        for x,y in zip(a[1:],b[1:]):
            if x!=y: print("  jvm:",x[:300]); print("  go: ",y[:300])
print(f"{bad} of {len(j)} probes differ")
PY
fi
