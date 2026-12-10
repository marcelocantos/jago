# Review of rt/web and rt/json, round 2

Reviewer: Grok 4.7, independent of the authors (Claude Fable 5.2 and, for the rework, Claude Sonnet 5.5). Round 1 was also reviewed by a Grok 4.7 session; this report does not reuse that session.

Piece: commit `eb6bce8d` (`rt/web: README and DECISIONS for the repairs`), frozen worktree `jago-review-web-r2g`. The main checkout was left for other agents except `docs/reviews/`. JDK 21 is Temurin at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. Gradle is 9.9.3. Every Go command uses `GOWORK=off`.

Verdict: **in progress**. Sections below are filled as each step is measured.

## What was run

### 1. Maker suite

Measured. cv job 1267, label `review-web-r2`, exit 0, 2026-12-10 18:21:37–18:24:33, in the frozen worktree:

```
GOWORK=off go vet ./rt/web/... ./rt/json/... && GOWORK=off go test -count=1 ./rt/web/... ./rt/json/...
```

`go vet` produced no output. Tests:

| Package | Result |
|---|---|
| `rt/web` | ok, 98.687s |
| `rt/web/webjava` | ok, 73.024s |
| `rt/json` | ok, 1.748s |
| `rt/json/witness` | ok, 0.580s |

This is the maker's suite, not this review's oracle.

The Boot 3.5.16 recorder `installDist` finished inside cv job 1282 (`review-web-r2-gradle`): 41 jars under `/Volumes/Storage/worktrees/jago-review-web-r2g-build/recorder-3.5.16/install/recorder/lib`. The same job is still building Boot 4.0.2 (`recorder-4.0.2` has `classes`, `generated` and `tmp`; the install lib is not there yet). No second Gradle was started on `rt/web/testdata/recorder`.

The first re-record, cv job 1375, missed the driver's five-minute start on `views` and `viewadvice` while `vm.loadavg` was above 800, and was cancelled. cvd then stopped accepting `cv -d` (the client deadline fired before a job id came back). The same recorder command was run directly, still `GOWORK=off go run ./rt/web/internal/record` against the 3.5.16 lib, profiles `views,viewadvice,bodyadvice,async,rvbind,rvjson,container,headerlimit,errcfg,reasons,removed,compress,latin,whitelabel,jackson-zone`, writing to `/Volumes/Storage/worktrees/jago-review-web-r2g-record35`. It exited 0: `recorded 212 exchanges and cases over 15 profiles`. The HTTP fixture files hold 211 exchanges. Detail is in [docs/reviews/rt-web-round2/results/rerecord-3.5.txt](docs/reviews/rt-web-round2/results/rerecord-3.5.txt).

Measured against the committed fixtures, both lines, after ISO-8601 timestamps, the whitelabel page's `created` date, and gzip bodies are normalised: every exchange matches. `compress` on Boot 3.5 exchange 6 is gzip of the same 404 JSON apart from the timestamp. `witness-validation.json` does not match on either line: `PartDto.notes.cascaded` and `ThingDto.parts.cascaded` flip between recordings. The recorder writes Hibernate Validator's `isCascaded()` (`Witness.java`). Those flips do not change the HTTP exchanges in this sample. Boot 4 skipped `jackson-zone` (the profile is marked Boot 3). Detail: [rerecord-3.5.txt](docs/reviews/rt-web-round2/results/rerecord-3.5.txt), [rerecord-4.0.txt](docs/reviews/rt-web-round2/results/rerecord-4.0.txt). The review application build, cv job 1376, has not produced a jar.

### 2. Round 1 harness, recounted

Two runs of `docs/reviews/rt-web/harness`, both from the frozen worktree, output under `docs/reviews/rt-web-round2/results/`. The worktree copies of `harness/build.go`, `harness/replay.go` and `rt/web/webtest/adapter.go` were edited so the recount could finish. Those edits are not in the main checkout and are not the pack.

Unmodified `Advice()` (cv job 1281) panics the process. The recovered run calls `AdviceChecked` and records one named refusal per profile, then stops that profile. The stripped run drops advice and handler methods whose `ReturnRefusal` fails, and calls `App.Register` instead of `App.Handle`, so one refused route does not abort later routes. The 404-versus-500 rows below are that instrument: Spring still has the view-name advice (404, unresolved view) and the Go side had it removed (the handler throws, 500). They are not a pack mismatch. The pack's own behaviour on those applications is the named refusal in the first table.

Unstripped, every profile, both lines: 0 exchanges, 0 disagreements, 1 named refusal.

| Profile | Boot 3.5 refusal | Boot 4.0 refusal |
|---|---|---|
| compress | `server.compression.enabled=true` | same |
| ctx, default, errors, onparam, problem | `HighAdvice.onState` returns `String` without `@ResponseBody` | same |
| jackson-zone | `SerializationFeature.WRITE_DATES_WITH_ZONE_ID` | no fixture directory |
| latin | `server.servlet.encoding.charset=ISO-8859-1` | the advice refusal, not the charset (Boot 4's metadata marks that name deprecation error) |

Stripped recount beside round 1. "Inst" is the 404-versus-500 instrument. "Real" is a status or header difference on an exchange the instrument did not cause. Round 1's disagree column is copied from `docs/reviews/rt-web-review.md`.

| Profile | Boot 3.5 exch. | R1 disagree | R2 inst | R2 real | Boot 4.0 exch. | R1 disagree | R2 inst | R2 real |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| compress | 0 | 3 | 0 | 0 | 0 | 3 | 0 | 0 |
| ctx | 7 | 0 | 0 | 0 | 7 | 0 | 0 | 0 |
| default | 750 | 14 | 13 | 4 | 750 | 17 | 13 | 4 |
| errors | 403 | 12 | 11 | 0 | 403 | 15 | 11 | 0 |
| jackson-zone | 0 | 0 | 0 | 0 | not recorded | — | — | — |
| latin | 0 | 6 | 0 | 0 | 7 | 0 | 0 | 0 |
| onparam | 67 | 10 | 10 | 0 | 67 | 13 | 10 | 0 |
| problem | 403 | 11 | 11 | 0 | 403 | 11 | 11 | 0 |

The four real rows are the same on both lines, all `POST /rv/route/c`:

- `routing.txt:250`: Spring 200 body `xml`; Go 415, `Accept: application/json, text/plain`. The XML mapping `RouteController.consXml` is refused by name (`no XML message converter`) and then not registered, so the request hits a sibling that does not produce XML.
- `routing.txt:262`, `:310`, `:321`: both 415, but Spring's `Accept` is `application/xml, application/json, text/plain` (Boot 4 swaps xml and json) and Go's `Accept` drops `application/xml`.

`bind.txt:128 GET /rv/bind/path/named/abc` is a send error (`unexpected EOF`) because the harness stub panics `review stub review.web.BindController.pathNamed`. That is the harness, not the pack. It is recorded on default, errors and problem for both lines.

ctx on both lines still matches on the 7 exchanges that ran (round 1 was 7 and 0). Sixteen methods were refused by name at registration, including beans with no constructor function (`review.dto.Form`, `review.dto.Item`, `review.dto.Pair`, `review.json.Node`), `char`, `OffsetDateTime`, a `java.time` parameter without `@DateTimeFormat`, `@DateTimeFormat` by style, an unbound `Item` parameter, and the XML route.

Boot 4 latin ran all 7 exchanges with 0 disagreements after the advice was dropped. The old `server.servlet.encoding.charset` was not refused. In the property sample it is classed harmless because its deprecation level is error. Whether Boot 4 ignores it is the metadata's claim; the 7 exchanges match the committed fixture, which round 1 also found matched. Judgement, not a new recording: both sides are serving the fixture's bytes.

## Round 1 items

Verdicts that already have a measurement are marked. Two fresh variations, required for a FIXED claim, are still open where the cell says so. The case list for those variations is in `PRE_RUN.md`.

| Item | Verdict so far | Evidence |
|---|---|---|
| 1. `String` advice or handler without `@ResponseBody` | REFUSED BY NAME. Fair under the architect's ruling. | Unstripped `AdviceChecked` names `HighAdvice.onState` on every profile that gets past configuration. Stripped notes name six advice methods: `HighAdvice.onState`, `AnnAdvice.onAnn`, `TypeAdvice.onType`, `PkgAdvice.onPkg`, `LowAdvice.onState`, `BroadAdvice.onAny`. A handler `String` return and a `@ResponseBody` `String` that still writes the body are not yet re-requested. |
| 2. Bean field initialisers read from `{}` | Not yet run against Spring. | Registration of `BodyController.cycle` and the `Form` bodies is refused `no accessor for the default constructor`. That is the constructor-function rule, not a measurement that a constructor keeps `alpha=a`. |
| 3. Self-reference overflows the stack | Not yet run. | No `TestCycle` in `rt/json`. The cycle route is refused at read for lack of a constructor, which does not exercise the write. |
| 4. Boot 4 reason phrase for 422 | FIXED. | Fresh `reasons` on both lines matches the committed fixture. Boot 3.5 JSON `error` is `Unprocessable Entity`. Boot 4 is `Unprocessable Content`, including `?reason=nope`. Two further Boot 4 requests, not in the fixture: `?reason=custom-phrase` still JSON `Unprocessable Content`, and `Accept: text/html` whitelabel `type=Unprocessable Content`. Tomcat's status line is `HTTP/1.1 422 ` with no phrase. The maker suite, which compares Go to these fixtures, passed. `tomcatErrorPage` still titles a container error with `net/http.StatusText` (`Unprocessable Entity`); that page is not what Boot's 422 body uses. |
| 5. Compression and charset accepted and ignored | REFUSED BY NAME where the name is still bound. | compress, both lines: `server.compression.enabled=true` refused, with the sentence about gzip and `Vary`. Boot 3.5 latin: `server.servlet.encoding.charset=ISO-8859-1` refused. Boot 4 latin: the old name is not refused (deprecation error). The live Boot 4 name `spring.servlet.encoding.enabled` is in the refused sample. The 15 refused names were also refused through rt/config CLI, environment variable and YAML (below). |
| 6. 9000-byte header | Not yet re-measured. | `server.max-http-request-header-size` is classed honoured with evidence `headerlimit`. The fixture and a live Tomcat comparison are not yet re-run. |
| 7. Proxy rewrites the exchange | Round 1's four byte bugs look fixed. Four new defects, below. | `docs/reviews/rt-web-round2/results/proxy.json`, raw echo upstream. |

Round 1's silent-acceptance list, from the property rules and the sample, not yet from a live request that tries to change the answer:

| Property | Where it landed |
|---|---|
| `server.compression.enabled` and mime-types | refused by name (measured, both lines, three binding forms for `enabled`) |
| `server.compression.min-response-size` | harmless, reason "inert while enabled is refused". Not yet falsified. |
| `server.servlet.encoding.charset` | refused on Boot 3.5 (measured). Boot 4: harmless, deprecation error. |
| `server.tomcat.max-http-form-post-size`, `max-swallow-size` | `max-swallow-size` is refused in the Boot 3.5 sample. The form-post size was not in the 60. |
| `spring.mvc.format.date` / `date-time` | `date-time` is harmless in the Boot 4 sample, reason that a `java.time` parameter without `@DateTimeFormat` is refused. The stripped replay does refuse `BindController.pathPlain` by that name. |
| `spring.jackson.serialization.write-dates-as-timestamps`, `default-property-inclusion` | classed honoured via the `spring.jackson.` witness rule. Effect not yet re-recorded. `write-dates-with-zone-id` is refused by `json.NewMapper` (measured, jackson-zone). |
| `spring.mvc.hiddenmethod.filter.enabled` | refused in the Boot 4 sample. |
| `spring.mvc.async.request-timeout` | harmless in the Boot 4 sample, reason that async returns are refused. Not yet fired on a handler. |
| `spring.mvc.log-resolved-exception` | harmless, reason "the response is the same". Not yet falsified. |
| `spring.web.locale` | refused by name (measured, Boot 3.5 sample, three binding forms). |

`server.tomcat.connection-timeout` is classed harmless with the reason "when an idle connection is dropped". That reason describes an observable change. The proxy probe P09 left a stalled upstream for 3 seconds and got neither a response nor an error. Whether Tomcat drops that connection when the property changes is not yet recorded. If it does, this row is a silent acceptance and the harmless reason is not a reason.

Jackson properties whose metadata deprecation is `error` are still classed honoured. `classify` in `rt/web/properties.go` returns `classHonoured` before the deprecation override. Counted from `properties_table.go`: `spring.jackson.joda-date-time-format` on both lines, and on Boot 4 also `spring.jackson.generator`, `parser`, `read` and `write`. Boot's binder ignores a deprecation-error property. Classing it honoured skips the harmless branch the same function uses for every other removed property. Whether setting one changes a response, or makes `NewMapper` refuse an application Boot still starts, is not yet run.

## Property audit

Measured in the frozen worktree with `TestRound2PropertyAudit` (`docs/reviews/rt-web-round2/propaudit/audit_test.go`, `//go:build ignore`, copied into `rt/web` without that line for the run, then deleted). `GOWORK=off go test -count=1 -run TestRound2PropertyAudit ./rt/web/` passed in 0.368s. Output: `results/properties.json`.

Rule, written in `PRE_RUN.md` before the run: sort the bindable names; take 60 indices `floor(k*(n-1)/59)` for k in 0..59, skipping ahead on a collision. The same index rule over the honoured subset and the harmless subset picks 15 each.

| Line | Bindable | Honoured | Harmless | Refused | Unclassified | Shadowed |
|---|---:|---:|---:|---:|---|---|
| Boot 3.5 | 320 | 24 | 133 | 163 | none | none |
| Boot 4.0 | 280 | 35 | 123 | 122 | none | none |

Every bindable name in that run was in exactly one class. No longer rule of a different class was shadowed. That is a classification check, not a check that the class is true.

Binding forms for the 15 refused names, both lines (`bindprobe`, `results/bind.json`): 90 rows, all `kind=refused`. Forms were rt/config CLI `--name=jago-review-value`, the environment variable (upper case, `.` and `-` to `_`), and a nested `application.yaml`. Each error names the canonical property and the value. Example, all three forms: `web: not implemented: server.compression.enabled=jago-review-value: response compression ... is not implemented`.

The 15 honoured-effect recordings and the 15 harmless falsification attempts have not been run. They need the recorder.

## Proxy captures

Measured. `docs/reviews/rt-web-round2/proxyprobe` (`//go:build jagoreview`) against `web.New` with an upstream, on a real `http.Server` so hijack works. Raw echo upstream records the bytes it received; the client records the bytes returned. Boot line 3.5. `results/proxy.json`, 25 cases.

Round 1's bugs, on these captures: no `Accept-Encoding` added, `Connection`, `Keep-Alive`, `Te`, `Upgrade` and `Proxy-Authorization` forwarded, status 299 keeps `Whatever It Says` and the body, no `Date` and no `Content-Type` added. `Host: app.test:9` forwarded. Client `X-Forwarded-*` forwarded and none added when the client sent none. Chunked request and response trailers preserved. `Expect: 100-continue` holds the body (417 does not send it). WebSocket 101 carries both directions. A close-delimited body is returned without a `Content-Length` added. A reset mid-body returns the partial body. A 300 KB body is streamed (the upstream saw the head before the rest). `HEAD` has no body. 103 then 200, 204 without the illegal body, 304 with `ETag`, HTTP/1.0 status line, absolute-form target and an HTTP/1.0 request line are forwarded.

Defects, measured:

- P01. A non-chunked request's `Trailer: X-Trail` is dropped. `requestHead` skips `Trailer` and writes it back only from `Request.Trailer`, which Go does not fill unless the body was chunked. The README says `Trailer` is forwarded. This is not the declared header-order residue. P04 shows a chunked request's trailers do survive, so the loss is specific to a declared trailer on a request with `Content-Length`.
- P01b. `Content-Length: 0004` is rewritten as `Content-Length: 4` (`fmt` of the parsed length). Header value whitespace is trimmed; the README lists that as Go's server, so the spacing half is declared residue. The padded length is not.
- P18. Two pipelined GETs: the upstream saw one request and the client got only the first response. Judgement, not yet separated from `net/http.Server`: the server may not be presenting the second request to the proxy. The capture shows the loss. It does not by itself prove `proxy.go` ate the second request.
- P09. A stalled upstream produces no bytes and no error within 3 seconds. There is no read deadline after the 10 second dial. `server.tomcat.connection-timeout` is classed harmless.

P13c dropping a body on 204 is what `statusAllowsBody` does, and it matches the usual HTTP rule. It is named here because the upstream did write a body and the client did not receive it.

Declared residue, confirmed on these captures and not counted as new defects: request header names are canonical and sorted (P01's `Accept-Encoding` before `Connection`).

`GetRemoteAddr` on a converted request still returns the real client. The proxy adds no `X-Forwarded-*`. The properties that would make a proxied Java service see the forwarded address (`server.tomcat.remoteip.*`, `server.forward-headers-strategy`) are refused. A direct comparison of remote address, scheme and a redirect built by Java, with and without the proxy, has not been recorded.

## New material

The case list was written to [docs/reviews/rt-web-round2/PRE_RUN.md](docs/reviews/rt-web-round2/PRE_RUN.md) before any adversarial recording. The Spring runs of R01–R54, N01–N30, C01–C15 and J01–J45 have not started. The review application is at `docs/reviews/rt-web-round2/app` and has not been compiled.

## Security seam

Measured from `rt/web/webjava/seam_test.go` at `eb6bce8d`, and from the maker suite: `go test ./rt/web/webjava` passed in 73.024s inside cv job 1267, which includes `TestSecuritySeam`.

`TestSecuritySeam` (lines 350–357) loads only `rt/security/testdata/fixtures/boot-3.5/basic.json` and `boot-3.5/extra.json`, and the matching request lists filtered with `For("3")`. It compares every exchange, including the error bodies Boot's error controller negotiates. `build` (line 299) calls `security.UseVersion("6.5.11")`, builds the filter chain, and calls `web.ConfigFromProperties("3.5", …)` with `server.error.include-message=always` and `cfg.Locale = "en-AU"`.

The frozen tree also has full fixture sets for Boot 4.0 and Boot 4.2 (`basic`, `extra`, and the other configuration names). `TestSecuritySeam` does not load them. Nothing in this test selects Boot 4's error property names, Jackson 3, or security 7. Round 1's limit is unchanged: the seam is Boot 3.5, configurations `basic` and `extra`, security 6.5.11.

## Measured and judgement

Measured: the maker suite; both harness recounts; the property classification and the 90 binding rows; the 25 proxy captures; `classify` returning honoured before the deprecation override (source, and the sample rows that show dep=error and class=honoured).

Judgement, labelled as such above: Boot 4 latin matching means both sides agree with the fixture, not that a new charset recording was made; P18 may be `net/http` rather than `proxy.go`; P13c is the status-body rule rather than a rewrite bug; the connection-timeout harmless reason is a defect if Tomcat's answer changes, which is not yet shown.
