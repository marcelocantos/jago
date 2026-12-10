#!/usr/bin/env python3
"""Sample compiler-generated methods and show javap flags plus the source declaration."""

import collections
import pathlib
import subprocess
import sys

WANT = [
    "lambda",
    "accessor",
    "bridge",
    "enum-values",
    "enum-valueOf",
    "enum-$values",
    "record-accessor",
    "record-canonical-ctor",
    "record-equals",
    "record-hashCode",
    "record-toString",
    "clinit",
    "synthetic-other",
    "other",
]


def main():
    tsv, classpath, javap_bin, src_root, out_path = sys.argv[1:6]
    rows = []
    for line in pathlib.Path(tsv).read_text().splitlines()[1:]:
        cls, name, desc, access, category, source, has_code = line.split("\t")
        rows.append((cls, name, desc, access, category, source, has_code))
    by = collections.defaultdict(list)
    for row in rows:
        by[row[4]].append(row)
    chosen = []
    for cat in WANT:
        for row in by.get(cat, [])[:2]:
            chosen.append(row)
        if len(chosen) >= 20:
            break
    if len(chosen) < 20:
        seen = set(chosen)
        for row in rows:
            if row in seen:
                continue
            chosen.append(row)
            if len(chosen) >= 20:
                break
    lines = [f"categories={' '.join(f'{k}:{len(v)}' for k, v in sorted(by.items()))}", f"chosen={len(chosen)}"]
    for cls, name, desc, access, category, source, has_code in chosen[:20]:
        dotted = cls.replace("/", ".")
        proc = subprocess.run(
            [javap_bin, "-p", "-v", "-classpath", classpath, dotted],
            text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
        )
        flags = "javap-failed"
        if proc.returncode == 0:
            # Find the method block whose descriptor matches.
            blob = proc.stdout
            needle = f"descriptor: {desc}"
            idx = blob.find(needle)
            window = blob[max(0, idx - 400):idx + 80] if idx >= 0 else ""
            flagbits = []
            for bit in ("ACC_SYNTHETIC", "ACC_BRIDGE", "ACC_STATIC", "ACC_PUBLIC", "ACC_PRIVATE", "ACC_VARARGS"):
                if bit in window:
                    flagbits.append(bit)
            flags = ",".join(flagbits) if flagbits else ("descriptor-found" if idx >= 0 else "descriptor-missing")
        src_note = "no-source-file"
        if source:
            path = pathlib.Path(src_root) / source
            if path.is_file():
                text = path.read_text(errors="replace")
                if name in ("<init>", "<clinit>", "values", "valueOf", "$values") or name.startswith("lambda$") or name.startswith("access$"):
                    src_note = "name-not-a-source-method"
                elif name in text:
                    src_note = "name-appears-in-source"
                else:
                    src_note = "name-absent-from-source"
                head = ""
                for line in text.splitlines():
                    if "record " in line or "enum " in line or "class " in line or "interface " in line:
                        head = line.strip()
                        break
                src_note += " decl=" + head[:160]
        lines.append(f"{cls} {name}{desc} model={access} category={category} code={has_code} javap={flags} source={src_note}")
    report = "\n".join(lines) + "\n"
    pathlib.Path(out_path).write_text(report)
    print(report)


if __name__ == "__main__":
    main()
