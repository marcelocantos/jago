# Measurements

All taken on 10 December 2026 on one machine (macOS arm64, Temurin 21),
against spring-petclinic at its then-current main (Spring Boot 4,
`4.0.0-SNAPSHOT`). The scripts are in [probes/](probes/) as they were
run; they hard-code that machine's JDK path. The analysis that produced
each table was an ad-hoc script and is not preserved.

Every figure here is from one small app. None of it is a rate for Spring
Boot apps in general.

## gouml baseline

The transpiler this project starts from
(https://github.com/marcelocantos/gouml, at `650b8872`).

| Fact | Value |
|---|---|
| Transpiler (`internal/j2go`) | 12,680 lines of Go; tree-sitter parse, own type attribution |
| Runtime (`rt`) | 106,135 lines: 67,595 generated data tables, 9,374 tests, about 29,000 hand-written; single goroutine |
| Input → output | 278,590 Java lines → 347,074 Go lines, one Go package |
| Parity | 12,449 of 12,550 golden cases match (lock file, not re-run) |

Probes: on PetClinic's sources plus its Spring AOT output it parses 218
files, then crashes with a nil dereference on the first call into a type
it has no model for. On spring-core (738 files, 122,983 lines) it stops
with `unmodelled catch type InaccessibleObjectException`.

## Class-load census (`petclinic-census.sh`)

Boot, nine GET requests (one an intentional 500), then stop. No write,
commit, rollback or message was exercised.

| Origin of loaded classes | Reflective run | With Spring AOT |
|---|---|---|
| Third-party libraries (94 jars) | 13,621 | 12,837 |
| JDK | 2,691 | 2,672 |
| Application (AOT adds generated classes) | 35 | 280 |
| Generated at run time | 3,374 | 3,439 |
| Total | 19,802 | 19,309 |

- Largest libraries by loaded classes: hibernate-core 4,098; byte-buddy
  916; h2 586; spring-data-jpa 558; hibernate-validator 514;
  jackson-databind 507.
- Run-time-generated classes, reflective run: 2,495 lambdas, 685
  method-handle forms, 181 dynamic proxies, 12 Hibernate/ByteBuddy.
- App source: 1,921 lines in 30 files.
- Spring AOT output: 193 Java files (10,324 lines), 258 class files, a
  reachability file with 1,094 reflection entries and 59 resource
  entries.
- Resident memory after the requests: 449 MB reflective, 417 MB AOT.

## Bean and seam census (`petclinic-seam.sh`)

| Measure | Value |
|---|---|
| Beans in the live context | 415 |
| of which the app's | 14 |
| configuration-class beans | 171 |
| properties beans | 40 |
| Conditions matched / not matched | 225 / 117 |
| Dispatcher-servlet mappings / servlet filters | 46 / 6 |
| Non-app types referenced by app classes (class-level `jdeps`) | 121 |
| of which JDK | 39 |
| of which framework | 82, about 30 of them annotations |

## Configuration-key census (`petclinic-keys.sh`)

| Measure | Value |
|---|---|
| Documented configuration keys on the classpath | 1,308 |
| by type | 334 boolean, 329 string, 168 number, 164 duration or size, 100 enum or object, 60 list, 55 map, 1 class, 97 other |
| Property-condition evaluations | 35 |
| Distinct keys they consult | 28 (22 boolean, 17 ending `.enabled`) |
| Condition evaluations by other kinds | bean 177, class 128, web application 27, available endpoint 26, and smaller specialised kinds |

The specialised kinds (endpoint exposure, cache type, threading,
management port, health indicators) also read configuration and are not
in the 28.

## Counterfactual boots (`petclinic-flip.sh`)

One key changed per boot; named classes loaded, compared with three
identical baseline boots. Lambdas and other anonymous generated classes
are excluded from the comparison.

| Change | Classes added | Classes removed |
|---|---|---|
| Three identical boots | 2 of 16,421 differ | |
| `spring.cache.type=simple` | 8 | 27 (Caffeine) |
| `management.server.port` set to a second port | 30 | 30 |
| `spring.threads.virtual.enabled=true` | 21 | 10 |
| `spring.jpa.open-in-view=false` | 0 | 0 |
| `logging.level.root=WARN` | 0 | 0 |
| Four pool, thread and timeout values | 1 (not identified) | 0 |

`spring.jpa.open-in-view` is consulted by a condition and changes which
bean exists, yet loads the same code.
