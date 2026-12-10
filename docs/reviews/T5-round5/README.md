# T5 round 5 sources

Sources and the commands for [T5-review-round5.md](../T5-review-round5.md).
No jars, class files, or exported trees belong in this directory.

JDK 21 (`/usr/libexec/java_home -v 21`). Every Go command needs
`GOWORK=off`. The binary and every build product went under
`$(scratch-root)/jago-review-t5r5-main` and were removed after the
review was written.

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
go build -o bin/jago ./cmd/jago
go test ./internal/model/ ./internal/sweep/
make frontend-apt-test
```

Rounds 1 to 4 were re-run from `docs/reviews/T5`, `T5-round2`,
`T5-round3`, and `T5-round4`, with the same probes as those rounds
(`probe.go`, `javapcmp.py`, `compare.py`, `mutate.go`). The commands
are in those directories' READMEs. The round 2 unsourced `Calls()`
comparison was also run with the round 3 probe, because the round 2
probe prints an unsourced method line that `javapcmp.py` does not
parse.

`src/rel/Priv.java` is private methods, a private constructor, and
private fields, read and written (`=`, `+=`, `++`) from a non-static
inner class, a static nested class, and lambdas in both. It was
compiled and modelled at `--release 8` and `--release 11`.
`src/chain/Outer.java` is the same shape one level deeper: the method
reached through an accessor itself calls another accessor.
`src/deep/Top.java` is an outer class calling a private method of a
private inner class. `src/prot` is a protected constructor, method,
field, and static method of a superclass in another package, reached
from an inner class, a nested class, a lambda, and an anonymous
class, including `super.hook()`. `src/ref/Ref.java` is method
references and a constructor reference to private members.
`src/ctor/Box.java` is the private-constructor shape whose marker
class is synthetic. `src/anon/Host.java` is anonymous classes that
call private members, where javac reuses the anonymous class as the
constructor marker.

Each `src/miss-*` tree is one of those programs with one real source
call the jar does not make. `miss-extra`, `miss-twice`, `miss-wrong`,
and `miss-list` are checked against the release 8 `rel` jar
(`miss-twice` also against the release 11 jar). `miss-chain` is
checked against the release 8 `chain` jar. `miss-prot` is checked
against the release 8 `prot` jar.

The pilot judged here is the service `corpus/corpus.yaml` marked
`pilot: true` when this round started: `spring-petclinic-rest` at
`476026ae8bc519b197bc70d55f936b3c6449972d`. Modelled with no
`-release`, both source roots, and
`-javac-arg=-Amapstruct.defaultComponentModel=spring`, as in that
checkout's `README-pilot.txt`. A second run passed only the recipe's
`source_roots` entry. The pin later moved to `reitti`; that service
was not run.
