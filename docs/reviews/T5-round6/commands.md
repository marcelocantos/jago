# T5 round 6 commands

Scratch is the directory `scratch-root` printed when this run started
(`/Volumes/Storage/worktrees/jago-review-t5r6-main`). JDK 25 is
`/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home`. The pilot
checkout was not modified.

```bash
export GOWORK=off
export JAGO_JAVA_HOME=/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home
SCR=/Volumes/Storage/worktrees/jago-review-t5r6-main
cd /Users/marcelo/work/github.com/marcelocantos/jago
go build -o "$SCR/bin/jago" ./cmd/jago
bash docs/reviews/T5-round6/run.sh
```

`run.sh` runs `jago model` twice, as README-pilot.txt states it, then
compares the reports and the exported trees byte for byte. It compiles
`Scan.java` with that JDK and walks reitti at the release `javac.args`
records. `compare_files.py` is the per-file count. `inspect.go` (build
tag `ignore`) re-reads the model. `check_samples.py` and
`check_implicit.py` run `javap`. `sample_calls.py` looks for kind
`LAMBDA`; javac's kind is `LAMBDA_EXPRESSION`, so that tag never
fired. `extra_checks.py` prints the calls inside lambdas, switch
patterns, default-method bodies and the static nested builder, and
was run against `run1/trees` after the model runs.
