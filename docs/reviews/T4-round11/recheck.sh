#!/bin/bash
# Rebuild the round 1 to 9 jars from the pinned tree and sweep them with
# the review binary and with the parent commit. Jars stay in scratch.
set -euo pipefail
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off

BUILD=/Volumes/Storage/worktrees/jago-review-t4r11
ROOT="$(scratch-root)"
# DEST can be pinned. scratch-root flips between the Storage volume and
# the internal disk when its probe times out, and the jars from a run
# that hit the fallback must stay addressable.
DEST="${T4_HIST_DEST:-$ROOT/jago-review-t4r11-hist}"
PET=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
# Binaries live on the Storage worktree root. scratch-root falls back
# to the internal disk when its probe times out, and that tree has none.
PIN=/Volumes/Storage/worktrees
if [[ -x "$PIN/jago-review-t4r11-bin/jago" ]]; then
  JAGO="$PIN/jago-review-t4r11-bin/jago"
  PARENT="$PIN/jago-review-t4r11-old-bin/jago"
else
  JAGO="$ROOT/jago-review-t4r11-bin/jago"
  PARENT="$ROOT/jago-review-t4r11-old-bin/jago"
fi
REPO="$BUILD"
export DEST PET REPO

mkdir -p "$DEST/extract"
SP="$DEST/extract/BOOT-INF/lib"
export SP
if [[ ! -f "$SP/spring-core-7.1.0.jar" ]]; then
  (cd "$DEST/extract" && jar xf "$PET" \
    BOOT-INF/lib/spring-beans-7.1.0.jar \
    BOOT-INF/lib/spring-boot-autoconfigure-4.2.0.jar \
    BOOT-INF/lib/spring-context-7.1.0.jar \
    BOOT-INF/lib/spring-core-7.1.0.jar)
fi
CP="$SP/spring-beans-7.1.0.jar:$SP/spring-boot-autoconfigure-4.2.0.jar:$SP/spring-context-7.1.0.jar:$SP/spring-core-7.1.0.jar"
export CP

cd "$REPO"
if [[ "${SKIP_BUILD:-}" == "1" && -f "$DEST/hist/r1/review-seeds.jar" && -f "$DEST/r9/craft.jar" ]]; then
  echo "=== skip historical rebuild; jars already present ==="
else
  awk 'NR>=36 && NR<=354' "$REPO/docs/reviews/T4-round9/run.sh" > "$DEST/build-hist.sh"
  # The extracted lines call `go run` in the current directory. That
  # directory is the pinned tree, so the generators match the commit.
  bash "$DEST/build-hist.sh"
fi

OUT="$DEST/reports"
mkdir -p "$OUT/new" "$OUT/parent"
R="$DEST/r9"

sweep_one() {
  local bin="$1" dir="$2" name="$3"
  shift 3
  "$bin" sweep -o "$dir/$name.json" "$@"
  echo "swept $dir $name"
}

sweep_both() {
  local name="$1"
  shift
  sweep_one "$JAGO" "$OUT/new" "$name" "$@"
  sweep_one "$PARENT" "$OUT/parent" "$name" "$@"
}

sweep_both r1 "$DEST/hist/r1/review-seeds.jar"
sweep_both r2 "$DEST/hist/r2/round2.jar"
sweep_both r3 "$DEST/hist/r3/round3.jar"
sweep_both r4 "$DEST/hist/r4/round4.jar"
sweep_both r5 "$DEST/hist/r5/round5.jar"
sweep_both r5stub "$DEST/hist/r5/round5.jar" "$DEST/hist/r5/stub-charset.jar"
sweep_both r6 "$DEST/hist/r6/round6.jar"
sweep_both r6stub "$DEST/hist/r6/round6.jar" "$DEST/hist/r6/stubs.jar"
sweep_both r7 "$DEST/hist/r7/round7.jar"
sweep_both r7stub "$DEST/hist/r7/round7.jar" "$DEST/hist/r7/stubs.jar"
sweep_both r8 "$DEST/hist/r8/round8.jar"
sweep_both r8probe "$DEST/hist/r8/round8-probe.jar"
sweep_both craft "$R/craft.jar"
sweep_both forms "$R/forms.jar"
sweep_both mrboot "$R/mrboot.jar"
sweep_both appver "$R/appverboot.jar"
sweep_both dupidx "$R/dup-idx.jar"
sweep_both dupzip "$R/dup-zip.jar"
sweep_both nestmid "$R/nestmid.jar"
sweep_both nestplain "$R/nestplain.jar"
sweep_both outermr "$R/outermr.jar"
sweep_both launchmr "$R/launchmr.jar"
sweep_both same-danger "$DEST/craft/dup-danger-first.jar"
sweep_both same-benign "$DEST/craft/dup-benign-first.jar"

echo "=== lost rows (parent has them, review binary does not) ==="
for f in "$OUT/parent"/*.json; do
  name="$(basename "$f")"
  python3 /Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T4-round11/diffrows.py "$f" "$OUT/new/$name"
done

echo "=== named sites still present ==="
python3 - "$OUT/new" << 'PY'
import json, sys
from pathlib import Path
root = Path(sys.argv[1])
blob = "\n".join(p.read_text() for p in sorted(root.glob("*.json")))
needles = [
    "I18NImpl", "JARSoundbankReader", "StringUtils", "getOrder", "ReviewFace",
    "PreviewUse", "OldJsr", "LiveThrow", "WidePrefix", "Switches", "BigCode",
    "OldMajor", "PreviewCraft", "rev/r9/Payload", "VersionOnly", "rev/r9/Older",
    "rev/r9/AppVer", "rev/r9/Hidden", "rev/r9/Same", "BeanDefinitionRegistry",
    "ClassUtils", "notNull", "findField", "findMethod", "ApplicationContext",
]
for n in needles:
    print(("OK " if n in blob else "MISSING ") + n)
PY

echo "=== modelcheck ==="
(cd "$BUILD" && GOWORK=off go run -tags t4review ./docs/reviews/T4/modelcheck.go "$DEST/hist/r1/review-seeds.jar") > "$OUT/modelcheck-r1.txt"
(cd "$BUILD" && GOWORK=off go run -tags t4review ./docs/reviews/T4-round2/modelcheck.go "$DEST/hist/r2/round2.jar") > "$OUT/modelcheck-r2.txt"
echo "modelcheck r1:"; cat "$OUT/modelcheck-r1.txt"
echo "modelcheck r2:"; cat "$OUT/modelcheck-r2.txt"

echo "=== determinism ==="
det() {
  local name="$1"
  shift
  "$JAGO" sweep -o "$OUT/det-$name-repo.json" "$@"
  (cd /tmp && "$JAGO" sweep -o "$OUT/det-$name-tmp.json" "$@")
  (cd "$DEST" && "$JAGO" sweep -o "$OUT/det-$name-scratch.json" "$@")
  if cmp -s "$OUT/det-$name-repo.json" "$OUT/det-$name-tmp.json" && cmp -s "$OUT/det-$name-tmp.json" "$OUT/det-$name-scratch.json"; then
    echo "DET $name match"
  else
    echo "DET $name DIFFER"
  fi
}
det r1 "$DEST/hist/r1/review-seeds.jar"
det r4 "$DEST/hist/r4/round4.jar"
det r7 "$DEST/hist/r7/round7.jar"
det craft "$R/craft.jar"

echo "=== extra-jar order ==="
mkdir -p "$DEST/extra/a/META-INF" "$DEST/extra/b/META-INF"
printf '%s\n' 'org.springframework.context.ApplicationContextInitializer=com.example.extra.A' > "$DEST/extra/a/META-INF/spring.factories"
printf '%s\n' 'org.springframework.context.ApplicationContextInitializer=com.example.extra.B' > "$DEST/extra/b/META-INF/spring.factories"
jar cf "$DEST/extra-a.jar" -C "$DEST/extra/a" .
jar cf "$DEST/extra-b.jar" -C "$DEST/extra/b" .
"$JAGO" sweep -o "$OUT/r6-ab.json" "$DEST/hist/r6/round6.jar" "$DEST/extra-a.jar" "$DEST/extra-b.jar"
"$JAGO" sweep -o "$OUT/r6-ba.json" "$DEST/hist/r6/round6.jar" "$DEST/extra-b.jar" "$DEST/extra-a.jar"
if cmp -s "$OUT/r6-ab.json" "$OUT/r6-ba.json"; then echo "EXTRA order match"; else echo "EXTRA order DIFFER"; fi

echo "=== RECHECK DONE ==="
