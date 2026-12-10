# Independent check that every jvm-primitive blocker names a member
# that exists on the class the label names. Does not import jago.
# A label "jvm-primitive native method" names no member; it is reported
# apart from the member check.

import collections
import json
import os
import pathlib
import re
import subprocess
import zipfile

CENSUS = pathlib.Path("/Volumes/Storage/worktrees/jago-review-census-r2/docs/census/services")
CACHE = pathlib.Path("/Volumes/Storage/worktrees/jago-census")
OUT = pathlib.Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T7-round2/primitives.json")
JDK21 = "/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/bin/javap"
JDK25 = "/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home/bin/javap"

JARS = [
    CACHE / "spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar",
    CACHE / "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar",
    CACHE / "mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar",
    CACHE / "mall-portal/src/mall-portal/target/mall-portal-1.0-SNAPSHOT.jar",
    CACHE / "ruoyi/src/yudao-server/target/yudao-server.jar",
    CACHE / "nacos/cache/nacos-dist/nacos/target/nacos-server.jar",
    CACHE / "litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar",
    CACHE / "kkfileview/src/server/target/kkFileView-5.0.3.jar",
    CACHE / "eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar",
    CACHE / "reitti/src/target/reitti-app.jar",
    CACHE / "metersphere/src/backend/app/target/app-3.x.jar",
    CACHE / "shenyu/src/shenyu-admin/target/shenyu-admin.jar",
    CACHE / "wvp-gb28181-pro/src/target/wvp-pro-3.0.0-12100219.jar",
]


def parse_label(label):
    rest = label[len("jvm-primitive "):]
    note = None
    if " (on a subtype of " in rest:
        rest, note = rest.split(" (on a subtype of ", 1)
        note = note[:-1]
    if "." not in rest:
        return None, rest, note
    owner, member = rest.rsplit(".", 1)
    return owner, member, note


def javap(javap_bin, spec):
    try:
        r = subprocess.run(
            [javap_bin, "-p", "-private", spec],
            capture_output=True, text=True, timeout=30,
        )
    except (subprocess.TimeoutExpired, OSError) as e:
        return "", str(e)
    if r.returncode != 0:
        return "", (r.stderr or r.stdout or "").strip()[:400]
    return r.stdout, ""


def declared(text):
    names = set(re.findall(r"[\w$]+\s*\(", text))
    # re above is too loose; collect the identifier immediately before '('.
    names = set()
    for m in re.finditer(r"([A-Za-z0-9_$]+)\s*\(", text):
        names.add(m.group(1))
    clinit = "static {}" in text
    header = ""
    for line in text.splitlines():
        if line.startswith("public ") or line.startswith("class ") or line.startswith("interface ") or " class " in line or " interface " in line:
            if "extends " in line or "implements " in line or line.startswith("public class") or line.startswith("public interface") or line.startswith("class ") or line.startswith("interface "):
                header = line
                break
    return names, clinit, header


def supers_of(header):
    out = []
    if " extends " in header:
        rest = header.split(" extends ", 1)[1]
        rest = rest.split(" implements ", 1)[0]
        name = rest.strip().split()[0].strip("{")
        if name and name != "java.lang.Object":
            out.append(name)
    if " implements " in header:
        rest = header.split(" implements ", 1)[1]
        rest = rest.split("{", 1)[0]
        for part in rest.split(","):
            name = part.strip().split()[0]
            if name:
                out.append(name)
    return out


def class_to_spec(internal):
    return internal.replace("/", ".")


def has_member(names, clinit, member, simple):
    if member == "<clinit>":
        return clinit
    if member == "<init>":
        return simple in names
    return member in names


def main():
    labels = set()
    uses = collections.Counter()
    for p in CENSUS.glob("*.json"):
        data = json.loads(p.read_text())
        for op in data["operations"]:
            for b in op["blockers"]:
                if b.startswith("jvm-primitive "):
                    labels.add(b)
                    uses[b] += 1
    native = [b for b in labels if b == "jvm-primitive native method"]
    parsed = []
    unparsed = []
    for b in sorted(labels):
        if b == "jvm-primitive native method":
            continue
        owner, member, note = parse_label(b)
        if owner is None:
            unparsed.append(b)
            continue
        parsed.append((b, owner, member, note))

    # Locate library class files. Read each fat jar's nested jars once.
    needed = {owner for _, owner, _, _ in parsed if not owner.startswith(("java/", "javax/", "jdk/", "sun/"))}
    found = {}  # internal name -> bytes

    def take_class(name, data):
        if name.endswith(".class"):
            internal = name[:-6]
        else:
            return
        if internal in needed and internal not in found:
            found[internal] = data

    def walk_zip(z):
        for info in z.infolist():
            name = info.filename
            if name.endswith(".class") and not name.endswith("module-info.class"):
                internal = name
                if "BOOT-INF/classes/" in internal:
                    internal = internal.split("BOOT-INF/classes/", 1)[1]
                elif name.startswith("BOOT-INF/") or name.startswith("META-INF/versions/"):
                    continue
                internal = internal[:-6]
                if internal in needed and internal not in found:
                    found[internal] = z.read(info)
            elif name.endswith(".jar") and ("BOOT-INF/lib/" in name or name.count("/") <= 2):
                blob = z.read(info)
                try:
                    nz = zipfile.ZipFile(__import__("io").BytesIO(blob))
                except zipfile.BadZipFile:
                    continue
                walk_zip(nz)
                nz.close()

    for jar in JARS:
        if not jar.is_file():
            print("missing jar", jar)
            continue
        if not needed - set(found):
            break
        print("scan", jar.name, "still", len(needed - set(found)), flush=True)
        with zipfile.ZipFile(jar) as z:
            walk_zip(z)

    missing_class = sorted(needed - set(found))
    print("library classes needed", len(needed), "found", len(found), "missing", len(missing_class), flush=True)

    # javap cache: spec -> (names, clinit, header, err)
    cache = {}

    def inspect(spec, class_bytes=None):
        if spec in cache:
            return cache[spec]
        text, err = "", "no source"
        if class_bytes is not None:
            tmp = pathlib.Path("/tmp/t7-prim-class.class")
            tmp.write_bytes(class_bytes)
            text, err = javap(JDK21, str(tmp))
        else:
            text, err = javap(JDK21, spec)
            if err:
                text25, err25 = javap(JDK25, spec)
                if not err25:
                    text, err = text25, ""
        if err:
            cache[spec] = (set(), False, "", err)
        else:
            names, clinit, header = declared(text)
            cache[spec] = (names, clinit, header, "")
        return cache[spec]

    def member_exists(owner, member):
        spec = class_to_spec(owner)
        simple = spec.rsplit(".", 1)[-1]
        seen = set()
        # Walk the owner and its supers. Library bytes are used for the owner only;
        # supers are resolved by name through javap (JDK) or are a miss.
        blob = found.get(owner)
        cur_spec = spec
        cur_blob = blob
        for _ in range(8):
            if cur_spec in seen:
                break
            seen.add(cur_spec)
            names, clinit, header, err = inspect(cur_spec, cur_blob)
            if err and cur_blob is None:
                return False, err, False
            if has_member(names, clinit, member, cur_spec.rsplit(".", 1)[-1]):
                return True, "", cur_spec != spec
            supers = supers_of(header)
            if not supers:
                return False, err or "member absent", False
            # Prefer the superclass (first).
            cur_spec = supers[0]
            cur_blob = found.get(cur_spec.replace(".", "/"))
            # Also accept the member on a direct interface.
            for iface in supers[1:]:
                inames, iclinit, _, ierr = inspect(iface, found.get(iface.replace(".", "/")))
                if not ierr and has_member(inames, iclinit, member, iface.rsplit(".", 1)[-1]):
                    return True, "", True
        return False, "not found in super walk", False

    def is_supertype(owner, note):
        # note is an internal name. Walk supers of owner and see if note appears.
        want = class_to_spec(note)
        spec = class_to_spec(owner)
        seen = set()
        cur = spec
        blob = found.get(owner)
        for _ in range(12):
            if cur in seen:
                return False
            seen.add(cur)
            _, _, header, err = inspect(cur, blob if cur == spec else found.get(cur.replace(".", "/")))
            if err and not header:
                return False
            for s in supers_of(header):
                if s == want:
                    return True
            supers = supers_of(header)
            if not supers:
                return False
            cur = supers[0]
            blob = None
        return False

    absent = []
    bad_note = []
    note_unchecked = []
    inherited = 0
    ok = 0
    for i, (label, owner, member, note) in enumerate(parsed):
        exists, err, via_super = member_exists(owner, member)
        if exists:
            ok += 1
            if via_super:
                inherited += 1
        else:
            absent.append({"label": label, "owner": owner, "member": member, "error": err, "uses": uses[label]})
        if note:
            if owner.startswith(("java/", "javax/", "jdk/", "sun/")) or owner in found:
                if not is_supertype(owner, note):
                    bad_note.append({"label": label, "owner": owner, "note": note, "uses": uses[label]})
            else:
                note_unchecked.append(label)
        if (i + 1) % 100 == 0:
            print(f"checked {i+1}/{len(parsed)} absent {len(absent)}", flush=True)

    # The round-1 invented name must not remain.
    old = "jvm-primitive javax/naming/Referenceable.resetStat"
    report = {
        "distinct_jvm_primitive": len(labels),
        "native_method_label_uses": uses["jvm-primitive native method"],
        "unparsed": unparsed,
        "members_checked": len(parsed),
        "members_present": ok,
        "members_present_only_on_a_supertype": inherited,
        "members_absent": absent,
        "subtype_note_not_a_supertype": bad_note,
        "subtype_note_unchecked_because_class_missing": note_unchecked[:20],
        "library_classes_missing": missing_class,
        "old_referenceable_resetStat_label_present": old in labels,
    }
    OUT.write_text(json.dumps(report, indent=1) + "\n")
    print("WROTE", OUT)
    print("absent", len(absent), "bad_note", len(bad_note), "missing_class", len(missing_class))
    for row in absent[:30]:
        print(" ABSENT", row["label"], row["error"][:120])
    for row in bad_note[:20]:
        print(" NOTE", row["owner"], "not subtype of", row["note"])


if __name__ == "__main__":
    main()
