#!/bin/bash
# usage: diff.sh [-j] PROBEFILE [ROOT]
#   JVM (S.java) against Go (rt/java TestSortProbe) on a file of sort probes;
#   -j prints the JVM's output only. Prints the differing probes and a count.
j=0; if [ "$1" = "-j" ]; then j=1; shift; fi
f=$(python3 -c "import os,sys;print(os.path.abspath(sys.argv[1]))" "$1"); root=${2:-$(cd "$(dirname "$0")/../.." && pwd)}
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
java -XX:-OmitStackTraceInFastThrow -Xss64m "$here/S.java" "$f" > "$tmp/jvm.out" || exit 1
if [ $j = 1 ]; then cat "$tmp/jvm.out"; rm -rf "$tmp"; exit 0; fi
(cd "$root/rt/java" && SORTPROBE="$f" SORTPROBE_OUT="$tmp/go.out" GOWORK=off go test -count=1 -run TestSortProbe . >/dev/null) || { echo "go probe failed"; exit 1; }
python3 - "$f" "$tmp/jvm.out" "$tmp/go.out" <<'PY'
import sys
probes=[l for l in open(sys.argv[1]).read().split('\n') if l.strip()]
jv=open(sys.argv[2]).read().split('\n'); go=open(sys.argv[3]).read().split('\n')
bad=0
for i,p in enumerate(probes):
    if jv[i]!=go[i]:
        bad+=1
        if bad<=12: print(f"== #{i+1} {p[:120]}\n  jvm: {jv[i]}\n  go:  {go[i]}")
print(f"{bad} of {len(probes)} probes differ" if bad else f"same: {len(probes)} probes")
PY
rm -rf "$tmp"
