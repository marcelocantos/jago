#!/usr/bin/env python3
"""Compare probe CALL lines with javap -c -p invoke instructions.

Usage: javapcmp.py <probe-out> <javap-dir>

javap-dir contains one file per class, named with slashes replaced by
underscores, produced by `javap -c -p -private`. The comparison is the
sequence of invokespecial/virtual/static/interface calls. invokedynamic
is excluded on both sides. A difference is printed and the process
exits 1.
"""

import pathlib
import re
import sys

INVOKE = re.compile(r"// (?:Interface)?Method (.+)")
HEADER = re.compile(r"^(\s*)(?:[\w.$\[\]/]+ )?(<init>|<clinit>|[\w$]+)\(.*\);")
# javap method headers look like:
#   public r3.Locals(int);
#   r3.Locals$1InCtor(int, int);
#   static {};
#   java.lang.String toString();
DESC = re.compile(r"^\s+descriptor: (\S+)")
CALL = re.compile(r"^  CALL (\S+) (\S+) (\S+)$")
METH = re.compile(r"^METH (\S+) (\S+) (\S+) ")


def javap_methods(text: str) -> dict[tuple[str, str], list[tuple[str, str, str]]]:
    """Map (binary name with slashes, descriptor) to invoke triples.

    The class name is taken from the first compiled-from or class line.
    Inner classes are separate javap invocations, so one file is one class.
    """
    # Class declaration: "public class r3.Locals {" or "class r3.Locals$1 {"
    m = re.search(r"(?:^|\n)(?:[\w ]*?)(?:class|interface|enum|record) ([\w.$]+)", text)
    if not m:
        raise SystemExit(f"no class name in javap text:\n{text[:400]}")
    binary = m.group(1).replace(".", "/")
    lines = text.splitlines()
    out: dict[tuple[str, str], list[tuple[str, str, str]]] = {}
    i = 0
    while i < len(lines):
        line = lines[i]
        if not line.startswith("  ") or line.startswith("   "):
            i += 1
            continue
        # A method header is indented two spaces and ends with ';' or is 'static {};'
        if line.strip() == "static {};":
            name = "<clinit>"
        elif line.endswith(";") and "(" in line and not line.strip().startswith("descriptor"):
            # Strip modifiers and the return type / parameters.
            body = line.strip()[:-1]
            # drop throws
            body = body.split(" throws ")[0]
            if body.startswith("<"):
                # <T> T id(T);
                pass
            name = method_name(body)
            if name is None:
                i += 1
                continue
        else:
            i += 1
            continue
        desc = None
        calls: list[tuple[str, str, str]] = []
        i += 1
        while i < len(lines) and not (lines[i].startswith("  ") and not lines[i].startswith("   ")):
            dm = DESC.match(lines[i])
            if dm:
                desc = dm.group(1)
            im = INVOKE.search(lines[i])
            if im:
                parsed = parse_invoke(im.group(1).strip(), binary)
                if parsed:
                    calls.append(parsed)
            i += 1
        if desc is None:
            continue
        out[(binary, name, desc)] = calls
    return out


def parse_invoke(text: str, default_owner: str) -> tuple[str, str, str] | None:
    """Parse the operand comment of an invoke instruction.

    javap omits the owner when it is the class being disassembled, and it
    quotes an owner or a name that is not a plain identifier.
    """
    desc_at = text.rfind(":(")
    if desc_at < 0:
        return None
    left, desc = text[:desc_at], text[desc_at + 1 :]
    if left.startswith('"'):
        end = left.find('"', 1)
        if end < 0:
            return None
        quoted = left[1:end]
        rest = left[end + 1 :]
        if rest.startswith("."):
            return quoted, rest[1:].strip('"'), desc
        return default_owner, quoted, desc
    if '."' in left:
        owner, name = left.split('."', 1)
        return owner, name[:-1] if name.endswith('"') else name, desc
    if "." in left:
        owner, name = left.rsplit(".", 1)
        return owner, name.strip('"'), desc
    return default_owner, left.strip('"'), desc


def method_name(header: str) -> str | None:
    """Return the method name from a javap method header without its trailing semicolon."""
    if header == "static {}":
        return "<clinit>"
    # constructor: r3.Locals(int) or public r3.Locals(int)
    paren = header.find("(")
    if paren < 0:
        return None
    left = header[:paren].split()[-1]
    if left.endswith(">"):
        return None
    # qualified constructor name contains a dot and no return type
    simple = left.split(".")[-1]
    # If the token before '(' is a type (contains [] or is a known pattern
    # with a preceding name), the method name is the last identifier.
    # 'java.lang.String toString' -> last of the prefix is the method only
    # when there are two identifiers. Constructors are 'pkg.Class'.
    parts = left.split(".")
    # A constructor's left side is the class name (possibly qualified).
    # A method's left side ends with 'returnType name' or just 'name'
    # after modifiers were split off. Modifiers are already removed by split()[-1]
    # only taking the last whitespace token, which DROPS the return type
    # when it is a separate word: 'java.lang.String toString' -> last token
    # is 'toString' if we split on whitespace first.
    token = header[:paren].split()[-1]
    if "." in token:
        # constructor: r3.Locals or r3.Locals$1
        return "<init>"
    return token


def probe_calls(text: str) -> dict[tuple[str, str, str], list[tuple[str, str, str]]]:
    out: dict[tuple[str, str, str], list[tuple[str, str, str]]] = {}
    cur = None
    for line in text.splitlines():
        mm = METH.match(line)
        if mm:
            cur = (mm.group(1), mm.group(2), mm.group(3))
            out[cur] = []
            continue
        cm = CALL.match(line)
        if cm and cur is not None:
            out[cur].append((cm.group(1), cm.group(2), cm.group(3)))
    return out


def main() -> None:
    probe = pathlib.Path(sys.argv[1]).read_text()
    directory = pathlib.Path(sys.argv[2])
    got = probe_calls(probe)
    javap: dict[tuple[str, str, str], list[tuple[str, str, str]]] = {}
    for path in sorted(directory.glob("*.javap")):
        javap.update(javap_methods(path.read_text(errors="replace")))
    missing = []
    differ = []
    for key, calls in sorted(got.items()):
        if key not in javap:
            missing.append(key)
            continue
        if calls != javap[key]:
            differ.append((key, calls, javap[key]))
    extra = [k for k in javap if k not in got]
    print(f"probe_methods {len(got)} javap_methods {len(javap)} missing_in_javap {len(missing)} extra_in_javap {len(extra)} differ {len(differ)}")
    for key in missing:
        print(f"MISSING_JAVAP {key[0]} {key[1]} {key[2]}")
    for key in extra:
        print(f"EXTRA_JAVAP {key[0]} {key[1]} {key[2]}")
    for key, a, b in differ:
        print(f"DIFFER {key[0]} {key[1]} {key[2]}")
        print(f"  probe {a}")
        print(f"  javap {b}")
    if missing or extra or differ:
        sys.exit(1)


if __name__ == "__main__":
    main()
