# Commands for the round-2 translator review

All of these ran against commit `97015d2a` in
`/Volumes/Storage/worktrees/jago-review-translate-r2`, except the commits
of this directory, which are in the main checkout. `JAVA_HOME` was
`/usr/libexec/java_home -v 21` (Temurin 21.0.13.1+2). Every `go` command
used `GOWORK=off`.

Maker checks, cv job 1178, exit 0:

```
GOWORK=off go vet ./internal/translate/... ./rt/java/...
GOWORK=off go test -count=1 ./internal/translate/... ./rt/java/...
```

Re-record, cv job 1197, exit 0. The recorder printed `15 cases recorded, 0 changed`:

```
GOWORK=off go run ./internal/translate/record \
  iface_super_diamond identity_refusals erasure_casts toarray_fidelity \
  format_special_values string_case_mapping math_fdlibm time_formatter_smart \
  time_iso_years time_zone_ids class_init_failure views_writethrough \
  array_identity enummap_put iterators_views_reviewer
```

Held-out run, cv job 1204, exit 0. The harness was copied to `reviewrun/main.go`
inside the worktree so it could import `internal/`, then:

```
GOWORK=off go run -tags jagoreview ./reviewrun \
  <main>/docs/reviews/translator-round2/cases \
  <worktree> \
  <main>/docs/reviews/translator-round2/out
```

The six harness `BUILD_FAILURE`s were a shared build-cache race. Each was
rebuilt and run alone:

```
GOWORK=off go build -o /tmp/jago-r2-<name> ./cases/<name>
```

Names: `r2_arr_arraycopy`, `r2_arr_clone_multi`, `r2_arr_covariance_refuse`,
`r2_arr_fill_sort_search`, `r2_case_locale`, `r2_case_special`. All six
compiled. Outcomes after that run are in the report, not in the harness's
first `results.json` label.

JVM-only, not translated, for the known-difference section:

```
java -Duser.language=en -Duser.country=US Loc
java -Duser.language=tr -Duser.country=TR Loc
java St
```

`Loc` printed `"I".toLowerCase()` and `"i".toUpperCase()`. `St` printed
`getStackTrace().length` for a thrown `IllegalStateException`.
