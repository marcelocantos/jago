# reitti: the pilot

reitti at `c34a69913b2e7567ae0e74980b986c40a59503a1` (J20). Nothing
converts yet; [READINESS.md](READINESS.md) says what stands in the way
and [docs/pilot/reitti-wiring.md](../../docs/pilot/reitti-wiring.md) the
architect's measurement of the bean candidates.

## Files

| File | What |
|---|---|
| [jago.yaml](jago.yaml) | the manifest, under `${JAGO_INPUTS}` ([../README.md](../README.md)) |
| [facts/default.json](facts/default.json) | the witness boot of the reference configuration `default` |
| [witness.sh](witness.sh) | recreates the facts |

## Recreating the inputs

After the census has built reitti under `$JAGO_INPUTS/reitti/src`
([../README.md](../README.md)):

```sh
# The compile class path, with the census's private Maven cache. reitti
# compiles with release 25, so Maven runs on a JDK 25.
cd "$JAGO_INPUTS/reitti/src" && JAVA_HOME="$JAGO_JDK25" mvn -B -q dependency:build-classpath \
    -Dmdep.outputFile="$JAGO_INPUTS/reitti/cp.txt" -Dmaven.repo.local="$JAGO_INPUTS/reitti/cache/m2"

# The witness facts (PostGIS 17-3.5 and Redis 7 in containers labelled
# jago-gen, on the ports jago.yaml names), from the repository root:
JAGO_INPUTS=... JAGO_JDK25=... pilots/reitti/witness.sh
```

The cvfile target `reitti-build` runs the class path command.

## Bean candidates against Spring (item 5 of the first review's repair)

`jago candidates "$JAGO_INPUTS/reitti/src/target/reitti-app.jar" pilots/reitti/facts/default.json`,
with the definition-phase participants `packs/participants.yaml` models
(internal/gen/DECISIONS.md G25):

| | Count |
|---|---|
| Beans Spring registered | 749 |
| Registered by both | 749 |
| Registered by jago and not by Spring | 0 |
| Registered by Spring, denied by a jago guard | 0 (the ten cache beans the architect found denied are registered) |
| Registered by Spring, guard answered by the witness | 0 |
| Registered by Spring with no static candidate | 0 |

The ten infrastructure definitions from `DataRedisRepositoriesRegistrar`
now have candidates. The registrar stays open for repository discovery,
custom factories and generated name collisions. This comparison measures
registered names. The build still needs decisions before it can emit
wiring for the pilot operations.

With the same inputs and JDK as above, run `cv -d -wait -label reitti-registrar reitti-registrar`.
It checks the frozen default against the jar and boots a second JVM with
`spring.data.redis.repositories.enabled=false` in scratch. Spring and
the candidate evaluator each register 738 names in that control. The
importing configuration and the ten definitions disappear together.

Active participants not modelled (each a question when an operation
converts): `DataRedisRepositoriesRegistrar`, the OAuth2 client's
`OAuth2ClientWebMvcImportSelector` and `authorizedClientManagerRegistrar`,
the `forwardedHeaderFilter` and `webMvcObservationFilter` registrations,
and the application's own servlet filters (`setupFilter`,
`magicLinkAuthenticationFilter`, `magicLinkSessionValidationFilter`,
`tokenAuthenticationFilter`, `urlTokenAuthenticationFilter`).
`TestParticipantsAgainstWitness` (internal/build) holds these numbers.
