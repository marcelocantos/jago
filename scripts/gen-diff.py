#!/usr/bin/env python3
"""Show where a generator family's Go run leaves the JVM's recorded trace.

The recipe for rewriting a JDK class against the JVM (🎯T36):
  1. probe the JVM per construct family, add generator operations for it;
  2. record traces from the JVM (go run ./internal/translate/record -gen FAMILY);
  3. write the code, then iterate on this script until no operation differs;
  4. hold out fresh seeds (traces recorded to a scratch directory, not
     committed) and run this script on them: they show what the committed
     seeds did not reach. Every operation that differs is listed, not only
     the first of each seed, so two implementations can be compared by count.

usage: gen-diff.py FAMILY[,FAMILY...]   (exactly the families named: "regex,regexb" runs both)
      gen-diff.py FAMILY [--root DIR] [--traces DIR] [--first] [--show N] [--prefix]
  --prefix      select every family FAMILY prefixes, as a regexp does (format runs formatb too)
  --root DIR    the jago checkout to test (default: this one)
  --traces DIR  read seeds and traces from DIR/FAMILY instead of
                internal/translate/testdata/gen/FAMILY (JAGO_GEN_TRACES)
  --first       only the first difference of each seed, with the trace
                around it (what the test itself reports)
  --show N      list the first N differing operations per seed (default 3)
Prints one line per seed: "seed S: K of N operations differ", then totals.
"""
import argparse, gzip, os, re, subprocess, sys

here = os.path.dirname(os.path.abspath(__file__))
ap = argparse.ArgumentParser()
ap.add_argument("family")  # one name, or several separated by commas
ap.add_argument("--root", default=os.path.dirname(here))
ap.add_argument("--traces")
ap.add_argument("--first", action="store_true")
ap.add_argument("--show", type=int, default=3)
ap.add_argument("--prefix", action="store_true")
a = ap.parse_args()

names = a.family.split(",")
sel = "|".join(re.escape(n) for n in names)
if not a.prefix:
    sel = "^(" + sel + ")$"
env = dict(os.environ, GOWORK="off", JAGO_GEN=sel, JAGO_GEN_TIMEOUT="60s")
if a.traces:
    env["JAGO_GEN_TRACES"] = a.traces
if not a.first:
    env["JAGO_GEN_ALL"] = "1"
out = subprocess.run(["go", "test", "-count=1", "-v", "./internal/translate", "-run", "TestGenerators"],
                     cwd=a.root, env=env, capture_output=True, text=True).stdout

if a.first:
    agree = re.findall(r"seed (\d+): (\d+) lines agree", out)
    print("agree:", [x[0] for x in agree])
    tdir = a.traces or os.path.join(a.root, "internal/translate/testdata/gen")
    for b in re.split(r"\n(?=\s+gen_test.go:\d+: seed )", out):
        m = re.search(r"seed (\d+): the trace leaves the JVM.s at line (\d+), in operation", b)
        if not m:
            continue
        seed, line = m.group(1), int(m.group(2))
        tr = gzip.open(os.path.join(tdir, names[0], f"trace-{seed}.txt.gz"), "rt", encoding="utf-8").read().split("\n")
        j = line - 1
        while j > 0 and not re.match(r"#\d+ ", tr[j]):
            j -= 1
        print(f"--- seed {seed} line {line}")
        for k in range(j, min(len(tr), line + 2)):
            if k - j > 14 and k < line - 4:
                continue
            print("   ", tr[k][:400])
        for tag in ("jvm", "go "):
            mm = re.search(tag + r": (.*)", b)
            print(" ", tag.upper(), (mm.group(1) if mm else "")[:500])
    sys.exit(0)

total = 0
seeds = 0
shown = {}
fam = names[0]
for line in out.split("\n"):
    m = re.search(r"=== RUN\s+TestGenerators/(\S+)", line)
    if m:
        fam = m.group(1)
        continue
    m = re.search(r"seed (\d+): (\d+) of (\d+) operations differ", line)
    if m:
        seeds += 1
        total += int(m.group(2))
        print(f"{fam} seed {m.group(1)}: {m.group(2)} of {m.group(3)} operations differ")
        continue
    m = re.search(r"seed (\d+): differs: (.*)", line)
    if m:
        n = shown.get(m.group(1), 0)
        if n < a.show:
            print("   ", m.group(2)[:600])
            # The regex families group operations under a pattern; the
            # operation belongs to the nearest one before it.
            tdir = a.traces or os.path.join(a.root, "internal/translate/testdata/gen")
            tp = os.path.join(tdir, fam, f"trace-{m.group(1)}.txt.gz")
            if fam.startswith("regex") and os.path.exists(tp):
                tr = gzip.open(tp, "rt", encoding="utf-8").read().split("\n")
                num = re.match(r"(#\d+) ", m.group(2)).group(1) + " "
                at = next((i for i, l in enumerate(tr) if l.startswith(num)), None)
                while at is not None and at > 0 and not re.match(r"#\d+ (compile|look-behind|property)", tr[at]):
                    at -= 1
                if at is not None:
                    print("      pattern:", tr[at][:700])
        shown[m.group(1)] = n + 1
        continue
if seeds == 0:
    print(out[-2000:])
else:
    print(f"total: {total} operations differ over {seeds} seeds")
