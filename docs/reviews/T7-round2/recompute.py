# Independent recomputation of the J15 kill criterion from the
# per-service census files. Does not import jago and does not read
# report.json until the arithmetic is done.

import json
import math
import pathlib
import sys

ROOT = pathlib.Path("/Volumes/Storage/worktrees/jago-review-census-r2/docs/census")
SERVICES = ROOT / "services"
OUT = pathlib.Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T7-round2/criterion.json")

HELD = {"alf.io", "jeecg", "novel", "piggymetrics", "xxl-job"}
WRITE_VERBS = {"POST", "PUT", "PATCH", "DELETE"}


def main():
    files = sorted(SERVICES.glob("*.json"))
    names = [p.stem for p in files]
    held_hit = [n for n in names if n in HELD]
    services = [(p.stem, json.loads(p.read_text())) for p in files]
    n = len(services)
    threshold = max(2, math.ceil(n / 3))
    code_threshold = max(2, (n + 2) // 3)

    uses = {}
    by_service = {}
    ops = []
    for name, svc in services:
        seen = set()
        for op in svc["operations"]:
            ops.append((name, op))
            for b in op["blockers"]:
                uses[b] = uses.get(b, 0) + 1
                seen.add(b)
        for b in seen:
            by_service.setdefault(b, set()).add(name)

    common = {b for b, svcs in by_service.items() if len(svcs) >= threshold}

    def closes(blockers):
        return all(b in common for b in blockers)

    write_mismatches = []
    for name, op in ops:
        kind = op["kind"]
        if kind == "http":
            verb = op["name"].split(" ", 1)[0]
            expect = verb in WRITE_VERBS
        else:
            verb = kind
            expect = True
        if bool(op["write"]) != expect:
            write_mismatches.append({"service": name, "name": op["name"], "kind": kind, "write": op["write"], "expect": expect})

    full_ops = [(name, op) for name, op in ops if closes(op["blockers"])]
    full_writes = [(name, op) for name, op in full_ops if op["write"]]
    own_ops = [(name, op) for name, op in ops if closes(op["own_blockers"])]
    own_writes = [(name, op) for name, op in own_ops if op["write"]]
    today_ops = [(name, op) for name, op in ops if op["closes"]]
    today_writes = [(name, op) for name, op in today_ops if op["write"]]

    writes = sum(1 for _, op in ops if op["write"])

    # Prevalence order, matching the criterion's "most widely used":
    # services, then occurrences, then name. Position 1 is the most common.
    order = sorted(uses, key=lambda b: (-len(by_service[b]), -uses[b], b))
    position = {b: i + 1 for i, b in enumerate(order)}

    def worst(blockers):
        return max((position[b] for b in blockers), default=0)

    needs = [(worst(op["blockers"]), bool(op["write"])) for _, op in ops]

    def point(n):
        closing = sum(1 for w, wr in needs if w <= n)
        write_closing = sum(1 for w, wr in needs if w <= n and wr)
        return closing, write_closing

    half_ops = None
    half_writes = None
    for supported in range(0, len(order) + 1):
        c, w = point(supported)
        if half_ops is None and len(ops) and c * 2 >= len(ops):
            half_ops = supported
        if half_writes is None and writes and w * 2 >= writes:
            half_writes = supported
        if half_ops is not None and half_writes is not None:
            break
    # The common set must be exactly the prefix of this order.
    prefix = set(order[: len(common)])
    prefix_is_common = prefix == common

    total_uses = sum(uses.values())
    # Tie-break by name so the head size is defined. Also record whether
    # equal-use blockers straddle the half-way mark.
    ranked = sorted(uses.items(), key=lambda kv: (-kv[1], kv[0]))
    acc = 0
    head = 0
    for i, (b, c) in enumerate(ranked, 1):
        acc += c
        if acc * 2 >= total_uses:
            head = i
            break
    # blockers whose use count equals the one that crosses the half
    cross_uses = ranked[head - 1][1] if head else 0
    tied = [b for b, c in ranked if c == cross_uses]
    first_tie = next(i for i, (b, c) in enumerate(ranked, 1) if c == cross_uses)
    last_tie = first_tie + len(tied) - 1
    tie_straddles = first_tie < head <= last_tie and len(tied) > 1

    result = {
        "services": n,
        "service_names": names,
        "held_out_files": held_hit,
        "operations": len(ops),
        "writes": writes,
        "distinct_blockers": len(uses),
        "threshold_j15": threshold,
        "threshold_code": code_threshold,
        "common_blockers": len(common),
        "full_ops_closing": len(full_ops),
        "full_writes_closing": len(full_writes),
        "full_closing_names": [f"{s}: {op['name']}" for s, op in full_ops],
        "own_ops_closing": len(own_ops),
        "own_writes_closing": len(own_writes),
        "today_ops_closing": len(today_ops),
        "today_writes_closing": len(today_writes),
        "today_closing_names": [f"{s}: {op['name']}" for s, op in today_ops],
        "total_uses": total_uses,
        "head_size": head,
        "dense_head": bool(len(uses) and head * 10 <= len(uses)),
        "head_tie_straddles": tie_straddles,
        "head_tie_span": [first_tie, last_tie] if tie_straddles else None,
        "write_flag_mismatches": write_mismatches,
        "ladder_fails": writes > 0 and len(full_writes) * 10 < writes,
        "half_ops": half_ops,
        "half_writes": half_writes,
        "common_prefix_exact": prefix_is_common,
    }

    report = json.loads((ROOT / "report.json").read_text())
    v = report["verdict"]
    t = report["totals"]
    compare = {
        "services": (result["services"], t["services_measured"]),
        "operations": (result["operations"], t["operations"]),
        "writes": (result["writes"], t["write_operations"]),
        "distinct_blockers": (result["distinct_blockers"], t["distinct_blockers"]),
        "common": (result["common_blockers"], v["common_blockers"]),
        "full_ops": (result["full_ops_closing"], v["operations_closing_with_common_supported"]),
        "full_writes": (result["full_writes_closing"], v["write_operations_closing_with_common_supported"]),
        "own_ops": (result["own_ops_closing"], v["operations_closing_with_common_supported_own_call_tree_only"]),
        "own_writes": (result["own_writes_closing"], v["write_operations_closing_with_common_supported_own_call_tree_only"]),
        "today_ops": (result["today_ops_closing"], t["operations_closing"]),
        "today_writes": (result["today_writes_closing"], t["write_operations_closing"]),
        "head_size": (result["head_size"], v["blockers_covering_half_of_uses"]),
        "dense_head": (result["dense_head"], v["dense_head"]),
        "ladder_fails": (result["ladder_fails"], v["lane_ladder_fails_as_headline"]),
        "half_ops": (result["half_ops"], v["blockers_needed_for_half_of_operations"]),
        "half_writes": (result["half_writes"], v["blockers_needed_for_half_of_writes"]),
    }
    result["agrees_with_report_json"] = {k: a == b for k, (a, b) in compare.items()}
    result["report_json_values"] = {k: b for k, (a, b) in compare.items()}
    OUT.write_text(json.dumps(result, indent=2) + "\n")
    bad = [k for k, ok in result["agrees_with_report_json"].items() if not ok]
    print(json.dumps({k: result[k] for k in (
        "services", "operations", "writes", "distinct_blockers", "threshold_j15",
        "common_blockers", "full_ops_closing", "full_writes_closing",
        "full_closing_names", "own_ops_closing", "own_writes_closing",
        "today_ops_closing", "head_size", "dense_head", "head_tie_straddles",
        "ladder_fails", "half_ops", "half_writes", "common_prefix_exact",
        "write_flag_mismatches", "held_out_files",
    )}, indent=2))
    print("DISAGREE", bad or "none")


if __name__ == "__main__":
    main()
