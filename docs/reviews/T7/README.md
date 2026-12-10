# Replaying the independent T7 review

Run from the main checkout at the third freeze or a descendant with the same corpus and report. The scripts use Python 3.12 or later with PyYAML, the prebuilt non-held-out checkouts and JDK 21. Reitti requires a JVM that reads class-file version 69 for the MVC probe. The review used Homebrew JDK 27 for that probe and the second primitive-name lookup. No command needs the sealed corpus.

## Frozen census and binary comparison

The input pins and artifact hashes are in [pins.txt](pins.txt) and [modules.json](modules.json). Check the pins and the presence of the recipe artifacts before using the cache. The census command can otherwise fetch or rebuild. WVP's jar glob had two matches on this machine. The frozen runner chose the lexicographically first one, recorded with its hash in the module inventory.

```sh
set -eu
repo="$PWD"
review="$repo/docs/reviews/T7"
wt="$(scratch-root)/jago-review-t7-frozen"
scratch="$(scratch-root)/jago-review-t7-disassembly"
work="$(scratch-root)/jago-census"
mkdir -p "$scratch"
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
export REVIEW_JAVA_25_PLUS=/opt/homebrew/opt/openjdk@27/bin/java
py() { uv run --no-project python "$@"; }
py "$review/pins.py" "$work"
git worktree add --detach --lock --reason 'review under scratch-root' "$wt" ae036377
(cd "$wt" && GOWORK=off go build -o bin/jago ./cmd/jago)
for round in 1 2; do
    (cd "$wt" && bin/jago census -corpus "$repo/corpus/corpus.yaml" -work "$work" -o "$wt/out$round" -j 3)
done
py "$review/compare_runs.py" "$wt/out1" "$wt/out2" "$review/reproduction.tsv"
```

## Denominators and blocker evidence

```sh
py "$review/disassemble.py" "$repo" "$work" "$scratch"
cp "$scratch/modules.json" "$review/modules.json"
py "$review/module_evidence.py" "$work" "$review"
py "$review/routes.py" "$scratch" "$review"
py "$review/callbacks.py" "$scratch" "$review"
py "$review/mvc.py" "$work" "$scratch"
py "$review/compare_mvc.py" "$scratch" "$review"
cp "$review/provenance.go" "$wt/provenance.go"
(cd "$wt" && GOWORK=off go build -o bin/review-sites provenance.go)
py "$review/provenance.py" "$wt/bin/review-sites" "$work" "$scratch"
py "$review/provenance.py" "$wt/bin/review-sites" "$work" "$scratch" --operations
"$wt/bin/review-sites" "$work/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar" "$work/spring-petclinic-rest/src" --type-only jakarta/servlet/http/HttpServletResponse 0 | jq '{operation:.operation.name,closes,blockers:[.blockers[]|{kind,name,where}]}' > "$review/type-only.json"
py "$review/verify_sample.py" "$scratch" "$review"
py "$review/ruoyi_paths.py" "$scratch" "$review"
py "$review/recompute.py" "$review" > "$review/stress.txt"
py "$review/write_sample.py" "$scratch" "$work" > "$scratch/writes.log"
py "$review/score_writes.py"
py "$review/primitive_names.py" > "$review/primitive-stress.txt"
py "$review/check_sites.py" "$scratch" "$review"
py "$review/site_summary.py" "$scratch" "$review"
py "$review/strict.py" "$scratch" "$review"
py "$review/filters.py" "$scratch" "$review"
py "$review/extras.py" > "$review/extra-stress.txt"
```

The Go helper exposes the frozen tool's proposed handler, method and blocker locations. The checkers derive their evidence from the original jars and the declared models. The full per-site checks and disassemblies are scratch output. [site-summary.tsv](site-summary.tsv) partitions every sampled blocker occurrence. [strict.tsv](strict.tsv) counts independently enumerated references. [route-filters.tsv](route-filters.tsv) adds request-matched filter roots for kkFileView. [write-judgements.txt](write-judgements.txt) contains the manual readings in the deterministic sample order.

The history and split checks read names and stats only.

```sh
git log --stat -- docs/census/services/
rg -il 'alf\.io|jeecg|novel|piggymetrics|xxl-job' docs/census
git worktree unlock "$wt"
git worktree remove --force "$wt"
rm -r "$scratch"
```
