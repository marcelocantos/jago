# Round 3 commands

Run from the repository root. `GOWORK=off` is required. JDK 21 is
`$(/usr/libexec/java_home -v 21)`. The Spring Boot 4 application jar,
not modified, is
`/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar`.
Scratch directories were `$(scratch-root)/jago-review-config3-*`.

## Pack checks

```
GOWORK=off go vet ./rt/config/... && GOWORK=off go test -count=1 ./rt/config/...
```

`go vet` produced no findings (the test binary ran). `go test` failed
only `TestAdversarialInputs` (`robust_test.go:195`, long placeholder
chain over 5s). `./rt/config/internal/snakeyaml` passed.
A separate probe of that chain, outside the 5s budget, is recorded in
the review: load 192ms, the depth error on lookup in 234ms, the test's
full exercise 14.792s, no panic and no hang.

## Earlier runners

Round 1, 53 cases:

```
GOWORK=off go run docs/reviews/rt-config/runner.go docs/reviews/rt-config/fixtures
```

Result: 41 passed, 12 failed, 0 crashed.

Round 2, 60 cases, isolated subprocess:

```
GOWORK=off go build -o "$BIN/r2" docs/reviews/rt-config-round2/runner.go
"$BIN/r2" -isolate docs/reviews/rt-config-round2/fixtures
```

Result: 57 passed, 3 failed, 0 crashed. The three failures are
`r2-16-strict-name-invalid-shapes`, `r2-38-random-overridden-by-cli-and-unknown-key`,
`r2-39-import-overridden-to-empty-by-cli`.

## This round's 65 cases

Inputs were written under `fixtures/`, then recorded with the pack's
recorder (real Spring Boot 4.2, not hand-written answers):

```
GOWORK=off go run ./rt/config/testdata/recorder \
  -fixtures docs/reviews/rt-config-round3/fixtures \
  -jar <petclinic jar> \
  -java "$(/usr/libexec/java_home -v 21)/bin/java" \
  -work "$(scratch-root)/jago-review-config3-rec3" \
  r3-01-service-baseline ... r3-64-yaml-utf16-bom
```

The recorder printed `recorded` for all 65 names and wrote 65
`expected.json` files.

Compared with a copy of the round 2 runner:

```
GOWORK=off go build -o "$BIN/r3" docs/reviews/rt-config-round3/runner.go
"$BIN/r3" -isolate docs/reviews/rt-config-round3/fixtures
```

Result: 55 passed, 10 failed, 0 crashed. `results.txt` keeps every
verdict line. Eight of the failures were only `Bind("")`, and the raw
log printed Spring's entire JVM system-property map on one line; those
continuations were removed from `results.txt` after the verdict was
read. The two other failures (`r3-46`, `r3-50`) are quoted in full.

## Authenticity

35 fixtures added since round 2, copied aside, `expected.json` and
`command.txt` deleted in the copy, re-recorded, and compared with `cmp`:

`inv-loc-wildcard-file`, `inv-loc-http-url`, `inv-loc-percent-escape`,
`inv-loc-required-file-is-directory`, `inv-hint-encoding-utf16`,
`inv-hint-profile-specific`, `inv-hint-two-groups`,
`inv-env-loc-as-location`, `inv-env-loc-multidoc`, `inv-env-loc-xml-hint`,
`inv-configtree-in-file-location`, `inv-configtree-location-indexed-arg`,
`inv-props-lone-surrogates`, `inv-props-divider-four-dashes`,
`inv-yaml-merge-nested-unconstructed`, `inv-yaml-recursive-mapping`,
`inv-yaml-binary-key`, `inv-yaml-tab-indent`, `inv-yaml-bom-utf16`,
`inv-yaml-float-printing`, `inv-random-direct-read`,
`inv-json-duplicate-members`, `inv-json-deep`, `inv-vcap-services`,
`inv-vcap-invalid-json`, `inv-main-environment-prefix`, `inv-main-sources`,
`inv-cloud-kubernetes-detected`, `inv-cloud-enforced-unknown`,
`inv-jvm-system-properties`, `inv-on-not-found-ignore-required-file`,
`inv-on-profile-malformed-active-context`, `inv-profiles-validate-false`,
`inv-spring-config-activate-empty`, `inv-profiles-group-indexed-gap`.

`TOTAL_CASES=35 TOTAL_DIFFS=0`.

SnakeYAML, jar `snakeyaml-2.7.jar` from the petclinic `BOOT-INF/lib`,
sha256 `2e194eba45a67dee19a4e272f4a04b18de8054e9f598b094382f6dae0b0e4b5e`.
`Dump.java` was run with `--profile boot`, `strict`, and `defaults`
against a stride sample, and each `.expected` was compared byte for byte:

- boot, 42 of 3220: `alias-across-docs-end`, `badutf8-bad-cont-3-mid`,
  `big-directive-line`, `block-literal-flow-value`,
  `block-literal-trailing-spaces-line`, `char-c1-9f-start`, `char-ps-plain`,
  `chunk-emoji-bad-2047`, `comment-in-multiline-plain-key`,
  `depth-block-seq-compact-53`, `digit-uri-escape-mathematical-monospace`,
  `docs-many`, `dq-multiline-doc-sep-tab`, `err-doc-start-expected8`,
  `err-tag-escape-bad20`, `err-tag-with-prefix-directive13`,
  `explicit-doc-end-in-key`, `flow-map-explicit-key`,
  `flow-seq-colon-adjacent-plain2`, `flow-seq-pipe-gt`, `gen-1-00053`,
  `gen-1-00130`, `gen-41-00056`, `gen-mut-11-00033`, `gen-mut-11-00110`,
  `gen-mut-11-00186`, `gen-mut-31-00063`, `indent-scalar-top-continuation2`,
  `map-key-1024-comment-between`, `merge-twice`, `plain-long-key-anchor`,
  `seq-block-after-seq-dash-same-line`, `simple-key-two-colons-seq`,
  `suite-58MP`, `suite-9KBC`, `suite-FBC9`, `suite-MUS6-03`, `suite-UKK6-01`,
  `tag-_21__21_merge-scalar`, `tag-_21__25_１A-quoted`, `tag-_21_a_2c_b-scalar`,
  `tag-directive-handle-tab`
- strict, 8 of 242: `gen-21-00000`, `gen-21-00030`, `gen-21-00060`,
  `gen-21-00090`, `gen-mut-24-00021`, `gen-mut-24-00051`, `gen-mut-24-00081`,
  `limit-codepoints-block-scalar-big`
- defaults, 5 of 33: `aliases-collections-49`, `depth-alias-4`,
  `depth-block-map-6`, `depth-block-seq-7`, `depth-flow-seq-7`

`TOTAL=55 DIFFS=0`.

## Optional modules

DevTools and the admin keys were recorded with `Recorder.java` on the
petclinic `BOOT-INF/lib`, plus `spring-boot-devtools-4.2.0.jar` for the
home-file run (`-Dspring.devtools.restart.enabled=false`,
`-Duser.home` and `SPRING_DEVTOOLS_HOME` pointed at a scratch home
containing `.config/spring-boot/spring-boot-devtools.properties`).
`spring-cloud-bindings-2.0.3.jar` was added the same way and Spring
failed to construct the application. The Go side was `config.Load` on
the same files and environment. The slim answers are
`optional-modules.json`.
