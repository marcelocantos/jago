#!/bin/sh
# Round 10 follow-up. Does not rebuild the seed tree. Writes under
# $1/followup. Jars here are scratch and are not committed.
set -eu
ROOT="${1:?scratch dir}"
J="$ROOT/jars"
C="$ROOT/classes"
OUT="$ROOT/followup"
rm -rf "$OUT"
mkdir -p "$OUT"
JAVA_HOME=$(/usr/libexec/java_home -v 21)
JAVA="$JAVA_HOME/bin/java"
JAVAC="$JAVA_HOME/bin/javac"
JAR="$JAVA_HOME/bin/jar"
JAGO=/Volumes/Storage/worktrees/jago-review-t4r10-hist/jago
SP=/Volumes/Storage/worktrees/jago-review-t4r10-sp
HIST=/Volumes/Storage/worktrees/jago-review-t4r10-hist/reports
export JAVA_HOME

note() { printf '\n## %s\n' "$1"; }

note "oddver isolated loader"
cat > "$OUT/Drive.java" << 'EOF'
public class Drive {
  public static void main(String[] args) throws Exception {
    var urls = new java.net.URL[] { new java.io.File(args[0]).toURI().toURL() };
    var cl = new java.net.URLClassLoader(urls, ClassLoader.getPlatformClassLoader());
    for (int i = 1; i < args.length; i++) {
      try {
        Class<?> k = Class.forName(args[i], true, cl);
        Object v = k.getMethod("hit").invoke(null);
        System.out.println(args[i] + " " + v + " loader=" + k.getClassLoader());
      } catch (Throwable t) {
        Throwable c = t;
        while (c.getCause() != null) c = c.getCause();
        System.out.println(args[i] + " ERR " + c.getClass().getName());
      }
    }
  }
}
EOF
"$JAVAC" -d "$OUT" "$OUT/Drive.java"
"$JAVA" -verbose:class -cp "$OUT" Drive "$J/oddver.jar" rev.r10.TooOld rev.r10.PadNine rev.r10.NotNum rev.r10.MrBody > "$OUT/oddver.txt" 2>&1 || true
grep -E 'TooOld|PadNine|NotNum|MrBody|versions' "$OUT/oddver.txt" || true

note "mr-cont attribute"
cat > "$OUT/Man.java" << 'EOF'
import java.util.jar.*;
public class Man {
  public static void main(String[] args) throws Exception {
    try (JarFile jf = new JarFile(args[0], false)) {
      var a = jf.getManifest().getMainAttributes();
      System.out.println("value=[" + a.getValue("Multi-Release") + "] mr=" + jf.isMultiRelease());
    } catch (Throwable t) {
      System.out.println(t.getClass().getName() + ": " + t.getMessage());
    }
  }
}
EOF
"$JAVAC" -d "$OUT" "$OUT/Man.java"
"$JAVA" -cp "$OUT" Man "$J/mr-cont.jar"

note "kind determinism"
for where in repo tmp scratch; do
  dir="$OUT/cwd-$where"
  mkdir -p "$dir"
  (cd "$dir" && "$JAGO" sweep -o "$OUT/kind-$where.json" "$J/kind.jar")
done
python3 - << PY
import hashlib, pathlib
out = pathlib.Path("$OUT")
hs = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(out.glob("kind-*.json"))}
print(hs)
print("IDENTICAL" if len(set(hs.values()))==1 else "DIFFER")
PY

note "rebuild boot jars with the jar tool"
rebuild() {
  name="$1"
  src="$J/$name"
  dest="$OUT/$name"
  work="$OUT/work-$name"
  rm -rf "$work"
  mkdir -p "$work"
  (cd "$work" && unzip -q "$src")
  mv "$work/META-INF/MANIFEST.MF" "$OUT/$name.mf"
  rm -rf "$work/META-INF"
  # Stored entries. Boot's loader reads a stored nested jar; the jar
  # tool writes directory entries the python zip writer left out.
  "$JAR" c0fm "$dest" "$OUT/$name.mf" -C "$work" .
}
for name in boot-idx.jar boot-noidx.jar boot-ncp.jar boot-ncp-outer.jar boot-dup.jar war.jar; do
  if [ -f "$J/$name" ]; then
    rebuild "$name"
    echo "-- java -jar $name"
    (cd "$OUT" && "$JAVA" -jar "$name") > "$OUT/run-$name.txt" 2>&1 || true
    # first and last non-empty lines
    python3 - << PY
from pathlib import Path
p = Path("$OUT/run-$name.txt")
lines = [ln for ln in p.read_text(errors="replace").splitlines() if ln.strip()]
print("exit-file lines", len(lines))
for ln in lines[:8]:
    print(ln)
if len(lines) > 8:
    print("...")
    for ln in lines[-4:]:
        print(ln)
PY
  fi
done

note "nested Class-Path beside the jar"
cp "$J/side.jar" "$OUT/side.jar" 2>/dev/null || true
if [ -f "$OUT/boot-ncp.jar" ]; then
  (cd "$OUT" && "$JAVA" -jar boot-ncp.jar) > "$OUT/ncp-beside.txt" 2>&1 || true
  echo "ncp-beside:"
  cat "$OUT/ncp-beside.txt" | head -20
fi

note "KeepByName"
mkdir -p "$OUT/byname"
(cd "$C/nat" && "$JAR" cf "$OUT/byname.jar" rev/r10/KeepByName.class rev/r10/lib/ByName.class)
"$JAGO" sweep -o "$OUT/byname.json" "$OUT/byname.jar"
python3 - << 'PY'
import json
rep=json.load(open("/Volumes/Storage/worktrees/jago-review-t4r10-run/followup/byname.json"))
print("summary", rep["summary"])
print("kept", rep.get("kept_library_classes"))
for p in rep["primitives"]:
    print({k:p.get(k) for k in ("class","member","line","primitive","status","value")})
PY
"$JAVA" -cp "$OUT/byname.jar" rev.r10.KeepByName > "$OUT/byname-run.txt" 2>&1 || true
grep -E 'byname|Unsatisfied|loadLibrary|Exception' "$OUT/byname-run.txt" | head -15

note "forms and petclinic carry-over"
python3 - << PY
import json
from pathlib import Path
forms=json.load(open("$HIST/forms.json"))
want = {
 "Forms.cast": False, "Forms.test": False, "Forms.multi": False,
 "ordered": False, "Forms.ref": False, "handler": False, "switched": False,
 "SuperCall": False, "PreviewUse": False,
}
for p in forms["primitives"]:
    blob=p.get("class","")+"."+(p.get("member") or "")
    for k in list(want):
        if k.split(".")[-1] in blob or k in blob:
            want[k]=True
for m in forms.get("seam_members") or []:
    if "Ordered" in (m.get("member") or ""):
        want["ordered"]=True
print("forms flags", want)
# StringUtils sites
n=0
for m in forms.get("seam_members") or []:
    if "StringUtils" in (m.get("member") or ""):
        n+=1
        print("StringUtils", m["member"], m["status"])
print("stringutils members", n)
pet=json.load(open("$HIST/pet.json"))
seam={t["type"] for t in pet["seam_types"]}
fw=Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T4/petclinic-jdeps-framework.txt")
jdk=Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T4/petclinic-jdeps-jdk.txt")
if fw.exists():
    names=[ln.strip().replace(".","/") for ln in fw.read_text().splitlines() if ln.strip()]
    missing=[n for n in names if n not in seam]
    print("framework list", len(names), "absent from seam", missing)
    extras=["jakarta/persistence/CascadeType","jakarta/persistence/FetchType","jakarta/persistence/GenerationType"]
    print("extras", {e: e in seam for e in extras})
if jdk.exists():
    jnames=[ln.strip().replace(".","/") for ln in jdk.read_text().splitlines() if ln.strip()]
    leaked=[n for n in jnames if n in seam]
    print("jdk list", len(jnames), "in seam", leaked)
text=open("$HIST/r1.json").read()
for s in ["ReflectiveLoads","ReviewCondition","unmodelled","FrameworkUses"]:
    print("r1", s, s in text)
PY

note "clean data files"
# Strip the copyright header the JVM's parsers reject, into scratch jars only.
python3 - << PY
import zipfile
from pathlib import Path
J=Path("$J")
OUT=Path("$OUT")
def strip(name):
    raw=(Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T4-round10/src/res")/name).read_bytes()
    # drop leading // lines
    lines=raw.splitlines(True)
    while lines and lines[0].startswith(b"//"):
        lines.pop(0)
    if lines and lines[0].strip()==b"":
        lines.pop(0)
    return b"".join(lines)
def rebuild(src, replacements):
    dest=OUT/src
    with zipfile.ZipFile(J/src) as zin, zipfile.ZipFile(dest,"w") as zout:
        for info in zin.infolist():
            data=zin.read(info)
            if info.filename in replacements:
                data=replacements[info.filename]
            zout.writestr(info.filename, data)
    print("rebuilt", src, list(replacements))
rebuild("log-app.jar", {"logback.xml": strip("logback.xml")})
rebuild("xml-app.jar", {"beans.xml": strip("beans.xml")})
rebuild("prop-app.jar", {"application.properties": strip("application.properties")})
print("logback head", strip("logback.xml")[:80])
print("beans head", strip("beans.xml")[:80])
print("prop head", strip("application.properties")[:80])
PY

# classpaths from the original witness are reconstructed from the jars we have
LOGS=$(find "$SP" -name 'logback-classic-*.jar' -o -name 'logback-core-*.jar' -o -name 'slf4j-api-*.jar' | tr '\n' ':')
echo "log cp $LOGS"
"$JAVA" -cp "$OUT/log-app.jar:$J/log-hid.jar:${LOGS%:}" rev.r10.LogMain > "$OUT/log-run.txt" 2>&1 || true
grep -E 'LOG-INIT|log-main|ERROR|Exception|Appender' "$OUT/log-run.txt" | head -20

JCL=$(find "$SP" /Volumes/Storage/worktrees/jago-petclinic -name 'spring-jcl-*.jar' 2>/dev/null | head -1 || true)
echo "jcl=$JCL"
if [ -n "$JCL" ]; then
  CORE=$(find "$SP" -name 'spring-core-*.jar' | head -1)
  BEANS=$(find "$SP" -name 'spring-beans-*.jar' | head -1)
  CTX=$(find "$SP" -name 'spring-context-*.jar' | head -1)
  EXPR=$(find "$SP" -name 'spring-expression-*.jar' | head -1)
  AOP=$(find "$SP" -name 'spring-aop-*.jar' | head -1)
  "$JAVA" -cp "$OUT/xml-app.jar:$J/xml-hid.jar:$JCL:$CORE:$BEANS:$CTX:$EXPR:$AOP" rev.r10.XmlMain > "$OUT/xml-run.txt" 2>&1 || true
  grep -E 'XML-INIT|xml-|Exception|Error|hid' "$OUT/xml-run.txt" | head -20
fi

echo FOLLOWUP DONE
