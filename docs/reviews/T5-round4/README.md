# T5 round 4 sources

Sources and the commands for [T5-review-round4.md](../T5-review-round4.md).
No jars, class files, or exported trees belong in this directory.

JDK 21 (`/usr/libexec/java_home -v 21`). Every Go command needs
`GOWORK=off`. Build output went under
`$(scratch-root)/jago-review-t5r4-main` and was removed after the
review was written.

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
go build -o bin/jago ./cmd/jago
go test ./internal/model/ ./internal/sweep/
make frontend-apt-test
```

`src/r4` is the new corpus: enum switches over more than one enum,
including a switch inside an enum-constant body (`Arity.ONE` assigns
`this` to an `Arity` local, because a switch on `this` there is a
switch on the anonymous subclass), nested and inner enum switches,
string and pattern switches, asserts, generic and covariant bridges,
serializable lambdas (`$deserializeLambda$`), records (explicit,
compact, alternate, empty, generic, nested, local, and capturing
local classes), sealed classes, and nestmate private access.
`src/rel8/Access.java` is the same source compiled three times, with
`--release 8`, `--release 11`, and `--release 21`. `src/rel17/CapSet.java`
is `new LinkedHashSet<String>(n)`, compiled `--release 17`, then
modelled with no `-release` and again with `-release 21`.
`src/rel21/Marker.java` is compiled `--release 21` and packed with
`CapSet` so the jar's highest major is 65. `src/mismatch8` is the
jar (`List.get`, `--release 8`); `src/mismatch21` is the source
`jago model` is given (`List.getFirst`). `src/noline` is the source
passed to the model. `src/nolinejar` is the jar copy, once with
`-g:none` and once with line numbers, including a class that is only
in the jar.

Rounds 1 to 3 were re-run from `docs/reviews/T5`, `T5-round2`, and
`T5-round3` with the same probes (`probe.go`, `javapcmp.py`,
`compare.py`). `mutate.go`'s rename step panicked (`replaced 0`) on
the jar this run produced, so that one case was not re-measured.
The duplicate, bad-opcode, unknown-attribute, truncated, and Boot
shadow cases did run.

The pilot is the service `corpus/corpus.yaml` marked `pilot: true`
when this round started: `spring-petclinic-rest` at
`476026ae8bc519b197bc70d55f936b3c6449972d`. Modelled with no
`-release`, both source roots (`src/main/java` and
`target/generated-sources/openapi/src/main/java`), and
`-javac-arg=-Amapstruct.defaultComponentModel=spring`. A second run
passed only `src/main/java`, which is all the recipe's `source_roots`
list.
