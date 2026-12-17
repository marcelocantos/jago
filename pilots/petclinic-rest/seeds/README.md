# seeds: per-operation seeded faults

Copies the generated tree, applies one text edit, builds it and replays
the cases of the operation against the JVM reference. A fault is caught
when a case that passed at baseline fails, or fails at a different first
difference.

```sh
go build -o bin/seeds ./pilots/petclinic-rest/seeds
bin/seeds -mode baseline -tree <jago-out>/petclinic -plan plan.json -suite corpus/suites/spring-petclinic-rest \
  -ref <reference> -oracle <jago-oracle> -stand pilots/petclinic-rest/stand-go.yaml -work <dir> -out baseline.json
bin/seeds -mode seeds ...same flags... -baseline baseline.json -j 3 -out seeds.json
```

Seeds per operation: wrong success status, wrong status on a missing id
(404 to 400), dropped role check, dropped method validation (the `@Min` path variable guard; not applicable without a path variable), and for a handler that redirects, the target changed and the context path dropped. Repository seeds: UPDATE loses a column
or stores lower(name), a bind replaced, statements reordered, commit on a
failing request (`NoRollbackFor` Throwable). `-only` limits the
operations, `-cases` keeps the recordings. Use a reference recorded by
the oracle that replays it (T17's refuses an older one).
