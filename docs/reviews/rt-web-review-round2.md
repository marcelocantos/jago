# Review of rt/web and rt/json, round 2

Reviewer: Grok 4.7, independent of the authors (Claude Fable 5.2 and, for the rework, Claude Sonnet 5.5). Round 1 was also reviewed by a Grok 4.7 session; this report does not reuse that session.

Piece: commit `eb6bce8d` (`rt/web: README and DECISIONS for the repairs`), frozen worktree `jago-review-web-r2g`. The main checkout was left for other agents except `docs/reviews/`. JDK 21 is Temurin at `/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home`. Gradle is 9.9.3. Every Go command uses `GOWORK=off`.

Verdict: **REJECT**.

The rework does refuse, by name, the view-name returns and the async return types round 1 caught, and a fresh recording of the rework's own fixtures matches Spring on both Boot lines. Four things still behave differently from Spring, or break the default-deny rule, without a named refusal:

1. The proxy drops a declared `Trailer` on a request that has `Content-Length`, and rewrites `Content-Length: 0004` to `Content-Length: 4`. The README says both are forwarded as the client sent them. Measured as P01 and P01b in `results/proxy.json`.
2. Refusing the XML converter removes `application/xml` from the `Accept` of a sibling mapping that still answers. Measured on the stripped round-1 recount: `POST /rv/route/c` is Spring 200 body `xml` against Go 415, and three further rows keep status 415 while Go's `Accept` drops `application/xml`.
3. A direct self-reference fails the write, so the stack no longer overflows, but the error text is `[simple type, class review2.JsonBeans$Node]`. Jackson 2 and Jackson 3 both say `Direct self-reference leading to cycle`. Measured on `GET /r2/wide/cycle` (HTTP 500, both lines) and on `Mapper.Write` of a self-pointer (`results/drive-3.5.json`, `results/drive-4.0.json`, server logs).
4. `classify` returns honoured before the deprecation-error override, so `spring.jackson.joda-date-time-format` (both lines) and Boot 4's `spring.jackson.generator`, `parser`, `read` and `write` are classed honoured while their metadata says deprecation error. `rt/web/properties.go`.

What must change is those four. P18 (a pipelined second request never reached the upstream) and P09 (a stalled upstream produced no error in 3 seconds, while `server.tomcat.connection-timeout` is classed harmless) are named below and are not accepted residue. The Go HTTP replay of the review application's accepted routes was not run; that gap is not one of the four reasons.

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

The recorder `installDist` for both lines is on disk: 41 jars for Boot 3.5.16 and 47 jars for Boot 4.0.2, under `/Volumes/Storage/worktrees/jago-review-web-r2g-build/`. cv job 1282 produced them. The review application was not built with Gradle. cv job 1376 sat at configuration and was cancelled; `javac -parameters` against each install lib compiled `review2` (51 classes each). Boot 3.5 listened on 127.0.0.1:18741 and Boot 4.0 on 127.0.0.1:18745.

The first re-record, cv job 1375, missed the driver's five-minute start on `views` and `viewadvice` while `vm.loadavg` was above 800, and was cancelled. cvd then stopped accepting `cv -d` (the client deadline fired before a job id came back). The same recorder command was run directly, still `GOWORK=off go run ./rt/web/internal/record` against the 3.5.16 lib, profiles `views,viewadvice,bodyadvice,async,rvbind,rvjson,container,headerlimit,errcfg,reasons,removed,compress,latin,whitelabel,jackson-zone`, writing to `/Volumes/Storage/worktrees/jago-review-web-r2g-record35`. It exited 0: `recorded 212 exchanges and cases over 15 profiles`. The HTTP fixture files hold 211 exchanges. Detail is in [docs/reviews/rt-web-round2/results/rerecord-3.5.txt](docs/reviews/rt-web-round2/results/rerecord-3.5.txt).

Measured against the committed fixtures, both lines, after ISO-8601 timestamps, the whitelabel page's `created` date, and gzip bodies are normalised: every exchange matches. `compress` on Boot 3.5 exchange 6 is gzip of the same 404 JSON apart from the timestamp. `witness-validation.json` does not match on either line: `PartDto.notes.cascaded` and `ThingDto.parts.cascaded` flip between recordings. The recorder writes Hibernate Validator's `isCascaded()` (`Witness.java`). Those flips do not change the HTTP exchanges in this sample. Boot 4 skipped `jackson-zone` (the profile is marked Boot 3). Detail: [rerecord-3.5.txt](docs/reviews/rt-web-round2/results/rerecord-3.5.txt), [rerecord-4.0.txt](docs/reviews/rt-web-round2/results/rerecord-4.0.txt). The `headerlimit` profile is in that set and includes a 9000-byte header (`${repeat:a:9000}`).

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

A FIXED cell has the round-1 request and at least two further requests, all compared with Spring. The case list was written in `PRE_RUN.md` before the runs.

| Item | Verdict | Evidence |
|---|---|---|
| 1. `String` advice or handler without `@ResponseBody` | REFUSED BY NAME. Fair. | Unstripped `AdviceChecked` names `HighAdvice.onState`. On the review application, both lines, `ReturnRefusal` names `LowAdvice.onLow` (advice `String`), and `Views.name`, `Views.redirect` (`String`), `Views.mav` (`ModelAndView`), `Views.view` (`View`) and `Views.bare` (`void`). `Views.landed` is `@ResponseBody` and is accepted. Spring's own answers for the refused methods are 404 for `string`, `void` and `mav`. The review's HTTP client follows redirects, so `view-redirect` was recorded as the final 200 `landed`, not the 302. |
| 2. Bean field initialisers read from `{}` | FIXED. | `InitBean` read of `{}`, `{"alpha":"x"}` and `{"count":9}` writes `alpha`/`zeta`/`count` with the constructor values on both lines, and Go's write matches Spring's, including Boot 4's different property order. `CtorBean` `{}` writes `name=ctor`, `n=2` (the constructor body, not the field initialisers) on both lines. |
| 3. Self-reference overflows the stack | NOT FIXED. The write fails, and the text is not Jackson's. | `GET /r2/wide/cycle` is HTTP 500 on both lines. The Boot 3.5 log says `InvalidDefinitionException: Direct self-reference leading to cycle (through reference chain: review2.JsonBeans$Node["self"])`. The Boot 4.0 log says `tools.jackson.databind.exc.InvalidDefinitionException: Direct self-reference leading to cycle`. `Mapper.Write` of a `nodeBean` whose `Self` points at itself returns `[simple type, class review2.JsonBeans$Node]` (`write.go` around the `selfReference` check). The process did not die. A tree of depth 40 (`deep`) matches on both lines. |
| 4. Boot 4 reason phrase for 422 | FIXED. | Fresh `reasons` matches the committed fixture. Boot 3.5 JSON `error` is `Unprocessable Entity`. Boot 4 is `Unprocessable Content`, including `?reason=nope` and `?reason=custom-phrase`, and the whitelabel says `type=Unprocessable Content`. Tomcat's status line is `HTTP/1.1 422 ` with no phrase. The review app's `GET /r2/err/rse` repeats it: Entity on 3.5, Content on 4.0. `tomcatErrorPage` still titles a container error with `net/http.StatusText`. |
| 5. Compression and charset accepted and ignored | REFUSED BY NAME where the name is still bound. | `server.compression.enabled=true` refused on both lines. Boot 3.5 `server.servlet.encoding.charset=ISO-8859-1` refused. Boot 4's old charset name is a deprecation error and was not refused; the live name `spring.servlet.encoding.enabled` is in the refused sample. Fifteen refused names, three binding forms, 90 rows, all refused (`results/bind.json`). |
| 6. 9000-byte header | The recorded request matches. Two further sizes of my own were not sent, so this is not closed as FIXED. | `headerlimit` (8 exchanges, including `${repeat:a:9000}`) was re-recorded on both lines and matches the committed fixtures. The maker suite compared Go with those fixtures and passed. |
| 7. Proxy rewrites the exchange | Round 1's four byte bugs match these captures. NOT FIXED for `Trailer` and a padded `Content-Length`. | `results/proxy.json`. See the proxy section. |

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

The case list was written to [docs/reviews/rt-web-round2/PRE_RUN.md](docs/reviews/rt-web-round2/PRE_RUN.md) before these runs. The review application is `review2` (`App`, `Surface`, `Ext`, `JsonBeans`, `Wide`), compiled with `javac -parameters` against each recorder lib and started with `review2.App`. The driver is `docs/reviews/rt-web-round2/drive` (`//go:build jagoreview`), built in the frozen worktree. It loads `/__rec/mvc/describe` and `/__rec/json/describe` from that process and compares `rt/json` reads and writes with `/__rec/json/roundtrip`. HTTP rows are Spring's answers. They were not replayed through a Go server: `webtest.World` needs a Go body for every accepted method, and this review did not write those bodies. Registration rows are the pack's `ReturnRefusal` on the live dump.

Counts, both lines the same unless a cell says otherwise. Artefacts: `results/drive-3.5.json`, `results/drive-4.0.json`.

Registration: 98 rows, 85 accepted, 13 refused. The refused set is identical on both lines.

| Name | Outcome | Spring, both lines unless noted |
|---|---|---|
| `LowAdvice.onLow` | REFUSED BY NAME, view resolution. Fair. | `GET /r2/ext/boom` is 404. The handler throws `Low`; the advice returns `String` without `@ResponseBody`. |
| `Views.name`, `Views.redirect` | REFUSED BY NAME, view resolution. Fair. | `string` is 404. `redirect` was followed by the client (see item 1). |
| `Views.mav`, `Views.view`, `Views.bare` | REFUSED BY NAME, view resolution. Fair. | `mav` and `void` are 404. `view` is 200 body `view-wrote`. |
| `Returns.callable`, `deferred`, `future`, `emitter`, `sse`, `stream` | REFUSED BY NAME, asynchronous handling. Fair. | Spring answers 200: `later`, `later`, `later`, `ab`, `data:tick`, `stream`. |
| `Returns.entity` (`HttpEntity`) | accepted | 200 body `entity`, `text/plain`. Go HTTP not replayed. |
| `Returns.reVoid`, `reStr`, `bytes`, `resource`, `present`, `empty`, `map` | accepted | 204; 201 `created`; 200 octet-stream; 200 `file` as `application/json`; 200 `"yes"`; 200 `null`; 200 `{"b":"2","a":"1"}`. |
| `Args` principal, locale, zone, stream, reader, matrix, cookie, session, request attribute, uri, method, web request, servlet | accepted | `none`, `en-US`, `UTC`, `abc`, `xyz`, `v:1`, `anon` / cookie `abc`, `null`, `null`, the request URL, `GET`, `z`, `127.0.0.1\|http`. |
| `Neg` produces/consumes, q-values, HEAD, OPTIONS, trailing slash, dot, regex, encoded slash, scalars, lists, dates, enum, `@Valid` | accepted | `both` is JSON at q=0.9 over text at q=0.5. `eat-text` with `Content-Type: application/json` is 415 and `Accept: text/plain`. OPTIONS `Allow: GET,HEAD,PUT,OPTIONS`. HEAD 200, empty body. Trailing slash 404. `a.b` matches. Regex `ab` is 404, `12` is 200. `%2F` is Tomcat 400 HTML. `int=no` is 400. `long` `9007199254740993` is echoed. Repeated and comma lists both answer `a,b`. `@DateTimeFormat` and the raw date both answer `2020-01-02`. Enum `Red` is 200, `red` is 400, `blue` is 200 body `blue`. `@Valid` is 400. `Accept: application/xml` on `/r2/neg/str` is 200 body `plain` with `Content-Type: application/xml;charset=UTF-8`. |
| `Errs.statusEx`, `statusMethod`, `rse`, `mismatch` | accepted | 409; 201 `made`; 422 Entity on 3.5 and Content on 4.0; 400 body `mismatch:n`. |
| `Ext` ping, patterns, high, cors | accepted (the controller). The interceptor, the filter and `WebMvcConfigurer` are not a registration refusal. | `X-Gate: yes` and `X-Mark: yes` on these responses, both lines, so the interceptor and the `OncePerRequestFilter` ran. `X-Body-Advice` is absent, so `ResponseBodyAdvice` did not add its header. CORS: `ping` allows `https://one.example`, `patterns` allows `https://two.example`, and `GET /r2/cors/x` is 404 with `Access-Control-Allow-Origin: https://app.example`. Boot 3.5 sends `Vary: Origin`; Boot 4.0 does not. |
| `Wide` census through note, and `cycle` | accepted, including `cycle` | `census` is `59:570`. `reason` of 404 is `Not Found`. `name` is `I_AM_A_TEAPOT`. `valueOf` is `418 I_AM_A_TEAPOT`. Status helpers: 200 `ok`, 201 `c` with `Location: https://example.test/a`, 204, 400 `bad`, 404 empty, 202 `a`, 422 `u`, 201 `z` with `X-Wide` not in the captured header set. Problem detail is 400 `application/problem+json`; Boot 4 orders the keys `detail, instance, status, title` and Boot 3.5 orders `type, title, status, detail, instance`. `note` is `{"code":"7","nm":"n"}`. `cycle` is the item 3 mismatch. `req` echoes method, URI, query, header, parameter, scheme, host, port, remote address. |

JSON, 45 rows. Boot 3.5: 34 match, 4 match-fail, 6 refused, 1 measured mismatch. Boot 4.0: 31 match, 7 match-fail, 6 refused, 1 measured mismatch. Property order differs between the lines (Jackson 3); Go follows the line it was configured from. That is a match, not a mismatch.

| Case | 3.5 | 4.0 |
|---|---|---|
| `init-empty`, `init-alpha`, `init-count`, `init-unknown` | MATCH. `{}` keeps `a`/`z`/`7`. | MATCH, order `alpha, count, zeta`. |
| `ctor-empty`, `ctor-name` | MATCH. Constructor values, then the setters. | MATCH, order `n, name`. |
| `ctor-boom` | match-fail. Both reject. Go: `name boom (through reference chain: review2.JsonBeans$CtorBean["name"])`. | match-fail. Spring's wrapper mentions `Problem deserializing property 'name'`. Go keeps the Jackson-layer `name boom` text. |
| `rec`, `rec-missing` | MATCH. Missing record components write `{"id":null,"n":0}`. | `rec` MATCH. `rec-missing` match-fail: both refuse null into `int` (`FAIL_ON_NULL_FOR_PRIMITIVES`). |
| `props-b-null`, `props-both` | MATCH. Absent `b` becomes `default-b`. | MATCH. |
| `delegating`, `value` | REFUSED BY NAME: a creator that takes a scalar. Fair. Spring writes `{"raw":"hello"}` and `"ab"`. | same |
| `access-read`, `access-write` | MATCH. Read-only `hidden` stays `h`; write-only is omitted. | MATCH, key order swapped. |
| `nonnull-omit`, `nonempty-omit`, `nonempty-keep`, `include-absent` | MATCH. | MATCH. |
| `format-day` | MATCH. Date pattern and `code` as a string, enum `Yes`. | MATCH, key order differs. |
| `format-kind-case` | match-fail. Both: `yes` is not one of `[no, Yes]`. | same |
| `unwrapped` | REFUSED BY NAME: `@JsonUnwrapped`. Fair. | same. Spring's key order differs. |
| `alias-nm`, `alias-title`, `ignore-secret` | MATCH. | MATCH. |
| `poly-circle` | REFUSED BY NAME: `@JsonTypeInfo`. Fair. Spring writes the typed object. | same |
| `opt-present`, `opt-null` | REFUSED BY NAME: `java.util.OptionalInt`. Fair. `Optional<String>` is not the named part. | same |
| `num-plain` | match-fail. Both reject the empty base64 `raw`. | same |
| `num-sci`, `long-neg`, `float-int`, `char-empty` | MATCH, including `1E+2` and the char. | `num-sci`, `long-neg`, `float-int` MATCH. `char-empty` match-fail: both refuse null into `char`. |
| `time-all` | MATCH. | MATCH, `instant` before `offset`. |
| `map-order`, `map-int-key` | MATCH. String keys keep `b` then `a`. Integer key `"1"` is accepted. | MATCH, field order differs. |
| `null-prim`, `null-list`, `empty-list-field` | MATCH. Null primitive becomes 0/false; null list element stays null. | `null-list` and `empty-list-field` MATCH. `null-prim` match-fail: both refuse null into `int`. |
| `dup-key` | MATCH. Later `alpha` wins (`b`). | MATCH. |
| `malformed` | match-fail. Both: unexpected end of input. | same. Go's location says `byte offset` on Boot 4 and `line`/`column` on Boot 3.5, which follows the witness. |
| `deep` (40), `cycle-self` (a tree, not a cycle), `node-next` | MATCH. | MATCH. Boot 4 omits null `self` in a different position; Go matches. |
| `cycle-graph` | MISMATCH. See item 3. | MISMATCH. Same Go text. |

## Model files

Measured. `docs/reviews/rt-web-round2/modelprobe` (`//go:build jagoreview`) ran in the frozen worktree against the Boot 3.5.16 lib. Sources were `review2/Wide.java` and `review2/JsonBeans.java` only. `frontend.Export` reported no unresolved expressions. `translate.Translate` reported no diagnostics. `translate.CheckBuild` reported no build diagnostics and exited 0. The class files reference 103 members of Spring, Jackson and the servlet API (`results/modelprobe.txt`). That is the "emitted Go builds" check.

The 17 `Wide` endpoints in the HTTP table are the behaviour comparison with Spring, recorded on both lines. The generated handlers were not executed, so this is Spring's answer for those members, not a Go-versus-Spring diff of the translated methods.

`Ext.java` was translated the same way (`results/modelprobe-ext.txt`). `translate.Translate` exited with named diagnostics, and the probe exited 1. The names include `HttpServletResponse.setHeader`, `InterceptorRegistry.addInterceptor`, `CorsRegistry` / `CorsRegistration.allowedOrigins`, `FilterChain.doFilter`, `MethodParameter`, `ServerHttpRequest` and `ServerHttpResponse.getHeaders`, each as `unmodelled-type` or `unmodelled-member`. `OncePerRequestFilter.<init>` is modelled (`packs/models/spring-security.yaml`) and appears in the reference list, and the filter still does not build into a working `X-Mark` filter because `setHeader` and `doFilter` are refused by name. That is a fair refusal: Spring does run `Gate`, `Mark` and the CORS mapping (the HTTP table), and the translator declines those members out loud instead of emitting a controller that silently skips them. `TestUnimplementedFeaturesHaveARefuser` in the maker suite, which passed inside cv job 1267, is the same absence check for `HandlerInterceptor`, `WebMvcConfigurer`, `ResponseBodyAdvice` and `ModelAndView`.

## Security seam

Measured from `rt/web/webjava/seam_test.go` at `eb6bce8d`, and from the maker suite: `go test ./rt/web/webjava` passed in 73.024s inside cv job 1267, which includes `TestSecuritySeam`.

`TestSecuritySeam` (lines 350–357) loads only `rt/security/testdata/fixtures/boot-3.5/basic.json` and `boot-3.5/extra.json`, and the matching request lists filtered with `For("3")`. It compares every exchange, including the error bodies Boot's error controller negotiates. `build` (line 299) calls `security.UseVersion("6.5.11")`, builds the filter chain, and calls `web.ConfigFromProperties("3.5", …)` with `server.error.include-message=always` and `cfg.Locale = "en-AU"`.

The frozen tree also has full fixture sets for Boot 4.0 and Boot 4.2 (`basic`, `extra`, and the other configuration names). `TestSecuritySeam` does not load them. Nothing in this test selects Boot 4's error property names, Jackson 3, or security 7. Round 1's limit is unchanged: the seam is Boot 3.5, configurations `basic` and `extra`, security 6.5.11.

## Measured and judgement

Measured: the maker suite; both re-records (211 HTTP exchanges each line); both harness recounts; the property classification and the 90 binding rows; the 25 proxy captures; `classify` returning honoured for deprecation-error Jackson names (the table and `properties.go`); the review application on both Boot lines (93 HTTP answers, 45 JSON cases, 98 registration rows); the `Wide`/`JsonBeans` translation (`MODELPROBE_OK`, 103 members, CheckBuild clean); the `Ext` translation (named `unmodelled-type` / `unmodelled-member` diagnostics, exit 1).

Not measured, and not used as a reject reason: a Go `http.Server` replay of the accepted review routes; execution of the generated `Wide` handlers; two extra header sizes beyond the `headerlimit` fixture; the 15 honoured-property effect recordings and the 15 harmless falsification attempts; remote address, scheme and a Java-built redirect through the proxy; whether setting `spring.jackson.generator` on Boot 4 fails startup. The `Ext` translation was measured (named diagnostics, probe exit 1).

Judgement, labelled as such: refusing view names and async types is a fair substitute for implementing them, because the refusal names the method and Spring's behaviour is the thing the pack declines. Refusing a scalar `@JsonCreator`, `@JsonUnwrapped`, `@JsonTypeInfo` and `OptionalInt` is the same kind of answer. P18 may be `net/http.Server` rather than `proxy.go`. P13c (dropping a body on 204) matches the status rule. The `connection-timeout` harmless reason describes an observable change; P09 did not prove the change, and it did not prove the opposite. Boot 4's old charset name being a deprecation error rather than a refusal is the metadata's classification, and the live name is refused.
