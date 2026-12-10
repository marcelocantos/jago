from pathlib import Path
from recompute import read_services
from write_sample import select

out = Path(__file__).parent
services = read_services(Path.cwd())
answers = (out / "write-judgements.txt").read_text().splitlines()
sample = [
    (w, s, o, weight) for w in (False, True) for s, o, weight in select(services, w)
]
common = set((out / "common.txt").read_text().splitlines())
with (out / "write-sample.tsv").open("w") as f:
    print(
        "service",
        "operation",
        "reported_write",
        "semantic_write",
        "stratum_weight",
        "own_closes",
        "reason",
        sep="\t",
        file=f,
    )
    for (w, s, o, weight), answer in zip(sample, answers, strict=True):
        label, reason = answer.split("\t")
        print(
            s,
            o["name"],
            w,
            label == "W",
            round(weight, 3),
            set(o["own_blockers"]) <= common,
            reason,
            sep="\t",
            file=f,
        )
