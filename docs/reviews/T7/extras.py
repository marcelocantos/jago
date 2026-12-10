from collections import Counter
from itertools import accumulate
from pathlib import Path
import statistics
import yaml
from recompute import counts, model_index, read_services

root = Path.cwd()
data = read_services(root)
rows = [o for ops in data.values() for o in ops]
types = model_index(root)
out = Path(__file__).parent
common = set((out / "common.txt").read_text().splitlines())
bad = set((out / "absent-primitive-names.txt").read_text().splitlines())
tokens = {b for o in rows for b in o["blockers"]}
beans = set()
for p in (root / "packs/models").glob("*.yaml"):
    beans.update(
        b["type"].replace(".", "/")
        for b in yaml.safe_load(p.read_text()).get("beans", [])
    )
potential = set()
for b in tokens:
    if b.startswith("framework-type ") and b.split(" ", 1)[1] in beans:
        potential.add(b)
    if b.startswith("jvm-primitive "):
        owner, _, member = b[14:].removesuffix(" (method reference)").partition(".")
        t = types.get(owner, {})
        if t.get("all_members") or any(
            m.split("(", 1)[0] == member for m in t.get("members", {})
        ):
            potential.add(b)
print(
    "Generously granting declared bean factories and primitive name matches",
    len(potential),
    counts(rows, potential, "blockers"),
    counts(rows, common | potential, "blockers"),
    counts(rows, common | potential, "own_blockers"),
)
for b in sorted(potential):
    print(b)
for w in [None, True]:
    ops = [o for o in rows if w is None or o["write"]]
    full = sum(len(o["blockers"]) for o in ops)
    own = sum(len(o["own_blockers"]) for o in ops)
    print(
        "writes only" if w else "all",
        "full",
        full,
        "own",
        own,
        "cross only",
        full - own,
        "median full and own",
        statistics.median(len(o["blockers"]) for o in ops),
        statistics.median(len(o["own_blockers"]) for o in ops),
    )
r = Counter(b for o in rows for b in o["blockers"] if b not in bad)
print(
    "without absent names head",
    next(
        i
        for i, c in enumerate(accumulate(sorted(r.values(), reverse=True)), 1)
        if c * 2 >= r.total()
    ),
    "of",
    len(r),
)
print(
    "declared zero blockers across common for",
    [
        (s, o["name"])
        for s, ops in data.items()
        for o in ops
        if set(o["blockers"]) <= common
    ],
)

by_family = {}
for s in yaml.safe_load((root / "corpus/corpus.yaml").read_text())["services"]:
    if not s["held_out"]:
        by_family.setdefault(s["family"], set()).update(
            b for o in data[s["name"]] for b in o["blockers"]
        )
freq = Counter(b for tokens_in_family in by_family.values() for b in tokens_in_family)
family_common = {b for b, n in freq.items() if n * 3 >= len(by_family) and n >= 2}
print(
    "prevalence by",
    len(by_family),
    "distinct project families",
    len(family_common),
    counts(rows, family_common, "blockers"),
    counts(rows, family_common, "own_blockers"),
)
# Exhaust all service bundles. Rank only bundles that guarantee the requested
# number of writes in their selected services, then report collateral closures.
import itertools

writes_per_service = {s: sum(o["write"] for o in ops) for s, ops in data.items()}
position = {b: i for i, b in enumerate(sorted(tokens))}
masks = {
    s: sum(
        1 << position[b]
        for b in {b for o in ops if o["write"] for b in o["blockers"]} - common
    )
    for s, ops in data.items()
}
best = {}
for size in range(1, len(data) + 1):
    for names in itertools.combinations(data, size):
        n = sum(writes_per_service[s] for s in names)
        mask = 0
        for s in names:
            mask |= masks[s]
        for fraction in (2, 10):
            item = (mask.bit_count(), names, mask)
            if n * fraction >= sum(writes_per_service.values()) and (
                fraction not in best or item < best[fraction]
            ):
                best[fraction] = item
for fraction, (extra, names, mask) in sorted(best.items(), reverse=True):
    support = common | {b for b, i in position.items() if mask & (1 << i)}
    print(
        "minimum extra for whole-service guarantee 1/" + str(fraction),
        extra,
        names,
        "writes closed",
        counts(rows, support, "blockers")[1],
    )
