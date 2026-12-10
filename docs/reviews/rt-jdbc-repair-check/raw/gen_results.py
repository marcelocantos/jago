"""Builds the case tables for results.md from the raw outputs in this directory."""
import json, collections, sys, re
LINES = ["3.5", "4.2"]
def events(fn):
    for i, line in enumerate(open(fn), 1):
        yield i, json.loads(line)
def txtline(fn, needle):
    for i, l in enumerate(open(fn), 1):
        if needle in l: return i
def tests(fn, txt):
    res = {}
    for i, e in events(fn):
        if e.get("Action") in ("pass", "fail", "skip") and "Test" in e:
            res[e["Test"]] = (e["Action"], i)
    out = collections.defaultdict(list)
    for i, e in events(fn):
        if e.get("Action") == "output" and "Test" in e: out[e["Test"]].append(e["Output"])
    return res, out
rows = []
print("## Step 1: stock suites (go test -json -count=1 ./rt/jdbc/... ./rt/tx/...)\n")
for l in LINES:
    fn = f"raw/step1-{l}.json"
    pk = collections.defaultdict(collections.Counter); fx = collections.Counter()
    for i, e in events(fn):
        a = e.get("Action")
        if a in ("pass", "fail", "skip"):
            p = e["Package"].split("jago/")[1]
            if "Test" in e:
                pk[p][a] += 1
                parts = e["Test"].split("/")
                if len(parts) == 2 and parts[0] in ("TestFixtures", "TestJPAFixtures"): fx[(p, parts[0], a)] += 1
            else: pk[p]["package-" + a] += 1
    print(f"### Boot line {l} (raw/step1-{l}.json, summary status raw/step1-{l}.status)\n")
    print("| package | passed tests | failed tests | skipped tests | package result |\n|---|---|---|---|---|")
    for p, c in sorted(pk.items()):
        pr = [k[8:] for k in c if k.startswith("package-")]
        print(f"| {p} | {c['pass']} | {c['fail']} | {c['skip']} | {', '.join(pr)} |")
    tot = collections.Counter()
    for c in pk.values(): tot.update({k: v for k, v in c.items() if not k.startswith("package-")})
    print(f"\nTotal test events: pass={tot['pass']} fail={tot['fail']} skip={tot['skip']}.\n")
    print("Fixture subtests (the subtest names carry no jdbc/, tx/ or txjpa/ prefix; the grouping is by parent test):\n")
    for (p, t, a), n in sorted(fx.items()): print(f"- {p} {t}/*: {a} = {n}")
    print()
print("## Steps 2 and 3 and 4: case table\n")
print("Evidence column: `file:line` is the line of the final pass/fail event in the go test -json file (steps 2, 3) or the line in the config trial TSV (step 4). The same events as plain text are in the .txt file beside each .json.\n")
print("| case | line | result | evidence |\n|---|---|---|---|")
def tcase(fn, test, label):
    res, out = tests(fn, None)
    a, i = res[test]
    r = "MATCH" if a == "pass" else "DIFFERS" if a == "fail" else "NOT RUN"
    print(f"| {label} | {{L}} | {r} | {fn}:{i} |")
    return r, out[test]
diffs = []
for l in LINES:
    f3 = f"raw/step3-round3-{l}.json"; f2 = f"raw/step2-matrix-{l}.json"
    res3, out3 = tests(f3, None); res2, out2 = tests(f2, None)
    def row(label, res, out, fn, test):
        a, i = res[test]
        r = "MATCH" if a == "pass" else "DIFFERS" if a == "fail" else "NOT RUN"
        print(f"| {label} | {l} | {r} | {fn}:{i} |")
        if r != "MATCH": diffs.append((label, l, fn, i, "".join(out[test])))
    for t in sorted(res3):
        if t == "TestRoundThree": continue
        row(t.replace("TestRoundThree/", ""), res3, out3, f3, t)
    for t in sorted(res2):
        if t == "TestFixtures": continue
        row(t.replace("TestFixtures/", "jdbc/"), res2, out2, f2, t)
    fn = f"raw/step4-config-{l}.tsv"
    raw = open(fn).read().split("\n")
    # records start at a line that begins with a case name and a tab
    names = [c.split("\t")[0] for c in []]
    recs = []
    for i, line in enumerate(raw, 1):
        if re.match(r"^[A-Za-z][A-Za-z0-9._-]*\t", line): recs.append((i, line))
    for i, line in sorted(recs, key=lambda x: x[1].split("\t")[0]):
        parts = line.split("\t")
        name = parts[0]; j = parts[1]; g = "\t".join(parts[2:])
        r = "MATCH" if j == g else "DIFFERS"
        print(f"| config trial {name} | {l} | {r} | {fn}:{i} |")
        if r == "DIFFERS":
            k = i
            while k < len(raw) and not (k > i and re.match(r"^[A-Za-z][A-Za-z0-9._-]*\t", raw[k])): k += 1
            diffs.append(("config trial " + name, l, fn, i, "\n".join(raw[i-1:k]).rstrip() + f"\n(lines {i}-{k} of {fn}; the first field is the Java value, the second the Go value)"))
print("\n## DIFFERS rows as printed\n")
for label, l, fn, i, text in diffs:
    print(f"### {label}, line {l} ({fn}:{i})\n\n```\n{text.rstrip()}\n```\n")
