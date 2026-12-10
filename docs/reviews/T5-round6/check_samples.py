#!/usr/bin/env python3
"""Check sampled call targets against javap -p -s and javap -c -v."""

import json
import pathlib
import re
import subprocess
import sys

DESC_RE = re.compile(r"descriptor:\s+(\S+)")


def split_desc(desc):
    if not desc.startswith("("):
        return None
    i = 1
    params = []
    while i < len(desc) and desc[i] != ")":
        start = i
        while desc[i] == "[":
            i += 1
        if desc[i] == "L":
            j = desc.find(";", i)
            i = j + 1
        else:
            i += 1
        params.append(desc[start:i])
    ret = desc[i + 1:]
    return params, ret


def javap(cache, classpath, javap_bin, classname, extra):
    key = (classname, tuple(extra))
    if key in cache:
        return cache[key]
    cmd = [javap_bin, *extra, "-classpath", classpath, classname]
    proc = subprocess.run(cmd, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    cache[key] = (proc.returncode, proc.stdout)
    return cache[key]


def methods(text):
    out = []
    header = None
    for line in text.splitlines():
        if line.startswith("  ") and not line.startswith("   ") and "(" in line and not line.strip().startswith("//"):
            header = line.strip()
        m = DESC_RE.search(line)
        if m and header:
            out.append((header, m.group(1)))
            header = None
    return out


def constructor_fits(source_desc, bytecode_desc):
    src = split_desc(source_desc)
    bc = split_desc(bytecode_desc)
    if not src or not bc or src[1] != "V" or bc[1] != "V":
        return False
    sp, bp = src[0], bc[0]
    if sp == bp:
        return True
    # Synthetic outer instance, enum name and ordinal, or captured locals.
    if len(bp) >= len(sp) and bp[len(bp) - len(sp):] == sp:
        return True
    if len(bp) >= len(sp) and bp[:len(sp)] == sp:
        return True
    return False


def main():
    samples_path, classpath, javap_bin, out_path = sys.argv[1:5]
    data = json.loads(pathlib.Path(samples_path).read_text())
    cache = {}
    lines = []
    fails = 0
    for i, c in enumerate(data["calls"], 1):
        owner = c["owner"].replace("/", ".")
        encl = c["encl"].replace("/", ".")
        code, text = javap(cache, classpath, javap_bin, owner, ["-p", "-s"])
        target = "javap-failed"
        detail = ""
        if code == 0:
            found = []
            for header, desc in methods(text):
                if c["name"] == "<init>":
                    if constructor_fits(c["desc"], desc):
                        found.append((header, desc, desc == c["desc"]))
                else:
                    if desc == c["desc"] and re.search(r"(^|\s|\.)" + re.escape(c["name"]) + r"\(", header):
                        found.append((header, desc, True))
            if not found:
                target = "MISSING"
            elif c["name"] == "<init>" and not any(exact for _, _, exact in found):
                target = "PASS-adapted"
                detail = found[0][1]
            else:
                target = "PASS"
        else:
            detail = text.strip().splitlines()[-1][:200] if text.strip() else "no output"
        def invoke_at(text, desc):
            needle = c["name"] + ":" + desc
            if c["name"] == "<init>":
                needle = '"<init>":' + desc
            start = 0
            owner = c["owner"]
            while True:
                i = text.find(needle, start)
                if i < 0:
                    return False
                window = text[max(0, i - 240):i + len(needle)]
                if owner in window or owner.replace("/", ".") in window:
                    return True
                start = i + 1

        scode, stext = javap(cache, classpath, javap_bin, encl, ["-c", "-p", "-v"])
        if scode != 0:
            site = "callsite-javap-failed"
        elif invoke_at(stext, c["desc"]):
            site = "invoke-found"
        else:
            site = "invoke-not-found"
            if c["name"] == "<init>" and code == 0:
                for _header, desc in methods(text):
                    if desc != c["desc"] and constructor_fits(c["desc"], desc) and invoke_at(stext, desc):
                        site = "invoke-found-adapted " + desc
                        break
        ok = target in ("PASS", "PASS-adapted") and site.startswith("invoke-found")
        if not ok:
            fails += 1
        lines.append(
            f"{i:02d} {c['file']}:{c['line']} {c['kind']} {c['owner']}.{c['name']}{c['desc']}"
            f" encl={c['encl']} tags={','.join(c['tags'])} target={target} site={site}"
            + (f" detail={detail}" if detail else "")
        )
    report = "\n".join(lines) + f"\n\nfails={fails} checked={len(data['calls'])}\n"
    pathlib.Path(out_path).write_text(report)
    print(report)


if __name__ == "__main__":
    main()
