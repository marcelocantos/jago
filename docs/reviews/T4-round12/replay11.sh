#!/bin/bash
# Rebuild the round-11 seeds and sweep them with the round-12 binary.
# Jars stay in scratch. This script does not modify PetClinic.
set -euo pipefail
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
ROOT="$(scratch-root)"
DEST="$ROOT/jago-review-t4r12-r11"
REPO="/Users/marcelo/work/github.com/marcelocantos/jago"
PET="/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
mkdir -p "$DEST"
# pack.py expects the Boot launcher classes in a directory tree.
if [[ ! -f "$ROOT/jago-review-t4r12-loader/org/springframework/boot/loader/launch/JarLauncher.class" ]]; then
  rm -rf "$ROOT/jago-review-t4r12-loader"
  mkdir -p "$ROOT/jago-review-t4r12-loader"
  unzip -qo "$PET" 'org/springframework/boot/loader/*' -d "$ROOT/jago-review-t4r12-loader"
fi
python3 - "$REPO/docs/reviews/T4-round11/pack.py" "$DEST/pack11.py" "$ROOT" << 'PY'
import pathlib, sys
src, dst, root = sys.argv[1:]
text = pathlib.Path(src).read_text()
text = text.replace("jago-review-t4r11-bin", "jago-review-t4r12-bin")
text = text.replace("jago-review-t4r11-old-bin", "jago-review-t4r12-parent-bin")
text = text.replace(
    'LOADER = PIN / "jago-review-t4r11-libs/loader"',
    'LOADER = PIN / "jago-review-t4r12-loader"',
)
# The JSON puts class and member on the primitive. "where" is absent.
text = text.replace('p.get("where") or {}', 'p.get("where") or p')
pathlib.Path(dst).write_text(text)
PY
python3 "$DEST/pack11.py" "$DEST/seeds"
python3 - "$DEST/seeds/reports" "$DEST/seeds/seven.txt" << 'PY'
import json, pathlib, sys
reports = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
app = json.loads((reports / "app.json").read_text())

def rows(rep, cls):
    hit = []
    for p in rep.get("primitives") or []:
        c = p.get("class") or (p.get("where") or {}).get("class")
        if c == cls and "forName" in (p.get("primitive") or ""):
            hit.append("%s line %s %s value=%s variant=%s" % (
                p.get("member"), p.get("line"), p.get("status"), p.get("value"), p.get("variant")))
    return hit

lines = []
for cls, value in [
    ("rev/r11/lib/AnnHid", "java.lang.Float"),
    ("rev/r11/lib/DepLf", "java.lang.Double"),
    ("rev/r11/lib/DepCrlf", "java.lang.Byte"),
    ("rev/r11/lib/DepImp", "java.lang.Character"),
    ("rev/r11/lib/DepSvc", "java.lang.Compiler"),
    ("rev/r11/lib/DepComp", "java.lang.InheritableThreadLocal"),
    ("rev/r11/lib/Hid", "java.lang.Integer"),
]:
    hit = [r for r in rows(app, cls) if value in r]
    lines.append(("OK " if hit else "MISS ") + cls + " " + value + " | " + ("; ".join(hit) or "absent"))
slash = [p for p in app.get("participants") or [] if "\\" in (p.get("class") or "") or p.get("class") in ("", " ")]
lines.append(("GONE " if not slash else "STILL ") + "backslash participant | " + str(slash[:3]))
text = "\n".join(lines) + "\n"
out.write_text(text)
print(text)
PY
echo "REPLAY11 DONE"
