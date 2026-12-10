# Reproduction and provenance

Run the commands below from the detached checkout at 36ac0e5514c8fe910ed9c55497e7f60688cb114d. REVIEW denotes this review directory in the main checkout. Intermediate artifacts go in the frozen tree's disposable .review directory. JDK 21 comes from macOS java_home -v 21 and JDK 25 from the JAGO_JAVA25_HOME specified in the review brief. GOWORK=off is exported for all Go commands.

```sh
export GOWORK=off
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export JAGO_JAVA_HOME="$JAVA_HOME"
JDK25=/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home
mkdir -p .review/tmp .review/r2
env -u JAGO_JAVA25_HOME make translate-test
JAGO_JAVA25_HOME="$JDK25" make translate-test
env -u JAGO_JAVA25_HOME make translate-gen-check
make translate-diff
uv run --no-project "$REVIEW/fresh.py"
go build -tags jagoreview -o .review/harness ./docs/reviews/translator-round2/harness
sh "$REVIEW/cases.sh" "$REVIEW/held21" held21
sh "$REVIEW/cases.sh" "$REVIEW/removed" removed
sh "$REVIEW/cases.sh" "$REVIEW/hand" hand
for case in r2_cc_chm r2_clinit_order r2_col_aslist_mut r2_col_failfast r2_col_listof_copyof r2_col_sublist_nest r2_erasure_varargs_heap r2_fmt_flags r2_fmt_formattable r2_fmt_index_bad r2_math_sin_cos r2_model_lang r2_time_pattern_opt; do
    cp -R "docs/reviews/translator-round2/cases/$case" .review/r2/
done
cp -R "$REVIEW/variations/." .review/r2/
sh "$REVIEW/cases.sh" "$PWD/.review/r2" r2
sh "$REVIEW/cases.sh" "$REVIEW/routes" routes
sh "$REVIEW/cases.sh" "$REVIEW/controls" controls
sh "$REVIEW/cases.sh" "$REVIEW/pollution" pollution
sh "$REVIEW/cases.sh" "$REVIEW/reductions" reductions
mkdir -p .review/prior-controls-input
for case in r2_case_special r2_cc_lock r2_erasure_polluted; do
    cp -R "docs/reviews/translator-round2/cases/$case" .review/prior-controls-input/
done
sh "$REVIEW/cases.sh" "$PWD/.review/prior-controls-input" prior-controls
JAGO_JAVA25_HOME="$JDK25" uv run --no-project "$REVIEW/recent.py" "$REVIEW"
uv run --no-project "$REVIEW/independent.py" "$REVIEW"
uv run --no-project "$REVIEW/independent.py" "$REVIEW" stateful
uv run --no-project "$REVIEW/independent.py" "$REVIEW" flow
uv run --no-project "$REVIEW/independent.py" "$REVIEW" more
for group in audit walk flow more; do
    uv run --no-project "$REVIEW/collect-generators.py" "$REVIEW" "$group"
done
uv run --no-project "$REVIEW/generator-determinism.py"
ruby "$REVIEW/inventory.rb"
uv run --no-project "$REVIEW/sample.py" > .review/sample.tsv
uv run --no-project "$REVIEW/witnesses.py" "$REVIEW"
go build ./rt/... ./internal/...
go test -v -count=1 -run 'TestModelProbe|TestProbeTranslatesAndBuilds' ./rt/web/ ./packs/probes/springjdbc/ ./rt/security/...
```

The r2 input directory contains copies of the thirteen mismatch programs named in round two's corrected table and all 32 reviewer variations. The existing round-two harness uses the frozen frontend, model, translator and runtime, and compares two Translate invocations per program. The Java 25 driver runs the maker's test binary twice in an input-only mirror and compares the emitted module trees. The independent-generator drivers use the maker's unmodified TestGenerators replay entry point in an input-only mirror. They do not hand-edit emitted Go.

The detached review jobs that delivered case evidence were 1615 (held21), 1620 (round two), 1627 (JDK 25), 1629 (case-only), 1640 (dispatch routes) and 1642 (alias controls). Job 1614 built the caller packages successfully, then reached the Go package timeout on the shared runner. The foreground probe run completed. Jobs 1611, 1613, 1626, 1628, 1631, 1633, 1635, 1638 and 1639 were superseded by the foreground runs. The foreground removed-member run used output name removed-fast. The commands above use removed for reproduction. Expected negative replay tests return nonzero. Run the independent groups separately to preserve results from every group.

The round-two, removed and JDK-21 case scripts use the existing harness. To extract its results use capture.py with REVIEW and the group names as positional arguments. The removed-audit.py script joins the attributed descriptors, generated bodies and located diagnostics. For the locale comparison, run the compiled var1_locale and var2_locale classes with JDK 21, -Duser.language set to tr, az or lt, and run the corresponding translated binaries with JAGO_USER_LANGUAGE set to the same value. Each pair's exit codes, text and error are in locale.json.
