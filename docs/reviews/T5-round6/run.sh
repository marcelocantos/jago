#!/bin/bash
# Round 6 measurement of jago model on the reitti pilot. Writes only under scratch.
set -u
set -o pipefail

JAGO_JAVA_HOME=/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home
export JAGO_JAVA_HOME
export JAVA_HOME="$JAGO_JAVA_HOME"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off

REPO=/Users/marcelo/work/github.com/marcelocantos/jago
SCR=/Volumes/Storage/worktrees/jago-review-t5r6-main
JAGO=$SCR/bin/jago
CP=/Volumes/Storage/worktrees/jago-census/reitti/cp.txt
JAR=/Volumes/Storage/worktrees/jago-census/reitti/src/target/reitti-app.jar
SRC=/Volumes/Storage/worktrees/jago-census/reitti/src/src/main/java
TOOLS=$REPO/docs/reviews/T5-round6
OUT=$SCR/out
mkdir -p "$OUT"

echo "START $(date -Iseconds)"
echo "javac $($JAVA_HOME/bin/javac -version 2>&1)"
echo "REBUILD $(date -Iseconds)"
(cd "$REPO" && go build -o "$JAGO" ./cmd/jago)
"$JAGO" version 2>/dev/null || true
git -C "$REPO" rev-parse HEAD
git -C "$REPO" rev-parse HEAD:internal/model/model.go
git -C "$REPO" rev-parse HEAD:internal/frontend/frontend.go
git -C "$REPO" rev-parse HEAD:internal/classfile/code.go

run_model() {
  local n=$1
  local work=$SCR/run$n
  mkdir -p "$work"
  echo "MODEL $n start $(date -Iseconds)"
  set +e
  "$JAGO" model -work "$work" -classpath-file "$CP" "$JAR" "$SRC" \
    >"$work/report.json" 2>"$work/stderr.txt"
  local status=$?
  set -e
  echo "$status" >"$work/exit.txt"
  echo "MODEL $n exit $status $(date -Iseconds)"
  echo "--- report ---"
  cat "$work/report.json"
  echo "--- stderr (first 80 lines) ---"
  head -80 "$work/stderr.txt" || true
}

run_model 1
run_model 2

echo "BYTE COMPARE $(date -Iseconds)"
set +e
cmp -s "$SCR/run1/report.json" "$SCR/run2/report.json"
echo "report_cmp=$?"
cmp -s "$SCR/run1/stderr.txt" "$SCR/run2/stderr.txt"
echo "stderr_cmp=$?"
diff -rq "$SCR/run1/trees" "$SCR/run2/trees" >"$OUT/trees.diff"
echo "trees_diff_exit=$? lines=$(wc -l <"$OUT/trees.diff")"
set -e
# A second byte-for-byte pass over file contents, independent of diff's summary.
python3 - <<'PY'
import hashlib, pathlib, sys
roots = [pathlib.Path("/Volumes/Storage/worktrees/jago-review-t5r6-main/run1/trees"),
         pathlib.Path("/Volumes/Storage/worktrees/jago-review-t5r6-main/run2/trees")]
def digest(root):
    h = hashlib.sha256()
    files = sorted(p for p in root.rglob("*") if p.is_file())
    h.update(str(len(files)).encode())
    for p in files:
        rel = p.relative_to(root).as_posix()
        data = p.read_bytes()
        h.update(rel.encode())
        h.update(b"\0")
        h.update(str(len(data)).encode())
        h.update(b"\0")
        h.update(data)
    return len(files), h.hexdigest()
a, b = digest(roots[0]), digest(roots[1])
print(f"trees_run1 files={a[0]} sha256={a[1]}")
print(f"trees_run2 files={b[0]} sha256={b[1]}")
print("trees_sha_equal" if a == b else "trees_sha_differ")
PY

echo "RELEASE $(date -Iseconds)"
python3 - <<'PY'
from pathlib import Path
lines = Path("/Volumes/Storage/worktrees/jago-review-t5r6-main/run1/javac.args").read_text().splitlines()
# quoted one argument per line
args = [ln[1:-1] if len(ln) >= 2 and ln[0] == '"' and ln[-1] == '"' else ln for ln in lines]
rel = ""
if "--release" in args:
    rel = args[args.index("--release") + 1]
Path("/Volumes/Storage/worktrees/jago-review-t5r6-main/out/release.txt").write_text(rel + "\n")
print("chosen_release", rel or "(javac default)")
print("javac_arg_count", len(args))
PY
REL=$(cat "$OUT/release.txt")

echo "SCAN $(date -Iseconds)"
mkdir -p "$SCR/scan-classes" "$SCR/scan-bin"
"$JAVA_HOME/bin/javac" -encoding UTF-8 -d "$SCR/scan-bin" "$TOOLS/Scan.java"
find "$SRC" -name '*.java' | sort >"$SCR/sources.list"
echo "sources $(wc -l <"$SCR/sources.list")"
set +e
"$JAVA_HOME/bin/java" -Xmx8g -cp "$SCR/scan-bin" Scan \
  --cp-file "$CP" \
  --release "$REL" \
  --root "$SRC" \
  --classes "$SCR/scan-classes" \
  --sources "$SCR/sources.list" \
  --out "$SCR/scan.tsv" \
  >"$OUT/scan.stdout" 2>"$OUT/scan.stderr"
echo "scan_exit=$?"
set -e
cat "$OUT/scan.stderr"
wc -l "$SCR/scan.tsv"

echo "COMPARE $(date -Iseconds)"
python3 "$TOOLS/compare_files.py" "$SCR/scan.tsv" "$SCR/run1/trees" "$OUT"

echo "INSPECT $(date -Iseconds)"
cd "$REPO"
go run ./docs/reviews/T5-round6/inspect.go "$JAR" "$SCR/run1/trees" "$OUT/model"
echo "--- no source ---"
cat "$OUT/model/no-source.txt"
echo "--- diagnostics ---"
cat "$OUT/model/diagnostics.tsv"
echo "--- missing ---"
cat "$OUT/model/missing.txt"

echo "EXTRACT $(date -Iseconds)"
rm -rf "$SCR/appclasses"
mkdir -p "$SCR/appclasses"
unzip -q -o "$JAR" 'BOOT-INF/classes/*' -d "$SCR/appclasses"
# javap classpath: application classes, then the compile classpath.
CP_LINE=$(tr -d '\n' <"$CP")
JAVACP="$SCR/appclasses/BOOT-INF/classes:$CP_LINE"

echo "SAMPLE $(date -Iseconds)"
python3 "$TOOLS/sample_calls.py" "$SCR/run1/trees" "$OUT/samples.json" | tee "$OUT/samples.list"
python3 "$TOOLS/check_samples.py" "$OUT/samples.json" "$JAVACP" "$JAVA_HOME/bin/javap" "$OUT/samples-javap.txt" | tee "$OUT/samples-javap.printed"
python3 "$TOOLS/check_implicit.py" "$OUT/model/implicit.tsv" "$JAVACP" "$JAVA_HOME/bin/javap" "$SRC" "$OUT/implicit-javap.txt" | tee "$OUT/implicit-javap.printed"

echo "DONE $(date -Iseconds)"
