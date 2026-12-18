#!/bin/bash
# usage: diff.sh PROBEFILE [ROOT]
# PROBEFILE has lines "format<TAB>arg<TAB>arg..." (arguments typed as in P.java;
# \UXXXX stands for a UTF-16 unit). Runs them through String.format on the JVM
# (P.java, JDK 21, UTC, English) and on this runtime (ROOT, default this checkout)
# and prints the probes where the two differ. TZ matches the recorded traces.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=${2:-$(cd "$here/../.." && pwd)}
f=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
jh=${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}
tmp=$(mktemp -d)
TZ=UTC "$jh/bin/java" -Duser.timezone=UTC -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 "$here/P.java" < "$f" > "$tmp/jvm.txt"
(cd "$root/rt/java" && GOWORK=off TZ=UTC FMTPROBE="$f" FMTPROBE_OUT="$tmp/go.txt" go test -count=1 -run TestFormatProbe . > /dev/null)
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
        if bad<=int(__import__('os').environ.get('SHOW','40')):
            print(a[0])
            for x,y in zip(a[1:],b[1:]):
                if x!=y: print("  jvm:",x[:300]); print("  go: ",y[:300])
print(f"{bad} of {len(j)} probes differ")
PY
fi
