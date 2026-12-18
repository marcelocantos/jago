#!/bin/bash
# usage: cdiff.sh [-j] [PROBEFILE] [ROOT]
#   JVM (C.java) against Go (rt/java TestCompareProbe) on natural-order
#   probes (default file: the one cmp-gen.py writes); -j prints the JVM only.
j=0; if [ "$1" = "-j" ]; then j=1; shift; fi
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
if [ -n "$1" ]; then f=$(python3 -c "import os,sys;print(os.path.abspath(sys.argv[1]))" "$1"); else f=$tmp/probes.txt; python3 "$here/cmp-gen.py" > "$f"; fi
root=${2:-$(cd "$here/../.." && pwd)}
java -XX:-OmitStackTraceInFastThrow "$here/C.java" "$f" > "$tmp/jvm.out" || exit 1
if [ $j = 1 ]; then cat "$tmp/jvm.out"; rm -rf "$tmp"; exit 0; fi
(cd "$root/rt/java" && CMPPROBE="$f" CMPPROBE_OUT="$tmp/go.out" GOWORK=off go test -count=1 -run TestCompareProbe . >/dev/null) || { echo "go probe failed"; exit 1; }
python3 - "$f" "$tmp/jvm.out" "$tmp/go.out" <<'PY'
import sys, collections
probes=[l for l in open(sys.argv[1]).read().split('\n') if l.strip()]
jv=open(sys.argv[2],errors='replace').read().split('\n'); go=open(sys.argv[3],errors='replace').read().split('\n')
bad=0; by=collections.Counter()
for i,p in enumerate(probes):
    if jv[i]!=go[i]:
        bad+=1; by[p.split()[0]]+=1
        if bad<=int(__import__('os').environ.get('SHOW','12')): print(f"== #{i+1} {p}\n  jvm: {jv[i]}\n  go:  {go[i]}")
print(dict(by))
print(f"{bad} of {len(probes)} probes differ" if bad else f"same: {len(probes)} probes")
PY
rm -rf "$tmp"
