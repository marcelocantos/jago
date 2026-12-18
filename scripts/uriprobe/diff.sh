#!/bin/bash
# usage: diff.sh PROBEFILE [ROOT]
# PROBEFILE has lines "op<TAB>uri[<TAB>second]" (ops p, r, c, rr; \UXXXX stands
# for a UTF-16 unit). Runs them on the JVM (U.java, JDK 21) and on this
# runtime's java.net.URI (ROOT, default this checkout) and prints the probes
# where the two differ. With only -j: the JVM's output alone, to read.
set -e
here=$(cd "$(dirname "$0")" && pwd)
jvmonly=0
if [ "$1" = "-j" ]; then jvmonly=1; shift; fi
root=${2:-$(cd "$here/../.." && pwd)}
f=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
jh=${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}
tmp=$(mktemp -d)
"$jh/bin/java" -XX:-OmitStackTraceInFastThrow "$here/U.java" < "$f" > "$tmp/jvm.txt"
if [ $jvmonly = 1 ]; then cat "$tmp/jvm.txt"; exit 0; fi
(cd "$root/rt/java" && GOWORK=off URIPROBE="$f" URIPROBE_OUT="$tmp/go.txt" go test -count=1 -run TestURIProbe . > /dev/null)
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
            if x!=y: print("  jvm:",x[:400]); print("  go: ",y[:400])
print(f"{bad} of {len(j)} probes differ")
PY
fi
