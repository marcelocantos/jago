# T5 round 3 sources

Sources and commands for [T5-review-round3.md](../T5-review-round3.md).
No jars, class files, or exported trees belong in this directory.

JDK 21 (`/usr/libexec/java_home -v 21`). Every Go command needs
`GOWORK=off`. Build output goes under `$(scratch-root)/jago-review-t5r3-*`,
not in the repository.

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
go build -o bin/jago ./cmd/jago
go test ./internal/model/ ./internal/sweep/
make frontend-apt-test
```

`src/r3` is the new corpus: local and anonymous classes, records,
constructor references, `this` and `super` delegation, enum constant
bodies, and string and enum switches. `src/onlysrc` is passed to
`jago model` and is not in the jar. `src/onlyjar` is in the jar and
its tree is not passed. `src/shadow-app` and `src/shadow-lib` are two
bodies of `r3.Shadow`, used to build a Boot jar with the class both
under `BOOT-INF/classes` and inside `BOOT-INF/lib`.

```bash
javac -encoding UTF-8 -d "$SCR/r3/classes" $(find docs/reviews/T5-round3/src/r3 -name '*.java')
javac -encoding UTF-8 -d "$SCR/r3/classes" docs/reviews/T5-round3/src/onlyjar/OnlyJar.java
( cd "$SCR/r3/classes" && jar cf "$SCR/r3/app.jar" . )
bin/jago frontend -o "$SCR/r3/trees" -work "$SCR/r3/fe" docs/reviews/T5-round3/src/r3
bin/jago model -work "$SCR/r3/model" "$SCR/r3/app.jar" \
  docs/reviews/T5-round3/src/r3 docs/reviews/T5-round3/src/onlysrc
GOWORK=off go run docs/reviews/T5-round3/tools/probe.go "$SCR/r3/app.jar" "$SCR/r3/trees"
```

`tools/probe.go` prints diagnostics, `Calls()`, `SourceCalls`, and
initialisers. `tools/javapcmp.py` compares a probe log with
`javap -c -p -s` output; `javap` omits the owner on the class being
disassembled, and the parser has to accept that. `tools/mutate.go`
builds the truncated, empty, renamed, unknown-attribute, bad-opcode,
duplicate, and Boot jars. It is `//go:build ignore` and is run by
naming the file.
