# seeds: per-operation seeded faults

Copies the generated tree, applies one text edit, builds it and replays
the cases of the operation against the JVM reference. A fault is caught
when a case that passed at baseline fails, or fails at a different first
difference.

```sh
go build -o bin/seeds ./pilots/petclinic-rest/seeds
bin/seeds -mode baseline -tree <jago-out>/petclinic -plan plan.json -suite corpus/suites/spring-petclinic-rest \
  -ref <reference> -oracle <jago-oracle> -stand pilots/petclinic-rest/stand-go.yaml -work <dir> -out baseline.json
bin/seeds -mode seeds ...same flags... -baseline baseline.json -out seeds.json
```

`-j` is how many seeds replay at once, 12 by default: the cvfile's
`petclinic-seeds` rule uses the same number (`SEEDS_JOBS` overrides both).
`-j 3` left 13 of 16 cores idle (cv 5550, 5567), which is why the default
is not 2 or 3.

**Baseline shards.** `-mode baseline` cuts the cases into `-j` shards and
runs the oracle on each at once (the oracle replays one run's cases one
after another, and the cases share nothing), then merges the reports: the
cases, with the result and counts recomputed from them. 114 cases took 74
seconds at 12 shards (cv 5714, load 44), against 6.5 minutes in one run.
The merged report has no precision or limits statements: for the committed
report run `-j 1 -repeat`. `cv petclinic-seeds-baseline` is the rule.

**Exit status.** 0 only when the evidence passes; 1 when it says no; 2 when
the run could not be made (bad flags, a missing file, an oracle that did
not run or whose exit status and report disagree).
- `-mode baseline`: 1 unless the report is `pass`.
- `-mode seeds`: 1 unless the baseline report is `pass` and every seed is
  `caught` on the channel it was written for or `not applicable`. `missed`,
  `caught on another channel` and `error` are failures. The results file is
  written either way.

Verdicts: a seed whose edit has nothing to act on is `not applicable`; so is
one whose fault no request of the suite can reach (`saveOwner`,
`savePetType`, `saveSpecialty`: validation answers 400 first), which is
still replayed, so a case that later reaches it makes the seed caught.

A seed is `caught` only on the channel it was written for (`want`): a wrong
status on http, a changed statement on sql, a commit on failure on tx or
peer. A dropped role check is the exception, `http|sql|tx`: the oracle stops
a replay at the first write the reference did not make, before it compares
the response, so the fault shows as the status or as the unauthorised
request's first statement or transaction, whichever it reaches first
(`role-delete-api-owners-ownerid` and `role-post-api-users` showed on tx
alone, cv 5648).


Seeds per operation: wrong success status, wrong status on a missing id
(404 to 400), dropped role check, dropped method validation (the `@Min` path variable guard; not applicable without a path variable), and for a handler that redirects, the target changed and the context path dropped. Repository seeds: UPDATE loses a column
or stores lower(name), a bind replaced, statements reordered, commit on a
failing request (`NoRollbackFor` Throwable). `-only` limits the
seeds to those whose name contains the text, `-cases` (any value) keeps the recordings. Use a reference recorded by
the oracle that replays it (T17's refuses an older one).
