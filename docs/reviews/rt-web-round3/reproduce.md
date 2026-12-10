# Repeating the round-3 measurements

Use the frozen jago commit `5f52606fb638f2bb2838e48ce1c72b799b68708f`, Temurin 21, Gradle 9.9.3, Go, and Python 3. The review sources are independent of the repositories' generators. The production-witness probe compiles the real MVC witness from the frozen commit. All recording scripts need a writable scratch directory. In the examples, `REVIEW` is the absolute path to the delivered rt-web-round3 directory, and the starting directory is the frozen checkout.

```sh
export F="$PWD"
export W="$(mktemp -d "$(scratch-root)/jago-web-review.XXXXXX")"
export R="$W/review" GOWORK=off GOCACHE="$W/gocache" GRADLE_USER_HOME="$W/gradle"
export TMPDIR="$W/tmp" PYTHONDONTWRITEBYTECODE=1
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
mkdir -p "$W/bin" "$TMPDIR" "$R/results/legacy"
cp -R "$REVIEW/src" "$R/"
cp "$REVIEW/results/classes.json" "$R/results/"
go build -o "$W/bin/service-v2" "$R/src/service.go" "$R/src/extra.go"
go build -o "$W/bin/mapper" "$R/src/mapper/main.go"
for v in 3.5.16 4.0.2; do
    gradle -p rt/web/testdata/recorder -PbootVersion="$v" -PrecorderBuildDir="$W/app-$v" \
        --project-cache-dir "$W/project-$v" installDist || exit 1
    mkdir -p "$W/classes/$v"
    javac -parameters -cp "$W/app-$v/install/recorder/lib/*" -d "$W/classes/$v" \
        "$R/src/ReviewApp.java" "$R/src/Extra.java" "$R/src/Shapes.java" || exit 1
    python3 "$R/src/compare.py" "$v" base || exit 1
done
```

The two baseline runs suffice for the ETag, precondition, Unicode binder and response framing findings. Both raw results are in the scratch pairs files. For the filter, the converter, the production-witness comparison, the Jackson ratchet and individual properties, continue with the following commands. Start each property sweep with only its single baseline in the pairs file. The property runner appends results.

```sh
python3 "$R/src/extra.py"
python3 "$R/src/production_witness.py"
python3 "$R/src/body_transfer.py"
python3 "$R/src/json_edges.py"
python3 "$R/src/compare.py" 3.5.16
python3 "$R/src/compare.py" 4.0.2
python3 "$R/src/property_results.py"
```

For an individual property use `compare.run(version, assignment, False)` with the review src directory on PYTHONPATH. The removed-property files use this same entry point. For the classifier observation, the source in classify_test.go.txt was supplied to the web test package with a Go overlay. R3_NAMES and R3_CLASSES are paths to the input map of version-to-assignment strings and output map of classifications. The classifiers and runtime packages were unmodified.

## Recorder and fresh generators

Extract the raw archive under the scratch directory. It preserves the request and case lists, profile witnesses and complete recorder output from this review. Replaying those files separately from recording makes the distinctions between a byte difference, a JVM-run difference and a Go difference visible. The review used two fresh seeds for each generator on the same real Boot lines.

```sh
tar -xzf "$REVIEW/results/jvm-recordings.tar.gz" -C "$W"
go build -o "$W/bin/webgen" ./rt/web/internal/gen
go build -o "$W/bin/jsongen" ./rt/json/internal/gen
go build -o "$W/bin/record" ./rt/web/internal/record
go test -c -o "$W/bin/web.test" ./rt/web
go test -c -o "$W/bin/json.test" ./rt/json
go test -c -o "$W/bin/webjava.test" ./rt/web/webjava
for seed in 84317 62891; do
    "$W/bin/webgen" -dump rt/web/testdata/fixtures/boot-3.5/default/witness-mvc.json \
        -seed "$seed" -count 300 -profile fresh -out "$W/web/testdata/requests/new-$seed.txt"
    "$W/bin/jsongen" -cases rt/json/testdata/cases -seed "$seed" -count 450 \
        -profile fresh -out "$W/json/testdata/cases/new-$seed.txt"
done
ln -s "$F/rt/web/testdata/recorder" "$W/web/testdata/recorder"
for v in 3.5.16 4.0.2; do
    "$W/bin/record" -lib "$W/app-$v/install/recorder/lib" -web "$W/web/testdata" \
        -json "$W/json/testdata" -profiles default,errors,session-ctx,wrap,xmlroute,graphs,fresh
    "$W/bin/record" -proxy -lib "$W/app-$v/install/recorder/lib" \
        -web "$W/web/testdata" -json "$W/json/testdata"
done
(cd "$W/web" && "$W/bin/web.test" -test.v -test.run '^TestFixtures$')
mkdir -p "$W/web/webjava"
(cd "$W/web/webjava" && "$W/bin/webjava.test" -test.v -test.run '^(TestFilterWrappers|TestFilterRegistration)$')
cp "$F/rt/json/testdata/jackson3-wording.txt" "$W/json/testdata/"
(cd "$W/json" && "$W/bin/json.test" -test.v -test.run '^(TestFixtures|TestGraphsFailAsJacksonDoes)$')
```

Use the preserved input lists to repeat the exact submitted stimuli. The last command is expected to exit nonzero on this tree because 62 fresh Boot 4 diagnostic IDs are outside the frozen list. Do not enable ratchet updates for this comparison. For the secondary, validation and round-2 stock groups, use the same recorder with their web/json testdata directories and the profile names printed in their individual logs. Add a link to the frozen Java recorder in each web testdata directory before re-recording. The secondary directory contains an independent nine-case proxy list used on 3.5.16, 4.0.2 and 4.2.0. Rebuild the recorder on 4.2.0 with the same Gradle command for that pass. For literal provenance after extraction run `provenance.py` and `fixture_deltas.py`. An absent reference is an error.

## Emitted hybrid application

The probe uses the repository's actual seed JAR, live witness, original provisional decisions, plan, emitter and compiler. Only the test driver was added through a Go overlay. Choose a free scratch directory as above and put a private scratch-root command first on PATH so the seed test's temporary Gradle project stays inside it. The test accepts a per-run Gradle home. During the review a local gradle wrapper redirected its explicit `-g` to the same private cache used for the recorders.

```sh
cp "$R/src/seed_test.go.txt" "$W/seed_test.go"
python3 - <<'PY'
import json, os
from pathlib import Path
f,w = (Path(os.environ[k]) for k in ("F","W"))
(w/"seed-overlay.json").write_text(json.dumps({"Replace":{
    str(f/"internal/build/review_runtime_entry_test.go"):str(w/"seed_test.go")}}))
s = w/"bin/scratch-root"
s.write_text('#!/bin/sh\nprintf "%s\\n" "$W"\n')
s.chmod(0o755)
PY
PATH="$W/bin:$PATH" go test -vet=off -count=1 -timeout 30m -v \
    -overlay "$W/seed-overlay.json" ./internal/build -run '^TestReviewRuntimeEntry$'
python3 "$R/src/seed.py"
python3 "$R/src/seed_properties.py"
```

## Previous reviewers' probes

The final round-1 recordings use its own Gradle build with `gradle -p docs/reviews/rt-web/app -PbootVersion="$v" -PrecorderSrc="$F/rt/web/testdata/recorder" -PrecorderBuildDir="$W/r1-build-$v" --project-cache-dir "$W/r1-gradle-$v" installDist`. That keeps the recorder's Java classes and the review application's own resources. The original harness ran its commands record, replay, recheck, json, refusals, probe, tomcat and proxy. The round-2 application was compiled the same way, then run by [round2.py](src/round2.py) using its original drive executable. The original bindprobe, proxyprobe, modelprobe and property audit sources are in the frozen tree. The standalone propaudit test was added to the web package through an overlay with its ignore build constraint removed. [Earlier round-1 commands](../rt-web-review.md) · [Earlier round-2 commands](../rt-web-review-round2.md) · [This round's outputs](results/legacy)

For security, use the previous reviewers' archived Spring fixtures and request lists. Their translated ReviewController and ReviewChains built through the frozen model probe. Their unedited TestMatrix, TestContextCookie, TestFormRuntime and TestReviewNegotiation ran against the current web pack on the four Boot lines. TestReviewNegotiation is an external test of the security package and uses a Go overlay to access that package's test fixtures. The stock seam command is `go test -count=1 -v ./rt/web/webjava -run '^TestSecuritySeam$'`. [Prior security setup](../rt-security-round2/commands.md)
