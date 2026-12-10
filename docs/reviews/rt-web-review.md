# Review of rt/web and rt/json

Verdict: **REJECT**.

The packs' own suite is green, and a sample of the committed fixtures reproduces on Boot 3.5.16 and Boot 4.0.2. The reviewer's own Spring recordings do not. A `String` returned from `@ControllerAdvice` is written as `200` text while Spring resolves it as a view and answers `404`. A bean written back after an empty object drops Java field initializers. A self-reference overflows the stack. Boot 4's `422` error JSON says "Unprocessable Content" and Go says "Unprocessable Entity". Compression, the servlet charset, an oversized header, and the proxy's headers differ from Spring without a named refusal. The contract in [docs/design/runtime-packs.md](docs/design/runtime-packs.md) says what a pack does not implement fails loudly and never silently behaves differently. These do.

## What must change

1. A `java.lang.String` return is always written with `c.Text` ([rt/web/webtest/adapter.go](rt/web/webtest/adapter.go) `writer`). `@ControllerAdvice` methods in this review have no `@ResponseBody`. Spring treats the string as a view name. The problem-details profile says so in the body: `No static resource rv/err/high:boom.` Go answers `200` `text/plain` with that string. The README lists "view resolution and any non-`@ResponseBody` controller" under "not implemented and not detected". That section is a silent status change. Refuse the method by name, or write the response Spring writes.
2. Reading `{}` into `review.json.Ordered` and writing it back. Spring writes `{"zeta":"z","alpha":"a","renamed":"o"}` because the field initializers run in the default constructor (`alpha = "a"`, `zeta = "z"`, `original = "o"`). Go writes `{"zeta":null,"alpha":null,"renamed":null}`. Same result on Boot 3.5 and Boot 4.0, and again for `{"renamed":null,"alpha":null}` (`zeta` stays `"z"` on Spring and becomes null in Go). Property order, the rename, and `@JsonIgnore` matched. The witness records a default constructor and no initializer values. Preserve the initializers, or refuse a type whose constructor leaves values the witness cannot see.
3. `GET /rv/json/cycle`, a `Node` whose `self` field points at itself. Jackson's default fails the write. The Go writer recurses in `(*writer).bean` and `(*writer).value` until `fatal error: stack overflow` (`goroutine stack exceeds 1000000000-byte limit`). The replay skips this path so the rest of the suite can finish. Fail the write, or refuse the graph by name before writing.
4. Boot 4 `GET /rv/err/problem-throw`, and the same path with `?message` and `?message=false`, on profiles default, errors, and onparam. Status `422` on both sides. Spring's JSON `error` field is `Unprocessable Content`. Go's is `Unprocessable Entity`. Boot 3.5 matches on this path. Use Spring 7's reason phrase.
5. `server.compression.*` and `server.servlet.encoding.*` are neither read nor refused by `ConfigFromProperties`. With compression enabled, `GET /no-such-review` carrying `Accept: application/json` and a gzip-capable `Accept-Encoding` is `Content-Encoding: gzip` from Spring and plain JSON from Go, on both Boot lines, and Spring adds `Vary: accept-encoding` where Go does not (`GET /rv/resp/nums` as well). With `server.servlet.encoding.charset=ISO-8859-1` and `force=true` on Boot 3.5, `GET /rv/resp/string` is `text/plain;charset=ISO-8859-1`, `GET /rv/resp/nums` and `GET /no-such-review` are `application/json;charset=ISO-8859-1`, and `GET /rv/resp/string-unicode` is the ISO-8859-1 bytes of "café" plus a replacement for the emoji. Go sends UTF-8 and the emoji. Boot 4.0 does not apply that property to those responses (both sides are UTF-8 or `application/json` with no charset), so that line matched. Refuse the properties by name, or honour them.
6. A request with one 9000-byte header. Tomcat's default header limit answers `400` and the HTML error page. Go's server accepts it and the route misses, so the body is Boot's `404` JSON (`path` `/`). The README's declared residue is a malformed percent escape and `CONNECT`, where Go answers `400` and the body `400 Bad Request`. This request is outside that residue and the statuses differ. Simulate the limit, or add it to the residue.
7. The proxy. The README says an unconverted request reaches the Java service unchanged: method, path, query, headers, and body. A raw echo upstream showed otherwise. Every proxied request gained `Accept-Encoding: gzip` (present on the cases the harness marked matched, including `GET /miss?a=1&b=2&a=3` and `GET /a%2Fb/c?x=%20`). `Connection`, `Keep-Alive`, `Trailer`, `Upgrade`, and `Proxy-Authorization` were dropped. `TE: trailers` arrived as `Te: trailers`. The response status `299` came back as reason phrase `status code 299`, with `Date` and `Content-Type: text/plain; charset=utf-8` added to a response that sent neither. Path, query, repeated headers, and a `Content-Length` body were preserved, and a converted `GET /converted` stayed in Go. Narrow the claim to what `httputil.ReverseProxy` does, or stop adding and dropping those headers. `Proxy-Authorization` and `Accept-Encoding` change what the upstream does.

## What was run

Measured, in this review.

- `GOWORK=off go vet ./rt/web/... ./rt/json/...` and `GOWORK=off go test -count=1 ./rt/web/... ./rt/json/...`. Both passed. JDK 21 is Temurin 21.0.13.1. That is the maker's suite, not this review's oracle.
- Stock recorder recheck, profile `default`, six samples from each non-witness fixture file, 66 exchanges. Boot 3.5.16 and Boot 4.0.2, 0 differences after the pack's own masking. Results: [docs/reviews/rt-web/results/recheck-3.5.json](docs/reviews/rt-web/results/recheck-3.5.json), [docs/reviews/rt-web/results/recheck-4.0.json](docs/reviews/rt-web/results/recheck-4.0.json). This is not a re-record of all 2,160 committed exchanges.
- Review application under [docs/reviews/rt-web/app](docs/reviews/rt-web/app), recorded from real Spring with the recorder sources on the classpath and `scanBasePackages` `review` and `recorder.rec`. Boot 3.5.16 recorded 1,806 HTTP exchanges plus 178 JSON cases (1,984 together). Boot 4.0.2 recorded 1,645 HTTP exchanges plus 89 JSON cases. The Boot 4 `jackson-zone` profile did not start: `No enum constant tools.jackson.databind.SerializationFeature.write-dates-with-zone-id`. The other Boot 4 profiles were recorded.
- Replay cv job 1088 and JSON cv job 1089, `GOWORK=off` via the harness at `/tmp/jago-review-harness`. Go routes come from `webtest.World.Register` on the witness dump, with hand-written method bodies, as the README's generator section describes. Masking is the pack's own (Date, clock, hash-order lists, Jackson 2 binding-error member order, Boot 4 Jackson message wording). A `501` with `X-Jago-Not-Converted` is counted as a named refusal.

Replayed HTTP counts (the cycle request is skipped inside the process):

| Profile | Boot 3.5 exchanges | Disagree | Boot 4.0 exchanges | Disagree |
|---|---:|---:|---:|---:|
| compress | 7 | 3 | 7 | 3 |
| ctx | 7 | 0 | 7 | 0 |
| default | 750 | 14 | 750 | 17 |
| errors | 403 | 12 | 403 | 15 |
| jackson-zone | 0 (build refused) | 0 | not recorded | — |
| latin | 7 | 6 | 7 | 0 |
| onparam | 67 | 10 | 67 | 13 |
| problem | 403 | 11 | 403 | 11 |

115 disagree rows, 24 distinct request keys. 14 of those keys are the `String`-as-view status change. One send error on default, errors, and problem, both lines: `GET /rv/bind/path/named/abc` (`{item-id}`). The harness has no stub for `BindController.pathNamed` and the server panics. Spring answered that request. It was not compared. That is a hole in the harness.

JSON, profile default, 89 cases each line. Two write diffs (both `Ordered`). Nine reads refused. Boot 4 additionally has five Jackson 3 message-only diffs, same exception class: `When` with `not-a-date`, `int` and `Integer` value `2147483648`, a trailing comma, and single quotes. The README calls that wording gap. Boot 3 messages for those five matched.

`ConfigFromProperties` sweep: [docs/reviews/rt-web/results/refusals.json](docs/reviews/rt-web/results/refusals.json). Proxy echo: [docs/reviews/rt-web/results/proxy.json](docs/reviews/rt-web/results/proxy.json). Tomcat raw requests: [docs/reviews/rt-web/results/tomcat.json](docs/reviews/rt-web/results/tomcat.json). Model probe: [docs/reviews/rt-web/results/probe.json](docs/reviews/rt-web/results/probe.json).

## Disagreements

Ordered by severity. Timestamps differ and are masked; they are not listed. Each row was measured on the Boot lines and profiles named.

### Status 404 against 200

One mechanism. The handler Go invoked is the handler Spring invoked: the problem-details body names the string Go returned (`high:boom`, `pkg:pkg`, `ann:marked`, `type:marked`). Spring then fails to resolve that string as a view. Go writes it as the body. Profiles below are the ones whose request list contains the path. Both Boot lines unless a line is named.

| Request | Go body | Profiles |
|---|---|---|
| `GET /rv/err/state`, `?message`, `?message=false` | `high:boom` | default, errors, onparam, problem |
| `GET /rv/err/pkg` and both `message` queries | `pkg:pkg` | default, errors, onparam, problem |
| `GET /rv/broad/state` | `high:broad-state` | default, errors, onparam, problem |
| `GET /rv/broad/runtime` | `broad:IllegalArgumentException` | default, errors, onparam, problem |
| `GET /rv/marked/ann` | `ann:marked` | default, errors, onparam, problem |
| `GET /rv/marked/type` | `type:marked` | default, errors, onparam, problem |
| `POST /rv/broad/form` (invalid body) | `broad:MethodArgumentNotValidException` | default, errors |
| `GET /rv/bind/param/prim-opt` (missing value) | `high:` plus Spring's "Optional int parameter 'v' is present but cannot be translated into a null value…" | default, errors, problem |
| `GET /rv/route/ambiguous/x` | `high:` plus `Ambiguous handler methods mapped for '/rv/route/ambiguous/x'` | default |
| `GET /rv/route/n/12` | `high:` plus the ambiguity between `dotPlus` and `twoDigits` | default |

`Content-Type` moves from `application/json` or `application/problem+json` to `text/plain;charset=UTF-8`. `Content-Language: en-US` and the CORS `Vary` on Boot 3.5 are absent on the Go response.

The same requests show the selection logic working when the winning handler does not return a bare `String`. `POST /rv/broad/form` invalid under `spring.mvc.problemdetails.enabled` is `400` problem JSON (`Invalid request content.`) on both sides: `problemDetailsAdvice` is `@Order(0)` and matches `ErrorResponse`, and `MethodArgumentNotValidException` implements `ErrorResponse`, ahead of `BroadAdvice` at `@Order(1000)`. `GET /rv/err/deep` is `200` `child:deep` (controller `@ExceptionHandler` for `ChildException` walks the cause chain before advice). `GET /rv/err/child`, `/rv/err/base`, and `/rv/err/wrapped` match the same way. `GET /rv/err/boom`, whose handler throws `IllegalStateException("from-handler")`, is `500` Boot JSON on both sides, not `200` `from-handler`. `GET /rv/route/n/1`, `/rv/route/n/123`, and `/rv/route/n/ab` are `200` `dot:…`. `GET /rv/route/n/12/extra` is `404` on both sides. `GET /rv/bind/param/prim-opt?v=3` is `200` `3`.

### Body a client parses differently, same status

- Boot 4 `GET /rv/err/problem-throw` and both `message` queries. `error` is `Unprocessable Content` from Spring and `Unprocessable Entity` from Go. Profiles default, errors, onparam. Boot 3.5 matches.
- Compression, both lines, `GET /no-such-review` with `Accept-Encoding`. Spring's body is gzip. Go's body is the `404` JSON object. Status `404` both.
- Boot 3.5 latin, `GET /rv/resp/string-unicode`. Spring's body is ISO-8859-1 (`café` plus a byte the fixture shows as a replacement). Go's body is UTF-8 `café 😀`.

### Contract headers, same status and same body bytes

- Boot 3.5 latin. `GET /rv/resp/string` (twice in the wire list): `text/plain;charset=ISO-8859-1` against `text/plain;charset=UTF-8`. `GET /rv/resp/nums` and both `GET /no-such-review`: `application/json;charset=ISO-8859-1` against `application/json`.
- Compression, both lines. `GET /rv/resp/nums`: Spring `Vary: accept-encoding`, Go no `Vary`. The JSON body matches, including `0.1`, `-0.0`, `10.00`, the big integer, `\u0001`, and the base64. `GET /no-such-review` without a gzip body (the smaller one): Boot 3.5 Spring `Vary` is `origin,access-control-request-method,access-control-request-headers,accept-encoding` and Go's is the three CORS names without `accept-encoding`. Boot 4.0 Spring `Vary` is `accept-encoding` and Go sends none. Boot 4's lack of CORS `Vary` on an ordinary `404` matches the README's Boot 4 row; the `accept-encoding` value does not.

### Container, outside the replay

- `huge-header`. Spring `400` HTML. Go `404` JSON. Measured against the stock Boot 3.5 recorder and a Go app with no upstream.
- `bad-percent` and `bad-percent-path`. Both `400`. Spring's body is Tomcat's HTML page. Go's body is `400 Bad Request`. This is the residue the README declares.
- `encoded-slash`, `backslash`, `nul`, `fragment`. Both `400`, and Go emits Tomcat's HTML page. `TRACE` is `405` with an empty body on both (Boot 3.5).
- `no-version`. The harness could not parse Spring's bytes as an HTTP response (`no header end`, and the bytes begin with a JSON `404` object). Go answered `400` `400 Bad Request`. Not a clean status comparison.

### Proxy, outside the replay

Recorded in [docs/reviews/rt-web/results/proxy.json](docs/reviews/rt-web/results/proxy.json). The harness `match` flag checks that the client's header lines appear upstream. It does not fail an added header. The captured bytes are the measurement.

- Added on the upstream request in every capture: `Accept-Encoding: gzip`.
- Dropped from the hop-by-hop request: `Connection: close`, `Keep-Alive: timeout=5`, `Trailer: X-Trail`, `Upgrade: websocket`, `Proxy-Authorization: Basic eHl6`. `TE: trailers` became `Te: trailers`. `X-Custom` was kept.
- `GET` with a repeated query and repeated `X-Multi`, the encoded path `/a%2Fb/c?x=%20`, a `Content-Length` body `hello`, and a chunked body `hello` arrived with path, query, and body intact, plus the injected `Accept-Encoding`.
- `Expect: 100-continue` produced an interim `100`. The echo then shows four zero bytes where the body should be. That read goes into a zeroed buffer of `Content-Length` bytes; it is not a clean claim that the proxy sent zeros. The following upgrade capture shows the previous request's body (`body`) rather than the websocket request. The upgrade comparison is not evidence.
- Response `299` with two `Set-Cookie` headers and body `java` came back with those cookies and that body. Go added `Date` and `Content-Type: text/plain; charset=utf-8` and rewrote the reason phrase.

### JSON write

`review.json.Ordered`, input `{}` and input `{"renamed":null,"alpha":null}`. Values above. `@JsonPropertyOrder`, `@JsonProperty("renamed")`, `@JsonIgnore` on `secret`, and `@JsonAnyGetter` did not produce a second diff: the inputs that set the three properties, including an extra key `k`, matched Spring.

The other 78 Boot 3.5 cases that were not refused matched, including `Nums` (`0.1`, `-0.0`, `10.00`, the big integer, a non-BMP `char`, base64), `When` with `@JsonFormat` patterns, `PointRec` was not in that matched set (see refusals), `Node` with a null child, `Color`, the scalar coercions, and `Form` including a trailing token, comments, duplicate keys, and an unterminated string. Those last are error-text matches, not write matches.

## Named refusals that fired

These failed by name. They are not silent mismatches.

- Register: `char`, `OffsetDateTime`, a `LocalDate` with no `@DateTimeFormat`, `@DateTimeFormat` by style. The routes answer `501` and `X-Jago-Not-Converted`.
- `BuildValidators` drops `review.dto.Item` (a group on `@NotNull`) and `review.dto.Pair` (class-level `@EvenSum`) and names both. `POST /rv/group` and `POST /rv/val/pair` then have no validator and answer `501`.
- `@ModelAttribute` `Item` on `GET /rv/model`: `a parameter of type review.dto.Item without a binding annotation`.
- Boot 3.5 `jackson-zone` (`spring.jackson.serialization.write-dates-with-zone-id=true`): `json.NewMapper: json: not implemented: SerializationFeature.WRITE_DATES_WITH_ZONE_ID`. The HTTP exchanges for that profile were recorded and not replayed, because the mapper refuses to build.
- `ConfigFromProperties`, by name: `include-stacktrace=always`, `pathmatch.matching-strategy=ant_path_matcher`, `servlet.path=/api`, `contentnegotiation.favor-parameter=true`, `throw-exception-if-no-handler-found=true`, `forward-headers-strategy=native`.
- Honoured, same sweep: `server.error.include-message=always` on Boot 3.5, `spring.web.error.include-message=always` on Boot 4.0, `server.servlet.context-path=/rvapp`, `spring.mvc.problemdetails.enabled=true`. Boot 4 ignores `server.error.include-message`. Boot 3 ignores `spring.web.error.include-message`. The context-path profile's seven HTTP exchanges matched, including the health check under `/rvapp`.
- JSON reads refused because the type is unreadable. Judgement, from the witness flags and the accessor table, not from a per-id log: `Poly` (3 cases, `@JsonTypeInfo`), `Bag` (2 cases, `@JsonAnySetter`), `PointRec` (4 cases). The first two are the README's named refusals. `PointRec` is a record registered with `jsontest.Bean` and no creator function. The pack's own `recorder.json.Point` fixture supplies a creator and passed in the maker suite. I did not re-run `PointRec` with a creator, so those four are a harness gap unless a later run shows the creator path failing too.

## Silent acceptance

`ConfigFromProperties` returns success and leaves the config at its defaults for:

- `server.compression.enabled`, `mime-types`, `min-response-size`. HTTP effect measured. See above.
- `server.servlet.encoding.charset`, `force`. HTTP effect measured on Boot 3.5. Boot 4 did not change the recorded charset either.
- `server.tomcat.max-http-form-post-size`, `max-swallow-size`. HTTP effect not measured. A body past Tomcat's default 2MB post limit was not recorded.
- `spring.mvc.format.date`, `spring.mvc.format.date-time`. HTTP effect not measured.
- `spring.jackson.serialization.write-dates-as-timestamps`, `spring.jackson.default-property-inclusion`. The web config reader ignores them. Whether the witness would honour or refuse them was not replayed. `write-dates-with-zone-id` is refused by the witness on Boot 3.5 and is not a Jackson 3 enum constant, so Boot 4 refuses to start while the Go config reader still accepts the property string.
- `spring.mvc.hiddenmethod.filter.enabled`, `spring.mvc.async.request-timeout`, `spring.mvc.log-resolved-exception`, `spring.web.locale`. HTTP effect not measured. Async results are on the README's "not detected" list. The property itself is accepted with no error.

The README's "not detected" list also names `HandlerInterceptor`, `ResponseBodyAdvice`, `RequestBodyAdvice`, custom converters and argument resolvers, async return types, XML, static resources, and global CORS. This review did not build an application that uses each of those. The `String` return is the one that was built, and it changed the status.

## Fixtures

The committed fixtures look genuine for the sample that was re-recorded. The recorder under [rt/web/testdata/recorder](rt/web/testdata/recorder) starts `recorder.App`, and the recheck started that class from installs built with `-PbootVersion=3.5.16` and `4.0.2`. 66 exchanges, both lines, no difference after the documented volatile fields. Judgement: a sample of this size will not catch a hand-edited exchange in a file that was not sampled. The command and the recorder are present, and nothing in the sample looks hand-written.

The reviewer's recordings were produced by the same recorder classes plus the review controllers, from those two Boot versions. They were not edited into agreement.

## Model files

`TestModelProbe` passed inside the maker suite. It generates a `Statuses` class that mentions every `HttpStatus` constant, so a substring scan of the committed probe sources reports those constants, and `HttpHeaders.<init>`, as unmentioned. That scan is a false positive. Judgement, from reading the probe and the generated-status comment in the test, confirmed by the suite passing.

`Extra.java`, a controller the probe does not contain, translated on spring-6.2 (Spring 6.2.19) and spring-7.0 (Spring 7.0.3). Seventeen diagnostics on each line, no export error, Go build skipped because the diagnostics are non-empty. Each diagnostic names the member:

- `ResponseEntity.BodyBuilder.cacheControl(CacheControl)`
- `MediaType` has no model entry with a Go type
- `HttpHeaders.setContentType`, `setBearerAuth`, `setBasicAuth`, `getContentType`, `setContentLength`, `getVary`
- `MediaType.parseMediaType`, `includes`, `isCompatibleWith`
- `UriComponentsBuilder.build(boolean)`
- `HttpServletRequest.getCookies` and `Cookie`
- `ProblemDetail.getProperties`

That is a loud refusal at translate time. It is what the contract asks for when a modelled type does not implement a member.

## Security seam

`TestSecuritySeam` in [rt/web/webjava/seam_test.go](rt/web/webjava/seam_test.go) loads rt/security's Boot 3.5 fixtures for configurations `basic` and `extra`, builds a Go app with `security.UseVersion("6.5.11")` and `FilterChainProxy` in the servlet filter hook, and compares every exchange: status, headers except hop-by-hop transfer headers, and body. `refusedByGo` skips a `400` whose body is `400 Bad Request` when the method is `CONNECT` or Go produced that body, and fails the test if Spring's status was below 400. The README's count is 241 exchanges, 238 compared, 3 refused by Go's HTTP server. The test passed inside `go test ./rt/web/...`. I did not re-count the 241 or re-run the test on its own. The test does not cover Boot 4, and it does not cover a filter the security fixtures do not record.

## What this review did not measure

- A body larger than Tomcat's default post limit.
- A clean upgrade / websocket forwarding. The capture collided with the previous `Expect: 100-continue` request.
- HTTP behaviour of `spring.mvc.format.*`, the hidden-method filter, the async timeout, `log-resolved-exception`, `spring.web.locale`, and the two Jackson properties other than zone id.
- Trailers on a proxied response, as a separate upstream response.
- Re-recording the whole committed fixture set. The sample is 66 exchanges per line.

## Measured and judgement

Measured: the maker suite, the 66-exchange recheck, the review recordings, the replay counts and every disagree row above, the cycle stack overflow, the proxy captures, the Tomcat status pairs, the `ConfigFromProperties` outcomes, the `Extra.java` diagnostics, and the security test's comparison rules as source plus its pass inside the suite.

Judgement: the 14 status keys are one bug (a non-`@ResponseBody` `String` written as a body). The nine JSON refusals split into five declared refusals and four `PointRec` reads the harness did not give a creator. The `HttpStatus` "unmentioned members" list is a bad scan. A 66-exchange sample does not prove every committed fixture byte.
