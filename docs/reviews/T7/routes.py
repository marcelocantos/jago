"""Build a declaration inventory from JDK javap text, independently of jago."""

from collections import Counter, defaultdict
from functools import lru_cache
from pathlib import Path
import gzip
import json
import random
import re
import sys

from recompute import read_services

WEB = "org.springframework.web.bind.annotation."
VERBS = {v.title() + "Mapping": v for v in ["GET", "POST", "PUT", "PATCH", "DELETE"]}
METHOD = re.compile(r"^  (\S[^\n]*)\n    descriptor: (\S+)\n    flags: [^\n]*", re.M)
ANN = re.compile(
    r"^( *)RuntimeVisibleAnnotations:\n((?:(?:\1  [^\n]+|\1    [^\n]+)\n)+)", re.M
)
CALL = re.compile(
    r"^\s*\d+:\s+(invoke\w+|getfield|putfield|getstatic|putstatic|new|checkcast|instanceof|anewarray)\s+[^\n]*?// (?:InterfaceMethod |Method |Field |class )?([^\n]+)",
    re.M,
)


def annotations(text):
    out = []
    for m in ANN.finditer(text + "\n"):
        indent = len(m[1]) + 4
        starts = list(re.finditer(r"^ {" + str(indent) + r"}([\w.$]+)\(?$", m[2], re.M))
        for i, a in enumerate(starts):
            body = m[2][
                a.end() : starts[i + 1].start() if i + 1 < len(starts) else None
            ]
            attrs = dict(re.findall(r"^\s+(\w+)=(.*)$", body, re.M))
            out.append([a[1], attrs])
    return out


def parse(raw):
    name = raw.split(".class\n", 1)[0].rsplit("!/", 1)[-1].replace("/", ".")
    before, sep, after = raw.partition("\n{\n")
    if not sep:
        raise ValueError(name)
    body, _, tail = after.partition("\n}\n")
    header = before.split("  minor version:", 1)[0].splitlines()[-1]
    while re.search(r"<[^<>]*>", header):
        header = re.sub(r"<[^<>]*>", "", header)
    supers = re.split(r" (?:extends|implements) ", header)[1:]
    supers = [s.strip() for text in supers for s in text.split(",")]
    methods = {}
    starts = list(METHOD.finditer(body))
    for i, m in enumerate(starts):
        if not m[2].startswith("("):
            continue
        match = re.search(r"(\S+)\(", m[1])
        if not match:
            continue
        mn = match[1]
        if mn == name:
            mn = "<init>"
        details = body[m.end() : starts[i + 1].start() if i + 1 < len(starts) else None]
        methods[mn + m[2]] = [
            annotations(details),
            CALL.findall(details),
            m[0].split("flags:", 1)[1],
            re.findall(r"(?m)^\s*line (\d+): 0$", details)[:1],
        ]
    return name, dict(
        supers=supers, annotations=annotations(tail), methods=methods, header=header
    )


def inventory(folder):
    cache = folder / "parsed-v2.gz"
    if cache.exists():
        with gzip.open(cache, "rt") as f:
            return json.load(f)
    classes = {}
    with gzip.open(folder / "javap.gz", "rt", errors="replace") as f:
        lines = []
        for line in f:
            if line.startswith("Classfile ") and lines:
                name, c = parse("".join(lines))
                classes[name] = c
                lines = []
            lines.append(line)
        if lines:
            name, c = parse("".join(lines))
            classes[name] = c
    with gzip.open(cache, "wt", compresslevel=1) as f:
        json.dump(classes, f)
    return classes


def routes(classes):
    @lru_cache(None)
    def chain(c):
        return list(
            dict.fromkeys(
                [c]
                + [a for p in classes[c]["supers"] if p in classes for a in chain(p)]
            )
        )

    def expand(annotations, seen=frozenset()):
        for annotation, attrs in annotations:
            yield annotation, attrs
            if annotation in classes and annotation not in seen:
                for a, v in expand(
                    classes[annotation]["annotations"], seen | {annotation}
                ):
                    yield a, v | attrs

    def mapping(annotations):
        for a, attrs in expand(annotations):
            key = a.removeprefix(WEB)
            if key in VERBS or key == "RequestMapping":
                paths = re.findall(
                    r'"([^"]*)"', attrs.get("path", attrs.get("value", ""))
                ) or [""]
                verbs = (
                    [VERBS[key]]
                    if key in VERBS
                    else re.findall(r";\.(\w+)", attrs.get("method", ""))
                )
                return [p.replace(chr(92) * 2, chr(92)) for p in paths], verbs

    routes = defaultdict(list)
    notes = []
    callbacks = {
        "Scheduled": "scheduled",
        "KafkaListener": "kafka",
        "RabbitListener": "rabbit",
        "JmsListener": "jms",
    }
    extra = {
        "MessageMapping",
        "SubscribeMapping",
        "EventListener",
        "TransactionalEventListener",
        "Schedules",
        "OnMessage",
        "OnOpen",
        "OnClose",
        "OnError",
        "KafkaHandler",
        "RabbitHandler",
    }
    for c, cls in classes.items():
        if "interface " in cls["header"] or "abstract " in cls["header"]:
            continue
        parents = chain(c)
        cans = [a for p in parents for a in classes[p]["annotations"]]
        controller = any(
            a in {WEB + "RestController", "org.springframework.stereotype.Controller"}
            for a, _ in expand(cans)
        )
        cp, cv = mapping(cans) or ([""], [])
        methods = defaultdict(list)
        for p in parents:
            for sig, (anns, refs, flags, _) in classes[p]["methods"].items():
                if "ACC_BRIDGE" in flags or "ACC_SYNTHETIC" in flags:
                    continue
                methods[sig.split(")", 1)[0] + ")"].append((p, sig, anns))
        for entries in methods.values():
            p, sig, _ = entries[0]
            anns = [a for _, _, ann in entries for a in ann]
            if not anns:
                continue
            root = (c, p, sig)
            mapped = mapping(anns) if controller else None
            if mapped:
                paths, verbs = mapped
                for pre in cp:
                    for path in paths:
                        for verb in verbs or cv or ["*"]:
                            full = ("/" + pre.lstrip("/")).rstrip("/") + (
                                ("/" + path.lstrip("/")) if path else ""
                            )
                            routes[verb + " " + (full or "/")].append(root)
            for a, attrs in expand(anns):
                short = a.rsplit(".", 1)[-1]
                handler = c.replace(".", "/") + "." + sig.split("(")[0]
                if short in callbacks:
                    kind = callbacks[short]
                    dest = ",".join(
                        re.findall(
                            r'"([^"]*)"',
                            attrs.get(
                                "topics",
                                attrs.get("queues", attrs.get("destination", "")),
                            ),
                        )
                    )
                    key = (
                        f"{kind} {dest} {handler}"
                        if kind != "scheduled"
                        else f"scheduled {handler}"
                    )
                    routes[key].append(root)
                if short in extra:
                    notes.append([short, c, sig])
        for a, _ in expand(cans):
            if a.endswith(".ServerEndpoint"):
                notes.append(["ServerEndpoint", c, ""])
        for sig, (_, calls, _, _) in cls["methods"].items():
            if any(
                "RouterFunctions." in call or "RouterFunctions$Builder." in call
                for _, call in calls
            ):
                notes.append(["functional-router", c, sig])
    return routes, notes


def main():
    scratch, out = map(Path, sys.argv[1:])
    rows = read_services(Path.cwd())
    match_log = []
    summary = []
    findings = []
    for service, ops in rows.items():
        folder = scratch / service
        classes = inventory(folder)
        found, notes = routes(classes)
        (folder / "routes.json").write_text(json.dumps(found))
        expected = Counter(o["name"] for o in ops)
        scanned = Counter({n: len(h) for n, h in found.items()})
        missing = list((scanned - expected).elements())
        extra = list((expected - scanned).elements())
        findings.append([service, missing, extra, notes])

        def http(n):
            return n.split(" ")[0] in {
                "*",
                "GET",
                "POST",
                "PUT",
                "PATCH",
                "DELETE",
                "OPTIONS",
                "HEAD",
                "TRACE",
            }

        handlers = {
            (c, s) for n, roots in found.items() if http(n) for c, _, s in roots
        }
        summary.append(
            [
                service,
                len(handlers),
                sum(len(h) for n, h in found.items() if http(n)),
                sum(o["kind"] == "http" for o in ops),
                sum(len(h) for n, h in found.items() if not http(n)),
                sum(o["kind"] != "http" for o in ops),
                len(missing),
                len(extra),
                dict(Counter(n[0] for n in notes)),
            ]
        )
        rng = random.Random("T7-path-" + service)
        for i in sorted(rng.sample(range(len(ops)), 15)):
            name = ops[i]["name"]
            match_log.append([service, i, name, found.get(name, [])])

    def dump(path, rows):
        with path.open("w") as f:
            for row in rows:
                print(
                    *(
                        json.dumps(x, ensure_ascii=False)
                        if isinstance(x, (list, dict))
                        else x
                        for x in row
                    ),
                    sep="\t",
                    file=f,
                )

    dump(
        out / "routes.tsv",
        [
            [
                "service",
                "HTTP methods",
                "HTTP paths",
                "reported HTTP",
                "non-HTTP",
                "reported non-HTTP",
                "only independent",
                "only reported",
                "other callback candidates",
            ],
            *summary,
        ],
    )
    dump(scratch / "route-sample.tsv", match_log)
    (out / "route-differences.json").write_text(json.dumps(findings, indent=1) + "\n")


if __name__ == "__main__":
    main()
