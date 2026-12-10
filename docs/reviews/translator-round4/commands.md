# Reproduce the measurements

The measurements used Darwin arm64, Go 1.27.4, Temurin 21.0.13.1+2-LTS and Temurin 25.0.5.1+2-LTS. Run from a disposable copy of frozen commit `876731d861247e7f7c0ec80c95247e855cba5702`. Only `cmd`, `internal`, `packs`, `rt`, jago.go, the root Go module and Makefile, and the two preceding translator review directories are needed for the translator experiments. For the caller probes supply their build-tool fixtures as well. Keep the review evidence outside that copy. The sealed corpus and service holdouts are unused.

```sh
export GOWORK=off
export GOCACHE="$PWD/cache" TMPDIR="$PWD/.review/tmp"
export JAVA_HOME="$(/usr/libexec/java_home -v 21)" JAGO_JAVA25_HOME=/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home
export JAGO_JAVA_HOME="$JAVA_HOME" GOMAXPROCS=4
mkdir -p "$TMPDIR"
r3="$PWD/docs/reviews/translator-round3"
r4="/absolute/path/to/docs/reviews/translator-round4"
go build -tags jagoreview -o .review/harness ./docs/reviews/translator-round2/harness
go build -o .review/recorder ./internal/translate/record
sh "$r3/cases.sh" "$r4/unseen" unseen
sh "$r3/cases.sh" "$r4/challenge" challenge
uv run --no-project python "$r4/collect.py" "$PWD" "$r4" unseen challenge
```

For a single program, copy its case directory below an otherwise empty input directory and pass that directory to cases.sh. The Java package must retain its name. The harness runs the real JVM first, requests the application classes from the frozen translator, builds a module containing the emitted code and unmodified runtime, then executes the result. Shared helpers and imports in a few source files permit related expressions to use the same fixture. No emitted Go was repaired.

For the earlier programs use the inputs, copy loops and commands in the [round-three instructions](../translator-round3/commands.md). Run the original cases.sh, fresh.py, recent.py, independent.py, collect-generators.py, generator-determinism.py and capture.py in the disposable copy. Its generated modules and JVM classes live under .review. The original table-sampling script expects a different table format and fails at a filename containing the new evidence string; its dependent witness script then fails its 60-row input assertion. Both failure logs are retained. The new operation-level sample uses the current format.

```sh
uv run --no-project python "$r4/order.py" "$PWD" "$r4"
uv run --no-project python "$r4/seeds.py" "$PWD" "$r4"
env -u JAGO_JAVA25_HOME GOFLAGS=-timeout=60m make translate-test
GOFLAGS=-timeout=60m make translate-test
env -u JAGO_JAVA25_HOME make translate-gen-check
GOFLAGS=-timeout=60m make translate-diff
go build ./rt/... ./internal/...
go test -v -count=1 -timeout=60m -run 'TestModelProbe|TestProbeTranslatesAndBuilds' ./rt/web/ ./packs/probes/springjdbc/ ./rt/security/...
```

The order experiment briefly edits only differential_test.go in the disposable copy, reversing the order supplied by the caller, and restores it before invoking the compiled test binary. The original case harness independently compares bytes and diagnostics twice without caller modifications.

```sh
uv run --no-project python "$r4/evidence.py" "$PWD" "$r4" prepare
uv run --no-project python "$r4/tamper.py" "$PWD" "$r4"
uv run --no-project python "$r4/evidence.py" "$PWD" "$r4" read
"$JAVA_HOME/bin/java" "$r4/RouteSources.java" "$r4/route-descriptors.txt" .review/final-routes
uv run --no-project python "$r4/overrides.py" "$PWD" "$r4"
uv run --no-project python "$r4/extras.py" "$PWD" "$r4"
sh "$r3/cases.sh" "$r4/route-controls" route-controls
sh "$r3/cases.sh" "$r4/parent-values" parent-values
uv run --no-project python "$r4/collect.py" "$PWD" "$r4" route-controls parent-values blind
"$JAGO_JAVA25_HOME/bin/java" "$r4/ReplayNFC.java" .review/full-nfc.txt
JAGO_NFC_VECTORS="$PWD/.review/full-nfc25.txt" go test -timeout 60m -count=1 -v -run "^TestNFCMatchesJDK$" ./rt/java
```

Run the mutation experiments only in the disposable copy. The additional test caller saves existing instrumented binaries, recorded reference bytes and arguments. Subsequent gate trials change the table or runtime and restore their bytes on exit. The blind-control program runs once against that deliberately altered runtime. The ordinary program and generator results all use the frozen runtime. The seed driver uses 347, 910 and 1603, independent of the maker's committed seeds and its two challenge ranges. Each seed JSON maps the JVMs and Go to SHA-256 digests. Identical transcripts share a gzip file. The larger historical replay stores compact result rows and first divergences. Its 100 JDK 25 misc runs use -Xmx512m after the unrestricted comparison consumed more than 12 GiB. The first nine seeds also have default-heap recordings. The JDK 21 oracles keep the original JVM options. To repeat the paired heap check, rerun the same nine JDK 25 misc seeds with the heap argument omitted and compare the transcript hashes to the saved controls. No build products or caches belong in this directory.


To regenerate the readable indices, run witness-index.py, override-results.py, historical-index.py and index-results.py with the absolute round-four evidence directory as their single argument. The static route sources are also archived exactly as submitted to javac.
