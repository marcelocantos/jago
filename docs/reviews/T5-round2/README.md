# T5 round-2 corpus

Sources and the probe for [the second T5 review](../T5-review-round2.md).
No jars, class files, or exported trees belong here. Scratch went
under the directory `scratch-root` printed, in `jago-review-t5r2-main`,
and was removed when the review was written.

The numbers were produced on 2026-12-10 with JDK 21
(`/usr/libexec/java_home -v 21`, Temurin) and `GOWORK=off` on every
`go` command. The binary was built from `e2a92d43` and copied aside
before the runs. `internal/frontend`, `internal/model`,
`internal/classfile`, `internal/appjar` and `cmd/jago` are unchanged
between that commit and the commit that contains this review.

Round 1's corpus and commands are [../T5/README.md](../T5/README.md).
They were re-run unchanged, with `--classes` pointed at scratch so
javac did not write next to PetClinic.

## Tests

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
go test ./internal/model/          # ok, 4.164s
make frontend-apt-test             # ok .../internal/frontend 1.644s
```

## This corpus

`src/r2` is one package. It was not used by the maker's
`internal/model/testdata` and not used in round 1.

- `Nest` — inner class inside an inner class, and a static nested
  class whose first parameter is the outer type.
- `GenericCtor` — generic constructors, a varargs constructor, and a
  constructor that differs by being a plain `int`.
- `Recs`, `RecExplicit` — compact constructor, auxiliary constructor,
  explicit canonical constructor.
- `TrailTop` — two top-level constructors.
- `EnumMany` — three constructors, two constant bodies, an instance
  field, an instance block, a static block.
- `Locals` — local classes capturing nothing, one variable, and
  several, with constructors that differ by a trailing parameter, plus
  an anonymous class that passes an argument to `Base`.
- `Inits` — instance blocks interleaved with field initialisers,
  `super(...)`, `this(...)`, a static block, a lambda, an anonymous
  class.
- `Iface` — a static field. A static block is illegal in an interface.
- `Cases` — statement switch, multi-label, `case null`, a guard, a
  pattern.
- `Consts` — field constants, including negative zero, NaN, infinities,
  and a string with quotes, a newline, and an emoji.
- `Anno` — type annotations on array dimensions.
- `Wild` — F-bounded `Enum`, `Comparable<? super T>`, a self-referential
  capture, and plain wildcards.
- `Deep` — 64 nested `List`s. An 800-deep and a 2000-deep nest were
  generated in scratch only and were not committed.

`src/mod` is a module descriptor. The module measurement in the review
used round 1's `docs/reviews/T5/src/mod`, which is the case that was
silent there. This copy was not compiled separately.

Compile and export, from the repository root:

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
SCR="$(scratch-root)/jago-review-t5r2-main"
find docs/reviews/T5-round2/src/r2 -name '*.java' > "$SCR/r2/sources.list"
javac -encoding UTF-8 -d "$SCR/r2/classes" @"$SCR/r2/sources.list"
jar cf "$SCR/r2/app.jar" -C "$SCR/r2/classes" .
bin/jago frontend -o "$SCR/r2/trees" -work "$SCR/r2/fe" \
  docs/reviews/T5-round2/src/r2
```

Observed front end: 16 units, 1218 expressions, 1218 typed, 197 calls,
197 resolved, `unresolved` empty.

`tools/probe.go` is `//go:build ignore`. Run it by naming the file.
Pass `-` when there is no tree directory.

```bash
GOWORK=off go run docs/reviews/T5-round2/tools/probe.go \
  "$SCR/r2/app.jar" "$SCR/r2/trees"
GOWORK=off go run docs/reviews/T5-round2/tools/probe.go \
  "$SCR/r2/app.jar" -
```

`jago model` of that jar exited 1: `8 diagnostics are errors`.

Independent walk, reusing round 1's `Scan`:

```bash
java -cp "$SCR/r1/scan" Scan --sources "$SCR/r2/sources.list" \
  --classes "$SCR/r2/scan-classes" --out "$SCR/r2/scan.tsv"
python3 docs/reviews/T5/tools/compare.py "$SCR/r2/scan.tsv" "$SCR/r2/trees"
```

Primary section: scan nodes 2221, plugin nodes 2217, 6 kind mismatches
(`Anno` dimension annotations, `Cases` duplicated constant labels),
0 untyped, 197 calls, 0 only in scan, 0 only in plugin. The nested
section of `compare.py` is not evidence.

`javap -c -p -s` was run one class at a time, with the class name
quoted, so `$` in an inner-class name was not expanded by the shell.
Unsourced `Calls()` matched those invokes on all 110 methods.
Sourced `Calls()` did not. The differences are named in the review.
