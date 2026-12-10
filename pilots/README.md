# Pilots

Each directory carries one service through `jago build`: its manifest
(`jago.yaml`), its decisions file, the witness facts of its reference
configurations (inputs of a pure function, committed so that a reviewer
can check a build without booting the service) and what was measured.

| Directory | Service | What it is |
|---|---|---|
| [reitti](reitti) | reitti at `c34a6991`, the pilot (J20) | readiness: nothing converts yet ([READINESS.md](reitti/READINESS.md)) |
| [petclinic-rest](petclinic-rest) | spring-petclinic-rest at `476026ae`, a corpus service | a demonstration of the build, the hybrid stand and the wiring check |

## Inputs: `JAGO_INPUTS`

The manifests name the services' jars, checkouts, compile class paths
and outputs under `${JAGO_INPUTS}`, never a machine's path. Set it in
the environment or pass `jago build -inputs DIR` (also `plan`, `decide`
and `wiringcheck`); a manifest whose variable is unset fails, naming it.
The layout is the census's: `$JAGO_INPUTS/<service>/src` is the
checkout at the corpus pin, built by its recipe, and
`$JAGO_INPUTS/<service>/cache/m2` its private Maven cache.

Recreating them from the corpus recipes (`corpus/corpus.yaml`):

```sh
export JAGO_INPUTS="$(scratch-root)/jago-census"
go build -o bin/jago ./cmd/jago
# Checks out every corpus service that is not held out at its pin and
# builds it by its recipe (long: run it detached, cv -d -label census census).
bin/jago census -corpus corpus/corpus.yaml -work "$JAGO_INPUTS" -o "$(scratch-root)/jago-census-report"
```

Then each pilot's README gives the compile class path command and the
witness script for its facts.
