# Independent recheck of the web and JSON pack repairs (round 3)

Rechecked independently by Gemini 4 Neon against the nine findings from [rt-web-review-round3.md](rt-web-review-round3.md) (frozen commit `5f52606fb638f2bb2838e48ce1c72b799b68708f`).

- **Repaired tree checked:** `0fe49e7627debcb83327f16cbd60cbefda7bcac5` (`master`, detached locked worktree under `$(scratch-root)/jago-web-recheck`)
- **Toolchain:** Temurin 21, Gradle 9.9.3, Go `go1.27.4 darwin/arm64`, Python 3, `GOWORK=off`
- **Raw outputs:** [rt-web-repair-check/](rt-web-repair-check/)
- **Evidence policy:** All runtime results below are **measured** on loopback Spring Boot 3.5.16 and 4.0.2 JVMs beside the Go runtime or emitted binary; code/documentation references are marked **sourced**.

## Summary of the nine findings

| # | Finding | On frozen tree (`5f52606f`) | Now (`0fe49e76`) | Classification |
|---|---|---|---|---|
| 1 | Conditional GET (`same`, `weak`, `list`, `star`, `old-unmodified`) | `same`/`weak`/`list`: Spring 304 empty vs Go 200 `edition`; `star`: Spring 200 `edition` vs Go 304 empty; `old-unmodified`: Spring 412 empty vs Go 200 `edition` (both lines) | All five cases and all controls (`tag`, `old`, `new`) match Spring in status, headers, and body on both Boot 3.5.16 and 4.0.2 | **CLOSED** |
| 2 | Valid integral path variables (`fullwidth`, `arabic`, `thin-space`) | Spring 200 (`12`, `3`, `12`) vs Go 400 error body on all three (both lines) | All three return 200 (`12`, `3`, `12`) in both Spring and Go, alongside controls `ascii`, `plus`, `matrix`, `wrong-number` (both lines) | **CLOSED** |
| 3 | `spring.mandatory-file-encoding=US-ASCII` startup check | Spring exited 1; Go started and served 200 `edition` (both lines) | `US-ASCII`: Spring exits 1, Go exits 1 naming `spring.mandatory-file-encoding=US-ASCII` (both lines + emitted Boot 4.0.2 seed); `UTF-8`: both start and serve 200 `edition` (both lines) | **CLOSED** |
| 4 | Ordinary filter registered without dispatcher types | `/dispatch`: Spring 418 with one `X-R3-Dispatch: REQUEST` vs Go 418 with `REQUEST` and `ERROR` (both lines) | `/dispatch`: Spring 418 `[REQUEST]` and Go 418 `[REQUEST]`; `/error`: 500 `[REQUEST]` on both; `/advice`: 409 `review-9` on both; `TestFilterWrappers` (all 4 lines, 28 exchanges each) and `TestFilterRegistration` pass | **CLOSED** |
| 5 | Response framing on small JSON and error writes | `POST /invoice` and `GET /missing`: Tomcat `Transfer-Encoding: chunked` vs Go `Content-Length` (both lines) | Both `POST /invoice` and `GET /missing`, plus `body_transfer.py` (262,179 bytes fixed-length and chunked), return `Transfer-Encoding: chunked` (omitting `Content-Length`) on both Spring and Go (both lines); framing also documented in `rt/web/README.md` | **CLOSED** |
| 6 | Committed witnesses reproducing with the recorder & missing converter list | `default`/`errors` MVC dumps lacked `messageConverters`; `errors` JSON witness had 21 committed vs 26 fresh roots; `cascaded` flags flipped; missing converter list passed `ConverterRefusal` | All four `default`/`errors` `witness-mvc.json` and `witness-json.json` files reproduce byte-identically (8/6 converters; 26/26 roots); missing `messageConverters` is refused with exit 1 on both lines; `witness-validation.json` `cascaded` still flips on 1–2 properties per file and is now distinguished as unstable in `rt/web/README.md`; `TestWitnessesAreCurrent` passes | **CLOSED** |
| 7 | Production `MvcDump.mvc` omits custom converter | `MvcDump.mvc` omitted `messageConverters`; passing it to `service-v2` started Go and served 200 `edition` (both lines); emitter omitted converter check | `MvcDump.mvc` now records `messageConverters` (with `canWrite`/`canRead`); `service-v2` exits 1 naming `review3.Extra$ReviewConverter` with the custom converter and starts/serves 200 `edition` without it (both lines); emitter wires `mvc.ConverterPlan()` (sourced) | **CLOSED** |
| 8 | Emitted hybrid binary cannot forward `GET /env` assigned to Java | Boot 4.0.2 `seed-server`: `/greeting` 200 matched, `/env` returned 501 naming missing `web.Listen` | Boot 4.0.2 `seed-server`: `/greeting` 200 `{"text":"Hello, world!","length":13}` (`Transfer-Encoding: chunked`) and `/env` 200 `Hello` (`Content-Length: 5`), matching Spring on both | **CLOSED** |
| 9 | Emitted startup silently accepts map entries promised refused | Boot 4.0.2 `seed-server` started and served 200 for `spring.jackson.json.read.allow-single-quotes=true`, `spring.mvc.contentnegotiation.media-types.review=text/plain`, and `spring.mandatory-file-encoding=US-ASCII` | Boot 4.0.2 `seed-server` exits 1 naming each full property on all three assignments plus the `server.compression.enabled=true` control | **CLOSED** |

---

## Common setup (Findings 1–7)

All reviewer binaries and Spring Boot recorders were built from the unmodified sources in [docs/reviews/rt-web-round3/src](rt-web-round3/src) inside the locked worktree (`F=/Volumes/Storage/worktrees/jago-web-recheck`) with private Go, Gradle, and temp caches under `W=/Volumes/Storage/worktrees/jago-web-recheck-work`:

```sh
GOWORK=off go build -o "$W/bin/service-v2" "$R/src/service.go" "$R/src/extra.go"
GOWORK=off go build -o "$W/bin/mapper" "$R/src/mapper/main.go"
for v in 3.5.16 4.0.2; do
    gradle --no-daemon -p rt/web/testdata/recorder -PbootVersion="$v" \
        -PrecorderBuildDir="$W/app-$v" --project-cache-dir "$W/project-$v" installDist
    javac -parameters -cp "$W/app-$v/install/recorder/lib/*" -d "$W/classes/$v" \
        "$R/src/ReviewApp.java" "$R/src/Extra.java" "$R/src/Shapes.java"
done
```

All builds exited `0` with no source edits.

---

## Finding 1 — Conditional GET on `/entity`

- **Classification:** **CLOSED**
- **Commands:** `python3 "$R/src/compare.py" 3.5.16 base` and `python3 "$R/src/compare.py" 4.0.2 base` (both exited `0`)
- **Raw outputs:** [pairs-3.5.16.jsonl](rt-web-repair-check/pairs-3.5.16.jsonl), [pairs-4.0.2.jsonl](rt-web-repair-check/pairs-4.0.2.jsonl)
- **Measured values** (identical on both Boot 3.5.16 and Boot 4.0.2; excluding `Date`, `Connection`, `Keep-Alive`; Go sends canonical header casing `Etag` vs Tomcat `ETag`):

| Case | Request header on `GET /entity` | Spring (status, headers, body) | Go (status, headers, body) |
|---|---|---|---|
| `tag` (control) | `Accept: text/plain` | `200`, `ETag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `Content-Type: text/plain;charset=UTF-8`, `Content-Length: 7`, `edition` | `200`, `Etag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `Content-Type: text/plain;charset=UTF-8`, `Content-Length: 7`, `edition` |
| `same` | `If-None-Match: "rev,7"` | `304`, `ETag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` | `304`, `Etag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` |
| `weak` | `If-None-Match: W/"rev,7"` | `304`, `ETag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` | `304`, `Etag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` |
| `list` | `If-None-Match: "older", "rev,7"` | `304`, `ETag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` | `304`, `Etag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `""` |
| `star` | `If-None-Match: *` | `200`, `ETag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `Content-Type: application/json`, `Content-Length: 7`, `edition` | `200`, `Etag: "rev,7"`, `Last-Modified: Wed, 01 Jan 2020 00:00:00 GMT`, `Content-Type: application/json`, `Content-Length: 7`, `edition` |
| `old` (control) | `If-Modified-Since: Tue, 01 Jan 2019 00:00:00 GMT` | `200`, `Content-Length: 7`, `edition` | `200`, `Content-Length: 7`, `edition` |
| `new` (control) | `If-Modified-Since: Fri, 01 Jan 2021 00:00:00 GMT` | `304`, `""` | `304`, `""` |
| `old-unmodified` | `If-Unmodified-Since: Tue, 01 Jan 2019 00:00:00 GMT` | `412`, `Content-Length: 0`, `""` | `412`, `Content-Length: 0`, `""` |

Across all 42 baseline requests on both Boot 3.5.16 and Boot 4.0.2, 0 differences were observed after masking clocks and session IDs.

---

## Finding 2 — Valid integral path variables on `/number/{id}`

- **Classification:** **CLOSED**
- **Commands:** `python3 "$R/src/compare.py" 3.5.16 base` and `python3 "$R/src/compare.py" 4.0.2 base`
- **Raw outputs:** [pairs-3.5.16.jsonl](rt-web-repair-check/pairs-3.5.16.jsonl), [pairs-4.0.2.jsonl](rt-web-repair-check/pairs-4.0.2.jsonl)
- **Measured values** (identical on both Boot 3.5.16 and Boot 4.0.2):

| Case | Path | Spring (status, body) | Go (status, body) |
|---|---|---|---|
| `fullwidth` | `/number/%EF%BC%91%EF%BC%92` | `200`, `12` | `200`, `12` |
| `arabic` | `/number/%D9%A3` | `200`, `3` | `200`, `3` |
| `thin-space` | `/number/1%E2%80%832` | `200`, `12` | `200`, `12` |
| `ascii` (control) | `/number/27` | `200`, `27` | `200`, `27` |
| `plus` (control) | `/number/+42` | `200`, `42` | `200`, `42` |
| `matrix` (control) | `/number/14;m=2` | `200`, `14` | `200`, `14` |
| `wrong-number` (control) | `/number/no` | `400`, Boot JSON error body | `400`, matching Boot JSON error body |

---

## Finding 3 — `spring.mandatory-file-encoding` startup check

- **Classification:** **CLOSED**
- **Commands:** `PYTHONPATH="$R/src"` calling `compare.run(v, prop, False)` for `v` in `3.5.16`, `4.0.2` and `prop` in `spring.mandatory-file-encoding=US-ASCII`, `spring.mandatory-file-encoding=UTF-8` (with `-Dfile.encoding=UTF-8`); also confirmed on the emitted Boot 4.0.2 binary via `seed_properties.py`.
- **Raw outputs:** [mandatory-file-encoding.json](rt-web-repair-check/mandatory-file-encoding.json), [seed-properties.json](rt-web-repair-check/seed-properties.json)
- **Measured values:**

| Boot line | Property | Spring exit / response | Go exit / response |
|---|---|---|---|
| 3.5.16 | `spring.mandatory-file-encoding=US-ASCII` | Exit `1` (`FileEncodingApplicationListener`: `'UTF-8'` should be `'US-ASCII'`) | Exit `1` (`web: not implemented: spring.mandatory-file-encoding=US-ASCII: ... only UTF-8 is accepted`) |
| 3.5.16 | `spring.mandatory-file-encoding=UTF-8` | Started (`None`); `GET /entity` → `200`, `edition` | Started (`None`); `GET /entity` → `200`, `edition` |
| 4.0.2 | `spring.mandatory-file-encoding=US-ASCII` | Exit `1` (`FileEncodingApplicationListener`: desired encoding `US-ASCII`) | Exit `1` (`web: not implemented: spring.mandatory-file-encoding=US-ASCII: ... only UTF-8 is accepted`) |
| 4.0.2 | `spring.mandatory-file-encoding=UTF-8` | Started (`None`); `GET /entity` → `200`, `edition` | Started (`None`); `GET /entity` → `200`, `edition` |
| 4.0.2 (emitted seed) | `spring.mandatory-file-encoding=US-ASCII` | Exit `1` (`FileEncodingApplicationListener`) | Exit `1` (`jago: refusing to start: web: not implemented: spring.mandatory-file-encoding=US-ASCII: ...`) |

---

## Finding 4 — Ordinary filter registered without dispatcher types

- **Classification:** **CLOSED**
- **Commands:**
  - `python3 "$R/src/extra.py"` (completed `extra` and `converter` profiles on 3.5.16 and 4.0.2; exited `1` only later on `extra,ratchet`, see "What was not rerun")
  - `GOWORK=off go test -p 1 -count=1 -v ./rt/web/webjava -run '^(TestFilterWrappers|TestFilterRegistration)$'` (exited `0`)
- **Raw outputs:** [extra-3.5.16.json](rt-web-repair-check/extra-3.5.16.json), [extra-4.0.2.json](rt-web-repair-check/extra-4.0.2.json), [webjava-filters.log](rt-web-repair-check/webjava-filters.log)
- **Measured values:**

| Boot line | Path | Spring (status, `X-R3-Dispatch`, body) | Go (status, `X-R3-Dispatch`, body) |
|---|---|---|---|
| 3.5.16 | `GET /dispatch` | `418`, `["REQUEST"]`, JSON error (`"status":418,"error":"I'm a teapot","message":"edition","path":"/dispatch"`) | `418`, `["REQUEST"]`, matching JSON error |
| 3.5.16 | `GET /advice` | `409`, `[]`, `review-9` | `409`, `[]`, `review-9` |
| 3.5.16 | `GET /error` | `500`, `["REQUEST"]`, JSON error (`"status":999,"error":"None","message":"No message available"`) | `500`, `["REQUEST"]`, matching JSON error |
| 4.0.2 | `GET /dispatch` | `418`, `["REQUEST"]`, JSON error (`"status":418,"error":"I'm a teapot","message":"edition","path":"/dispatch"`) | `418`, `["REQUEST"]`, matching JSON error |
| 4.0.2 | `GET /advice` | `409`, `[]`, `review-9` | `409`, `[]`, `review-9` |
| 4.0.2 | `GET /error` | `500`, `["REQUEST"]`, JSON error (`"status":999,"error":"None","message":"No message available"`) | `500`, `["REQUEST"]`, matching JSON error |

Recorded wrapper profiles (`webjava-filters.log`): `TestFilterWrappers` passed on `boot-3.5`, `boot-4.0`, `boot-4.1`, and `boot-4.2` (28 exchanges each, 0 differ), and `TestFilterRegistration` passed.

---

## Finding 5 — Response framing on JSON and error writes

- **Classification:** **CLOSED**
- **Commands:**
  - `python3 "$R/src/compare.py" 3.5.16 base` and `python3 "$R/src/compare.py" 4.0.2 base` (exited `0`)
  - `python3 "$R/src/body_transfer.py"` (exited `0`)
- **Raw outputs:** [pairs-3.5.16.jsonl](rt-web-repair-check/pairs-3.5.16.jsonl), [pairs-4.0.2.jsonl](rt-web-repair-check/pairs-4.0.2.jsonl), [large-3.5.16.json](rt-web-repair-check/large-3.5.16.json), [large-4.0.2.json](rt-web-repair-check/large-4.0.2.json)
- **Measured values** (identical framing on both Boot 3.5.16 and Boot 4.0.2):

| Case | Spring (status, framing headers, body) | Go (status, framing headers, body) |
|---|---|---|
| `POST /invoice` (`{"unitPrice":123.400,"batchNumber":9}`) | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked` (no `Content-Length`), `{"unitPrice":"123.400","batchNumber":9}` | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked` (no `Content-Length`), `{"unitPrice":"123.400","batchNumber":9}` |
| `GET /missing` | `404`, `Content-Type: application/json`, `Transfer-Encoding: chunked` (no `Content-Length`), Boot 404 JSON body | `404`, `Content-Type: application/json`, `Transfer-Encoding: chunked` (no `Content-Length`), matching Boot 404 JSON body |
| `body_transfer.py` fixed-length (262,179 bytes) | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"unitPrice":"12.30","batchNumber":5}` | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"unitPrice":"12.30","batchNumber":5}` |
| `body_transfer.py` chunked (262,179 bytes, 2,048-byte chunks) | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"unitPrice":"12.30","batchNumber":5}` | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"unitPrice":"12.30","batchNumber":5}` |

**Sourced:** [rt/web/README.md](../../rt/web/README.md) (lines 53–56 and 426–444) also documents response framing explicitly and records framing on every exchange.

---

## Finding 6 — Committed witnesses reproducing with the recorder and missing converter list

- **Classification:** **CLOSED**
- **Commands:**
  - `GOWORK=off go build -o "$W/bin/record" ./rt/web/internal/record`
  - `"$W/bin/record" -lib "$W/app-$v/install/recorder/lib" -web "$W/f6/web/testdata" -json "$W/f6/json/testdata" -profiles default,errors` for `v` in `3.5.16`, `4.0.2` (both exited `0`, 2,762 exchanges/cases each)
  - Comparison of freshly recorded `witness-mvc.json`, `witness-json.json`, and `witness-validation.json` against committed files in `rt/web/testdata/fixtures/boot-{3.5,4.0}/{default,errors}/`, plus testing `service-v2` with a `messageConverters`-stripped dump
  - `python3 "$R/src/extra.py"` (`converter` profile on 3.5.16 and 4.0.2)
  - `GOWORK=off go test -p 1 -count=1 -v ./rt/web -run '^TestWitnessesAreCurrent$'` (exited `0`)
- **Raw outputs:** [finding6-witness-repro.json](rt-web-repair-check/finding6-witness-repro.json), [converter-3.5.16.json](rt-web-repair-check/converter-3.5.16.json), [converter-4.0.2.json](rt-web-repair-check/converter-4.0.2.json), [witnesses-current.log](rt-web-repair-check/witnesses-current.log)
- **Measured values:**
  - **MVC and JSON witnesses (`default` and `errors`, both lines):** All four `witness-mvc.json` files (8 converters on Boot 3.5, 6 on Boot 4.0) and all four `witness-json.json` files (26 roots committed, 26 fresh) are **byte-identical** (`byteEqual=True`, `diffs=0`) between committed and fresh recordings. Across all 283 committed `witness-mvc.json` files in `rt/web/testdata/fixtures`, 283/283 include `messageConverters`.
  - **Validation witnesses (`witness-validation.json`):** `cascaded` flags still vary between runs on 1–2 properties per file:
    - `boot-3.5/default`: `recorder.pilot.PartDto.notes.cascaded` (`committed=False`, `fresh=True`)
    - `boot-3.5/errors`: `PartDto.notes.cascaded` (`False` → `True`), `ThingDto.parts.cascaded` (`True` → `False`)
    - `boot-4.0/default`: `PartDto.notes.cascaded` (`False` → `True`), `ThingDto.parts.cascaded` (`True` → `False`)
    - `boot-4.0/errors`: `ThingDto.parts.cascaded` (`False` → `True`)
    - **Sourced:** [rt/web/README.md](../../rt/web/README.md) (lines 741–748) now explicitly distinguishes `cascaded` and constraint reflection order as unstable witness fields that the pack's answers do not depend on. `TestWitnessesAreCurrent` passes (`PASS`, 0.97s).
  - **Custom converter refusal (`converter` profile, `extra.py`):** Spring serves `200, edition` on both lines; Go exits `1` on both lines with `web: not implemented: the message converter review3.Extra$ReviewConverter (media types text/plain, */*): a request that accepts them would be answered by it, and not by this pack`.
  - **Missing converter inventory:** Stripping `messageConverters` from the dump and passing it to `service-v2` now exits `1` on both Boot 3.5.16 and Boot 4.0.2 with `web: not implemented: the MVC dump does not list the application's message converters, so it cannot be shown that they are the ones this pack models (re-record the witness)`.

---

## Finding 7 — Production MVC witness (`jago.witness.MvcDump.mvc`) and custom converter

- **Classification:** **CLOSED**
- **Commands:**
  - `python3 "$R/src/production_witness.py"` (unmodified, with `--spring.profiles.active=converter`; exited `0`)
  - Control run without custom converter using companion `ProductionWitnessDefault.java` (invoking `MvcDump.mvc(ctx, new MvcDump.Needs())` on `ReviewApp` with no active profile) on Boot 3.5.16 and 4.0.2 (exited `0`)
- **Raw outputs:** [production-witness-3.5.16.json](rt-web-repair-check/production-witness-3.5.16.json), [production-witness-4.0.2.json](rt-web-repair-check/production-witness-4.0.2.json), [production-mvc-3.5.16.json](rt-web-repair-check/production-mvc-3.5.16.json), [production-mvc-4.0.2.json](rt-web-repair-check/production-mvc-4.0.2.json), [production-witness-default-3.5.16.json](rt-web-repair-check/production-witness-default-3.5.16.json), [production-witness-default-4.0.2.json](rt-web-repair-check/production-witness-default-4.0.2.json)
- **Measured values:**

| Boot line | Profile | `MvcDump.mvc` keys | `service-v2` exit / response |
|---|---|---|---|
| 3.5.16 | `converter` (with `review3.Extra$ReviewConverter`) | `[format, routes, controllers, controllerTypes, advice, exceptionTypes, messageConverters]` (lists `review3.Extra$ReviewConverter` with `mediaTypes`, `canWrite`, `canRead`) | Exit `1` (`web: not implemented: the message converter review3.Extra$ReviewConverter (media types text/plain, */*)...`) |
| 4.0.2 | `converter` (with `review3.Extra$ReviewConverter`) | `[format, routes, controllers, controllerTypes, advice, exceptionTypes, messageConverters]` (lists `review3.Extra$ReviewConverter` with `mediaTypes`, `canWrite`, `canRead`) | Exit `1` (`web: not implemented: the message converter review3.Extra$ReviewConverter (media types text/plain, */*)...`) |
| 3.5.16 | default (control, no custom converter) | `[format, routes, controllers, controllerTypes, advice, exceptionTypes, messageConverters]` (default Boot converters only) | Started (`None`); `GET /entity` → `200`, `edition` |
| 4.0.2 | default (control, no custom converter) | `[format, routes, controllers, controllerTypes, advice, exceptionTypes, messageConverters]` (default Boot converters only) | Started (`None`); `GET /entity` → `200`, `edition` |

**Sourced:** [internal/gen/emit.go](../../internal/gen/emit.go) (lines 670–676) now passes `mvc.ConverterPlan()` into `wcfg.Converters` at startup (refusing facts missing `messageConverters` and routing requests an unmodelled converter may serve to Java, or refusing them by name without an upstream).

---

## Finding 8 — Emitted hybrid binary forwarding `GET /env` to Java

- **Classification:** **CLOSED**
- **Commands:**
  - `PATH="$W/bin:$PATH" GOWORK=off go test -p 1 -vet=off -count=1 -timeout 30m -v -overlay "$W/seed-overlay.json" ./internal/build -run '^TestReviewRuntimeEntry$'` (exited `0`; lane assignments: `GET /env java`, `GET /greeting go`)
  - `python3 "$R/src/seed.py"` (exited `0`)
- **Raw outputs:** [seed-build.log](rt-web-repair-check/seed-build.log), [seed-http.json](rt-web-repair-check/seed-http.json)
- **Measured values (Boot 4.0.2):**

| Path | Lane | Spring (status, headers, body) | Emitted `seed-server` (status, headers, body) |
|---|---|---|---|
| `GET /greeting` | `go` | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"text":"Hello, world!","length":13}` | `200`, `Content-Type: application/json`, `Transfer-Encoding: chunked`, `{"text":"Hello, world!","length":13}` |
| `GET /env` | `java` | `200`, `Content-Type: application/json`, `Content-Length: 5`, `Hello` | `200`, `Content-Type: application/json`, `Content-Length: 5`, `Hello` |

**Sourced:** [internal/gen/emit.go](../../internal/gen/emit.go) (line 714) now calls `srv.Serve(web.Listen(ln))`.

---

## Finding 9 — Emitted startup refusing map-shaped properties

- **Classification:** **CLOSED**
- **Commands:** `python3 "$R/src/seed_properties.py"` (exited `0`)
- **Raw outputs:** [seed-properties.json](rt-web-repair-check/seed-properties.json)
- **Measured values (Boot 4.0.2 emitted `seed-server` vs `seed.jar`):**

| Property | Spring exit / response | Emitted `seed-server` exit / diagnostic |
|---|---|---|
| `spring.jackson.json.read.allow-single-quotes=true` | Started (`None`); `GET /greeting` → `200`, `{"text":"Hello, world!","length":13}` | Exit `1`: `jago: refusing to start: web: not implemented: spring.jackson.json.read.allow-single-quotes=true: JsonReadFeature settings change what the parser accepts, and the witness does not record them (jp-json-read: the dump is the baseline's)` |
| `spring.mvc.contentnegotiation.media-types.review=text/plain` | Started (`None`); `GET /greeting` → `200`, `{"text":"Hello, world!","length":13}` | Exit `1`: `jago: refusing to start: web: not implemented: spring.mvc.contentnegotiation.media-types.review=text/plain: content negotiation by parameter, default types and media type mappings are not implemented` |
| `spring.mandatory-file-encoding=US-ASCII` | Exit `1` (`FileEncodingApplicationListener`) | Exit `1`: `jago: refusing to start: web: not implemented: spring.mandatory-file-encoding=US-ASCII: Spring stops at startup unless the JVM's default charset is the one named ... only UTF-8 is accepted` |
| `server.compression.enabled=true` (control) | Started (`None`); `GET /greeting` → `200`, `Vary: accept-encoding`, `{"text":"Hello, world!","length":13}` | Exit `1`: `jago: refusing to start: web: not implemented: server.compression.enabled=true: response compression (Tomcat gzips a response and adds Vary: accept-encoding; recorded in the compress profile) is not implemented` |

**Sourced:** [internal/gen/emit.go](../../internal/gen/emit.go) (line 644) now passes `&web.PropertySource{Get: env.Get, Keys: env.Keys}` to `web.ConfigFromSource`.

---

## Changes made to the reviewer's files

**None.** Every file copied from `docs/reviews/rt-web-round3/src/` (`service.go`, `extra.go`, `mapper/main.go`, `ReviewApp.java`, `Extra.java`, `Shapes.java`, `compare.py`, `extra.py`, `body_transfer.py`, `ProductionWitness.java`, `production_witness.py`, `seed_test.go.txt`, `seed.py`, `seed_properties.py`) compiled and ran unmodified.

Two small scratch-only helper drivers were run alongside them for controls requested by Findings 3, 6, and 7:
- An inline Python snippet invoking `compare.run(v, prop, False)` for `spring.mandatory-file-encoding=US-ASCII` and `UTF-8` on 3.5.16 and 4.0.2 (Finding 3).
- An inline Python snippet comparing freshly recorded `default`/`errors` witnesses against committed files and testing a `messageConverters`-stripped dump against `service-v2` (Finding 6).
- A scratch companion class `ProductionWitnessDefault.java` identical to `ProductionWitness.java` without `--spring.profiles.active=converter` to exercise the no-custom-converter control (Finding 7).

---

## What was not rerun

Per the task scope:
- The full property sweep (`compare.py` without `base`, `property_results.py`, `classify_test.go.txt`) and `json_edges.py` were not rerun; only the baseline runs and the Finding 3 / Finding 9 properties were run.
- The "Recorder and fresh generators" section (fresh-seed HTTP/JSON generators, full multi-profile re-recording, proxy re-recording) was not rerun, except for re-recording `default` and `errors` on Boot 3.5.16 and 4.0.2 for Finding 6.
- The "Previous reviewers' probes" section (round-1/round-2 harnesses, security matrices) was not rerun.
- Within `extra.py`, the third Boot 4.0.2 profile (`extra,ratchet`, belonging to Section F rather than Findings 1–9) aborted with `FileNotFoundError: .../rt/json/testdata/jackson3-wording.txt` because that file is no longer present on `master`; all four Finding 4 and Finding 6 profiles (`extra` and `converter` on both 3.5.16 and 4.0.2) completed before it.
