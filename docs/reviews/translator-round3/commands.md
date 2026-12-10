# Reproduction and provenance

Run the commands below from the detached checkout at 36ac0e5514c8fe910ed9c55497e7f60688cb114d. REVIEW denotes this review directory in the main checkout. Intermediate artifacts go in the frozen tree's disposable .review directory. JDK 21 comes from macOS java_home -v 21 and JDK 25 from the JAGO_JAVA25_HOME specified in the review brief. GOWORK=off is exported for all Go commands.

```sh
export GOWORK=off
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
mkdir -p .review/tmp
env -u JAGO_JAVA25_HOME make translate-test
JAGO_JAVA25_HOME="$JDK25" make translate-test
env -u JAGO_JAVA25_HOME make translate-gen-check
make translate-diff
uv run --no-project "$REVIEW/fresh.py"
go build -tags jagoreview -o .review/harness ./docs/reviews/translator-round2/harness
sh "$REVIEW/cases.sh" "$REVIEW/held21" held21
sh "$REVIEW/cases.sh" "$REVIEW/removed" removed
sh "$REVIEW/cases.sh" "$REVIEW/hand" hand
sh "$REVIEW/cases.sh" "$PWD/.review/r2" r2
JAGO_JAVA25_HOME="$JDK25" uv run --no-project "$REVIEW/recent.py" "$REVIEW"
uv run --no-project "$REVIEW/independent.py" "$REVIEW"
uv run --no-project "$REVIEW/independent.py" "$REVIEW" stateful
ruby "$REVIEW/inventory.rb"
uv run --no-project "$REVIEW/sample.py" > .review/sample.tsv
uv run --no-project "$REVIEW/witnesses.py" "$REVIEW"
go build ./rt/... ./internal/...
go test -v -count=1 -run 'TestModelProbe|TestProbeTranslatesAndBuilds' ./rt/web/ ./packs/probes/springjdbc/ ./rt/security/...
```

The r2 input directory contains copies of the thirteen mismatch programs named in round two's corrected table and all 32 reviewer variations. The existing round-two harness uses the frozen frontend, model, translator and runtime, and compares two Translate invocations per program. The Java 25 driver runs the maker's test binary twice in an input-only mirror and compares the emitted module trees. The independent-generator drivers use the maker's unmodified TestGenerators replay entry point in an input-only mirror. They do not hand-edit emitted Go.

Job 1611 queued for a machine-wide pool and was cancelled before running. Job 1631 ran the two maker checks. Other cv jobs were 1613 (regeneration and replay), 1614 (build and caller probes), 1615 (held21), 1620 (old failures and variations), 1626 (six directed generators), 1627 (JDK 25), 1628 (removed), 1629 (hand-only), 1633 (seven long sequence generators) and 1635 (forty extra seeds per maker family).
