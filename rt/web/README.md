# rt/web: Spring MVC and Boot's error handling

`rt/web` is the Go side of Spring MVC under Spring Boot: which handler
the `DispatcherServlet` chooses, argument binding, response writing,
exception resolution, Boot's error response, bean validation of request
bodies, CORS, and the servlet container around them (sessions, the
error dispatch, the filter hook). A request whose mapping is not
converted is proxied to the original Java service.

JSON is [rt/json](../json/README.md). Spring Security is
[rt/security](../security/README.md); it plugs into the filter hook.

## What each line claims

`Config.Boot` takes the Boot line. Each line is claimed for the profile
families recorded on it, and for no others; a configuration the line was
not recorded with is refused by name or, for a property, refused unless
it is the default.

| Line | Spring Boot / Framework / Tomcat / Jackson | Claimed for |
|---|---|---|
| 3.5 | 3.5.16 / 6.2.19 / 10.1.55 / 2.21.4 | every profile family (61 replayed), the property classification, the harmless rounds |
| 4.0 | 4.0.2 / 7.0.3 / 11.0.15 / 3.0.4 | every profile family (59 replayed), the property classification, the harmless rounds |
| 4.1 | 4.1.2 / 7.0.10 / 11.0.27 / 3.1.7 | every profile family except `jp-removed` (52 replayed, 5 refused as a whole); the property classification, every harmless property recorded on the line (`harmless-41`) |
| 4.2 | 4.2.0 / 7.1.0 / 11.0.27 / 3.1.8 | the same as 4.1 (`harmless-42`) |

Jackson on 4.1 and 4.2 is Jackson 3.1: [rt/json](../json/README.md)
claims it, with its nine new features and `maxStringLength` refused by
name for any value but the default.

## Evidence

Everything below is **measured** unless marked otherwise. The oracle is
real Spring Boot: the recorder under
[testdata/recorder](testdata/recorder) is a Spring Boot application, and
[testdata/fixtures](testdata/fixtures) holds what it answered. No
fixture is written or edited by hand.

| Line | Recorded from | Exchanges replayed | Profiles |
|---|---|---|---|
| `boot-3.5` | Boot 3.5.16, Spring 6.2.19, Tomcat 10.1.55, Jackson 2.21.4, Hibernate Validator 8.0.3 | 37,024, and 159 in `webjava` | 61 |
| `boot-4.0` | Boot 4.0.2, Spring 7.0.3, Tomcat 11.0.15, Jackson 3.0.4, Hibernate Validator 9.0.1 | 37,024, and 159 in `webjava` | 59 |
| `boot-4.1` | Boot 4.1.2, Spring 7.0.10, Tomcat 11.0.27, Jackson 3.1.7, Hibernate Validator 9.1.5 | 35,252, and 159 in `webjava` | 52, and 5 refused whole |
| `boot-4.2` | Boot 4.2.0, Spring 7.1.0, Tomcat 11.0.27, Jackson 3.1.8, Hibernate Validator 9.1.6 | 35,252, and 159 in `webjava` | 52, and 5 refused whole |

The counts are what `TestFixtures` replays, summed over the profile directories; the profiles it leaves to `rt/web/webjava` (`wrap` 28, `dispatch` 16, `corserr` 115 per line) are the second figure. A recording also holds rows left on Java and rows kept for comparison, which the log line of each profile counts. Every one of the 52 profiles of 4.1 and 4.2 replays with 0 exchanges differing; the profiles refused as a whole are `compress`, `latin`, `session-samesite`, `viewadvice` and `whitelabel` (the same refusals as on 3.5 and 4.0, replayed as the refusal). The 4.1 and 4.2 lines were recorded in the fifth repair, all profiles but `jp-removed` (a property Boot 4.1 removed: the recorder does not start); the harmless rounds and `listener` followed in the sixth repair.

**4.1 against 4.2.** The two lines were recorded separately and every difference of an exchange was kept: of 35,480 compared exchanges 137 differ in status, and the rest of what differs is headers and bodies. rt/web separates them with `Config.Boot`: Framework 7.1 (4.2) `Accept-Query` and `QUERY` on an `OPTIONS` answer, relative redirects by default, `Allow` and `Accept` listing in another order, no wildcard `Content-Type` 500, `+0x10` read as a hexadecimal integer, a form body bound to a `Map`, a JSON answer from a plain return framed by the buffer rule rather than chunked, `ProblemDetail.instance` left out, and a 302 where 4.1 answers 404 for a redirect to `/../x`. rt/json sees none of it: its 4.1 and 4.2 fixtures are identical (100 files, 0 differences once the version fields are set aside).

`TestFixtures` builds the recorder's Go side for each recorded profile
from the witness dumps recorded with it, the way generated code does
([webtest](webtest/adapter.go)), and replays every exchange: status,
every header, how the body was delimited (chunked, a `Content-Length`
of that value, or neither: "Response framing"), the body as text, and
whether the server dropped the connection mid-body. Only `Date`,
`Connection` and `Keep-Alive` are never recorded. The framing was added in
the third repair and every 3.5 and 4.0 recording was made again, so
every profile of those lines has it; the 4.1 and 4.2 recordings were made
after it and have it too.
The exchanges that belong to an operation the pack refuses by name
(below), to a request it refuses, or to declared residue are not
compared; the test's log line for each profile counts them, and a
profile whose whole configuration or registration is refused is
replayed as that refusal (`refusedProfiles`).

By request list (each line): routing 62, conditions 296, bind-path 219,
bind-param 390, bind-header 66, bind-body 276, response 162, errors
164, advised 168, validation 72, api 207, pilot 78. The profiles are
`default`, `errors` (the `include-*` error properties), `problem`
(`spring.mvc.problemdetails.enabled`), `catchall` (a global
`@ExceptionHandler(Exception.class)` advice), `jackson-a` (another
mapper configuration) and `pilot` (a context path and the pilot
service's advice).

The repair of the first review added these profiles, recorded on both
lines (each is a Spring Boot profile of the same recorder; the
controllers are under `recorder.rv`):

| Profile | What it records | Replayed as |
|---|---|---|
| `views` | a `@Controller` whose methods return a view name or a model, beside methods whose results are bodies | the view-returning controller is refused by name; the bodies are compared |
| `viewadvice` | `@ControllerAdvice` returning a `String` without `@ResponseBody` | registration fails naming the method |
| `bodyadvice` | advice whose results are bodies (`@ResponseBody`, `@RestControllerAdvice`, `ResponseEntity`) | compared |
| `async` | `Callable`, `DeferredResult`, `CompletableFuture`, `StreamingResponseBody`, `SseEmitter` | refused by name |
| `rvbind` | path variables named `{item-id}`, `{item_id}`, `{ItemID}`, `{naïve}`, `{a$b}`, `{*rest-of}`, a hyphenated name with a regex, a Java name that differs from the template's | compared |
| `rvjson` | self-reference, a two-object cycle, a map that holds itself, a finite chain deeper than the limit, the size of the partial output at which Tomcat commits, beans read and written back (initialisers, constructor and setters that compute, a record) | compared |
| `container` | the 8192-byte request-head limit (one header, two, many, the request line), the targets Tomcat refuses, `CONNECT`, `TRACE`, a form body at and past 2MB, multipart | compared; five requests are declared residue |
| `headerlimit` | `server.max-http-request-header-size=16KB` | compared |
| `errcfg` | `include-path=never` and a custom `path` | compared |
| `reasons` (and `problem`) | the reason phrase of 36 statuses in Boot's error body and in a problem's title (`/err/rse?code=`), including the ones Spring 7 renamed (413, 422) or dropped (419, 420) | compared |
| `removed` | seventeen properties Boot has removed (deprecation level `error`), a 9000-byte header, a 404, non-ASCII text | compared: the answers are those of an application that sets nothing |
| `compress`, `latin`, `whitelabel` | `server.compression.*`, `server.servlet.encoding.*` and `spring.servlet.encoding.*`, `server.error.whitelabel.enabled=false` | the configuration is refused by name; what Spring did is recorded as the reason |
| `jackson-zone` | `spring.jackson.serialization.write-dates-with-zone-id` (Boot 3 only) | `rt/json` refuses the mapper by name |

The repair of the second review added these (each is a profile of the
same recorder, recorded on the lines named):

| Profile | What it records | Replayed as |
|---|---|---|
| `session`, `session-*` (3.5, 4.0, 4.1, 4.2) | the session cookie under each `server.servlet.session.*` setting (`name`, `domain`, `path`, `secure`, `http-only`, `max-age`, `partitioned`, `timeout`, `tracking-modes`), with and without a context path, and `server.tomcat.use-relative-redirects`; `sendRedirect` of an absolute, a relative, a `..` and a climbing-out target | compared; the order of `Max-Age` and `Expires` and the `Partitioned` attribute follow the line |
| `wrap` (all four lines) | a servlet filter that wraps both the request (method, headers) and the response (status, headers, content type), through the normal and the error dispatch, registered with a dispatcher set, an order and URL patterns | compared |
| `xmlroute` (all four lines) | `produces=application/xml` mappings beside converted ones, and the same requests with an `Accept` that names XML | the XML mapping is refused by name; every sibling route answers as Spring does |
| `hp-*` | one error or context property at a time over `hp-base` | compared; shows each honoured property has an effect |
| `jp-*` | one `spring.jackson.*` property at a time over `jp-base`, with rt/json's `property-effects.txt` | compared |
| `harmless-3`, `harmless-4`, `harmless-41`, `harmless-42` | every harmless property of the line (3.5, 4.0, 4.1, 4.2) set at once (generated: `JAGO_GENERATE=1 go test -run TestHarmlessProfileIsGenerated`); a file carries `# only-boot=<line>` | compared with `default`: identical |
| `listener` | no property: the recorder is started with `--server.address=127.0.0.1 --server.port=P` and the driver probes it (`listener/probes.txt`: accepts a connection and an HTTP request there, none on another port of the address, none on `[::1]`) | `TestListenerPropertiesHaveEffect`, every line |
| `gen`, `gen2`, `gen3` and the `*xml` ones | the request generator (below) | compared |

The repair of the third review added these (3.5 and 4.0, except where
stated; the profiles are Spring Boot profiles of the same recorder):

| Profile | What it records | Replayed as |
|---|---|---|
| `cond` | `ResponseEntity` with ETag and Last-Modified (strong, weak, a tag with a comma, an unquoted tag, a bad or obsolete date, no body, status 201) to GET, HEAD, PUT, POST, DELETE and PATCH, with `If-Match`, `If-Unmodified-Since`, `If-None-Match` and `If-Modified-Since` alone, in pairs and repeated, with tags and dates of every form (lists, `*`, quoted commas, malformed, RFC 850, asctime, lenient and zone variants): 4,200 requests per line, generated by `testdata/requests/cond.gen.py` | compared |
| `dispatch` | a `Filter` bean, `FilterRegistrationBean`s with and without dispatcher types and URL patterns, `OncePerRequestFilter`s (default and with `shouldNotFilterErrorDispatch` false) as beans and registrations, a `DelegatingFilterProxyRegistrationBean`, each appending the dispatcher type it saw, against REQUEST, ERROR by `sendError`, ERROR by an exception, ERROR by no mapping, and a direct `/error`: 16 requests | `rt/web/webjava` `TestFilterDispatch` |
| `corserr` | a preflight request denied with `sendError` by a filter and by a handler, for a mapping with and without CORS configuration, with 401, 403, 404 and 500, and the simple requests beside it: 115 requests | `rt/web/webjava` `TestCorsErrorDispatch` |
| `converters` | a YAML and a JAXB converter installed beside Jackson (the recorder built with `-Pconverters`: Spring's own `MappingJackson2YamlHttpMessageConverter` / `JacksonYamlHttpMessageConverter` and `Jaxb2RootElementHttpMessageConverter`), handlers returning a String, a bean, bytes and nothing, with no `produces`, `produces` JSON, YAML and both, and bodies read as a bean and as text, each with `Accept` (none, `*/*`, JSON, YAML, XML, `text/*`, quality values, an unparseable one) and `Content-Type` (none, JSON, YAML, XML, text, a form, `+json`, unparseable): 273 requests, and 281 more (`converters2`) for `produces` and `consumes` in every combination and the errors of `boom` | an upstream stands in for Java; what the pack answers equals Spring's, the rest is forwarded or refused by name (`TestFixtures` logs the counts per list, `TestForeignConverterWithoutUpstream`, `TestForeignConverterFacts`) |
| `problemneg`, `problemnegc` (all four lines) | a `ProblemDetail` returned by a handler, by `ResponseEntity`, by an `@ExceptionHandler` and by Boot's problem-details handler for an `ErrorResponseException` and a missing parameter, beside an ordinary bean, a map of fixed temporal values and Boot's error body; each mapping with and without `produces=application/json`, against `Accept` absent, `*/*`, JSON, `application/problem+json`, XML, YAML, two quality lists and an unsupported type: 162 requests. `problemnegc` is the same application built `-Pconverters` | compared. A `ProblemDetail` is `application/problem+json` for every `Accept` when the mapping declares no `produces`, and `application/json` when it declares JSON and `Accept` is compatible, with or without the YAML converter. On `problemnegc` an ordinary bean, the temporal map and Boot's error body are YAML when the client says nothing; those requests are forwarded or refused by name (`TestProblemNegContentType`) |
| `scalars` | the scalar generator (below): 6,000 requests | compared |
| `harmless-3-r1` to `r6`, and the same for `harmless-4`, `harmless-41`, `harmless-42` | six rounds of values for every property classed harmless ("Configuration properties"), over `harmless-sample.txt` (177 requests) | compared with `default` |
| `gen4`, `gen5` | two more seeds of the request generator | compared |

`testdata/httpstatus` holds `HttpStatus` of each line, read out of the
recorder builds by `HttpStatusTable.java` (the reason phrases and status
names the pack uses are generated from it); `testdata/pathvars` holds
what each line's `PathPatternParser` makes of variable names;
`testdata/configmeta` holds the properties each line's Boot jars bind.

Other tests:

- `TestSecuritySeam` ([webjava](webjava/seam_test.go)): rt/security's
  filter chain in this pack's filter hook, in front of the security
  recorder's controller registered as `rt/web` routes. It replays
  rt/security's own Boot 3.5 recordings of two configurations through
  this pack's container: 241 exchanges, 238 compared in full (the four
  whose body Boot's error controller negotiates from `Accept` included),
  3 refused by Go's HTTP server before any handler runs (below).
- `TestProxyForwardsWhatTheClientSent`, `TestProxyPipelined`,
  `TestProxyUpgrade`, `TestProxyRefusesWhatItCannotForward`,
  `TestProxyAgainstTomcat` ([proxy_test.go](proxy_test.go),
  [proxy_tomcat_test.go](proxy_tomcat_test.go)): the proxy forwards the
  bytes of the request, and refuses by name what it cannot. The last
  one holds the **same raw requests** (`testdata/proxy/cases.txt`:
  `Trailer` on a request with a `Content-Length`, `Content-Length: 0004`,
  a repeated header, a header name in odd case, folded and spaced
  values, chunked bodies with extensions and trailers, `Expect`,
  pipelining, an upgrade) sent to Tomcat directly and through the proxy
  to Tomcat, recorded on Boot 3.5, 4.0 and 4.2 (`fixtures/boot-*/proxy.json`),
  and compares what the service received byte for byte.
- `TestHonouredPropertiesHaveEffect`, `TestHarmlessPropertiesChangeNothing`,
  `TestEveryBindablePropertyIsClassified` and the others in
  [properties_test.go](properties_test.go): see "Configuration
  properties".
- `TestSessionCookieExpires`, `TestSessionExpiry`, `TestSessionRefusals`,
  `TestErrorTimestampFollowsTheBootLine` ([session_test.go](session_test.go)).
- `TestFilterDispatch`, `TestCorsErrorDispatch` ([webjava/dispatch_test.go](webjava/dispatch_test.go), [corserr_test.go](webjava/corserr_test.go)): the defaults of a filter registration, and a preflight request denied with `sendError`.
- `TestWitnessesAreCurrent`, `TestWitnessReferenceIsFresh` ([provenance_test.go](provenance_test.go)): a committed witness lacks no field the recorder writes now (below).
- `TestForeignConverterWithoutUpstream`, `TestConverterPlanNeedsTheInventory` ([converters_test.go](converters_test.go)).
- `TestFilterWrappers`, `TestFilterRegistration`
  ([webjava/wrap_test.go](webjava/wrap_test.go)): the filter hook.
- `TestConvertersAreChecked` ([model_test.go](model_test.go)): the
  message converters of the application are those this pack models.
- `TestModelNamesRealMembers`, `TestModelProbe`: the model files name
  real members (281 entries, by reflection on Spring 6.2.19 and 7.0.3),
  and a probe class that uses every member with a Go template
  translates without a diagnostic and the emitted Go builds, on both
  lines.
- `TestJDKBinding`: the binding of rt/json to rt/java's value types
  writes and reads each kind of value.

What varies between two runs of the same Spring application is
compared without that part, and only that part: the clock; lists Spring
builds from hash sets or hash maps (`Allow`, `Accept`, the acceptable
representations of a 406, the unmet `params` conditions, binding errors
and constraint violations); a `String[]`'s identity hash; and, on
Jackson 2, the order of the members of a binding error (reflection
order). On Boot 4 the text of Jackson's own messages is masked
([rt/json](../json/README.md), "Jackson 3").

```bash
GOWORK=off go vet ./rt/web/... ./rt/json/... &&
GOWORK=off go test ./rt/web/... ./rt/json/...
```

## Differential generator

[internal/gen](internal/gen/main.go) draws requests over the mappings the
witness reports (the profile's `witness-mvc.json`): a path filled in from a
mapping's pattern, a method (the mapping's, a method it does not map, an
odd one), query parameters (those a `params` condition tests, repeated
names, an empty name, a bad percent escape), `Accept` (the mapping's
`produces`, lists, wildcards, quality values, XML), `Content-Type` (the
mapping's `consumes`, others, with and without a charset), the headers a
`headers` condition tests, and a body. The
lists are committed under `testdata/requests` and recorded like any
other:

| List | Seed | Requests | Profile |
|---|---|---|---|
| `gen-default.txt` | 20261211 | 4,000 | `gen` |
| `gen-xml.txt` | 20261212 | 2,000 | `genxml` (an XML mapping beside the others) |
| `gen-default-seed7.txt` | 7 | 3,000 | `gen2` |
| `gen-xml-seed8.txt` | 8 | 1,500 | `gen2xml` |
| `gen-default-seed99.txt` | 99 | 3,000 | `gen3` |
| `gen-xml-seed100.txt` | 100 | 1,500 | `gen3xml` |
| `gen-default-seed4242.txt` | 4242 | 3,000 | `gen4` |
| `gen-default-seed5150.txt` | 5150 | 3,000 | `gen5` |

21,000 requests, each recorded on Boot 3.5 and 4.0, compared on status,
every header and the body: **0 differences**. The first two seeds
drove the repairs below; the others were drawn after them, unseen, and
found and drove more; the last (`gen5`) found nothing in the pack (a repeated `params` condition on a non-matching
method, the charset of `produces`, `Accept-Query` on a Boot 4.2 `OPTIONS`,
a semicolon in a direct-lookup path, what `ETag` and `Last-Modified`
do on a 406, the `Accept` of the 415 for a `String` body whose `Content-Type`
does not parse). `gen5`'s one difference was in the test's own `Throwable`
class table, which did not know that Tomcat's `InvalidParameterException` is
an `IllegalStateException` (rt/web's table does). The one shape left out of the lists is the Boot 4 `HEAD`
with a bad percent escape ("Declared residue"). Regenerate with
`go run ./internal/gen -dump testdata/fixtures/boot-3.5/default/witness-mvc.json -profile P -seed N -count N -out testdata/requests/<name>.txt`
(see its header), then record the profile.

### The scalar generator, and where Go's library stands in for Java's

`go run ./internal/gen -scalars` writes requests in which every handler
parameter (path variable, query parameter, header, cookie, `@RequestBody`
scalar) takes a value from the input classes of
[internal/gen/scalars.go](internal/gen/scalars.go): ASCII integers with
signs, zeros, radix prefixes, separators and every overflow; digits of
other scripts (fullwidth, Arabic-Indic, Devanagari, Thai, mathematical,
superscripts, Roman numerals, circled); whitespace of every Unicode kind
(em, thin, figure, narrow no-break, ideographic, no-break, NEL, the ASCII
controls); boolean words in other cases and scripts (Kelvin sign, dotless
and dotted i, long s, fullwidth); UUIDs with signs and scripts; enum names
with spaces; dates and decimals. One list of 6,000 requests
(`scalars-seed20261213.txt`, profile `scalars`) is recorded on both lines
and replayed with **0 differences**. It found, and the pack now has: the
number parsing of the JDK (`Character.digit` for the digits of every
script, whitespace removal by `Character.isWhitespace`, the messages of
`Integer.parseInt`, `Integer.decode`, `Long.parseLong`, `new BigInteger`),
header values read as ISO-8859-1 and cookies as UTF-8 by Tomcat's own
RFC 6265 parser, list elements trimmed only when they come from one
string, an `Optional` that converts the first of several values, the
fallback editors' null for a text of whitespace (and not for one element
of an array), and the form post re-encoded when it is read as a body.

The sweep of Go library calls that stand in for something Spring or the
JDK does in Java, in rt/web and rt/json (what is not in the table is
matched by construction: a constant, an index, text this package writes):

| Site | Java routine | How it is matched |
|---|---|---|
| `bind.go` integral parameters (`parseInteger`) | `NumberUtils.parseNumber`: `StringUtils.trimAllWhitespace`, `Integer.decode`/`valueOf` and the Byte, Short, Long forms | ported ([numparse.go](numparse.go), [javautil.go](javautil.go)); `scalars`, both lines |
| `bind.go` `BigInteger`, `BigDecimal` | `new BigInteger(String)`, `new BigDecimal(String)` | ported (groups of nine digits and their messages; digits of every script mapped) and `json.ParseDecimal`; `scalars` |
| `bind.go` `float`, `double` | `Double.valueOf` | `json.ParseJavaDouble`, ASCII digits only as Java's; `scalars` |
| `bind.go` `boolean` | `StringToBooleanConverter`: `trim`, `toLowerCase(Locale.ROOT)` | `javaTrim` and Go's `ToLower`; the words contain no letter the two lower-case differently (Kelvin sign, dotless and dotted i, long s are in `scalars`) |
| `bind.go` `UUID` | `UUID.fromString` (JDK 21): `Long.parseLong` over five ranges | ported with its messages; `scalars` |
| `bind.go` enums | `Enum.valueOf(source.trim())` | `javaTrim` and the constant map; the fallback editor's empty name |
| `bind.go` `Instant` without a format | `Long.valueOf`, `ISO_INSTANT` | `parseJavaInteger`; rt/json's formatter |
| `bind.go` `java.time` | `DateTimeFormatter`, `ISO_*` | rt/json's port of the formatter, held by rt/json's recordings and by `scalars` |
| `bind.go` list and array elements | `StringUtils.commaDelimitedListToStringArray`, `trim` | split at commas, `javaTrim` for one string only |
| header values (`Ctx.headers`, `getHeader`) | Tomcat decodes header bytes as ISO-8859-1 | `latin1String`; `scalars` |
| the Cookie header | `org.apache.tomcat.util.http.parser.Cookie` (RFC 6265, the octets it allows, quoted values, a name without `=`), UTF-8 | ported ([cookies.go](cookies.go)), not `net/http`'s; `scalars` |
| query and path decoding (`parseQuery`, `parsePath`) | Tomcat's UTF-8 decoding and its errors | ported earlier; `routing`, `container`, every generator (`%zz`, `%C3`, `+`) |
| media types (`media.go`) | `MediaType.parseMediaType`, `MimeTypeUtils` | a port; every generator draws `Accept` and `Content-Type` |
| charset names (`strings.ToUpper`) | `Charset.forName` | the three charsets the pack reads (UTF-8, ISO-8859-1, US-ASCII) by ASCII name; others are refused; non-ASCII names are not drawn (named limit) |
| date headers (`datefmt.go`) | `FastHttpDateFormat` (three lenient `SimpleDateFormat`), `ServletWebRequest.parseDateValue` | ported; the zone forms that need no zone table (GMT, UTC, the US abbreviations, `+hhmm`, `+hh:mm`): another name is unparsed here and may not be in Java (named limit); `cond` has 30 date forms |
| `Last-Modified` output | `HttpServletResponse.setDateHeader`, `FastHttpDateFormat.formatDate` | `time.Format(http.TimeFormat)` in UTC, whole seconds; `cond` |
| the form re-encoding | `URLEncoder.encode` | ported (`javaURLEncode`); `converters` |
| `Accept-Language` / `Content-Language` | `Locale` | only the first tag is used, to name the language of the error page |
| `server.max-http-request-header-size`, sizes in properties | `DataSize.parse` | `strconv.ParseInt`: a value is written by the owner in ASCII; a script digit would stop Spring Boot's binder either way (named limit) |
| `strings.EqualFold` for CORS origins and methods | `String.equalsIgnoreCase` | agree for ASCII and the folds Java has; non-ASCII origins are not drawn (named limit) |
| `strconv.Itoa`, `FormatInt` of numbers written out | `Integer.toString`, `Long.toString` | ASCII digits, a minus sign: identical |
| rt/json scalars | `NumberInput.parse*`, `Character.digit`, `BigDecimal`, `Double.parseDouble`, `StdDateFormat` | rt/json's ports and its `-classes` generator ([../json/README.md](../json/README.md)) |

## Re-recording

Needs a JDK (21 was used) and Gradle. The build goes under the
directory `scratch-root` prints; nothing is written outside the
fixtures.

```bash
id=$(cv -d -label web-record web-record)                     # Boot 3.5.16
id=$(cv -d -label web-record web-record bootVersion=4.0.2)   # the pilot's line
timeout 590 cv -wait "$id"
```

`web-record` builds the recorder for that Boot version (`web-recorder`),
boots it once per profile on a free port with the JVM pinned to UTC and
en-US, sends every request of [testdata/requests](testdata/requests)
(`@@ profiles=` says under which profiles), saves the witness dumps for
the types in [testdata/witness.txt](testdata/witness.txt), and records
the JSON cases of rt/json the same way. A fixture directory is named by
Boot line and profile. The driver is
[internal/record](internal/record/main.go); it and the tests send
through the same function, so the bytes on the wire are the same.

A request list is line-based: `METHOD target`, headers, `> body`,
`>> "a Go-quoted body"`, `@ option`; blocks are separated by blank
lines. A request target, a header value or an option may carry
`${repeat:c:n}` (n copies of c), and `@ body-repeat=c:n` appends that
many to the body lines, so a request of megabytes is a line of the list
and of the fixture; `@ raw="..."` sends exactly those bytes (a request
line without a version), and a reply that is not HTTP is recorded with
status 0; `@ refused=<what>` marks a request the pack must refuse by
name, and `@ residue=<name>` one whose Go answer is pinned
(Declared residue). A response whose chunked body the server never
finished is recorded with `aborted`.

The tables derived from the Boot jars are regenerated from the recorder
builds the same way (the recorder `lib` directory is
`install/recorder/lib` of the build):

```bash
testdata/httpstatus/record.sh <lib> 3.5 && testdata/httpstatus/record.sh <lib4> 4.0 && go run ./internal/genstatus
testdata/pathvars/record.sh   <lib> 3.5 && testdata/pathvars/record.sh   <lib4> 4.0
go run ./internal/genconfig -extract <lib> -line 3.5 && go run ./internal/genconfig -extract <lib4> -line 4.0 && go run ./internal/genconfig
``` Profiles whose properties exist on one Boot major only carry
`# only-boot=<major>` and are skipped on the other (`jackson-b`,
`jackson-c`: Boot 4 cannot bind their `spring.jackson.*` names).

## What is implemented

- **Mapping.** `PathPattern` (literals, `?`, `*`, `{var}`,
  `{var:regex}`, `{*rest}`, `**`), no trailing-slash matching; method,
  `params`, `headers`, `consumes` and `produces` conditions with
  negation; best-match order and ambiguity as
  `RequestMappingInfo.compareTo`; what Spring answers when nothing
  matches (405 with `Allow`, 415 with `Accept`, 406, 400, OPTIONS, the
  resource handler's 404).
- **Arguments.** `@PathVariable`, `@RequestParam` (query and form),
  `@RequestHeader`, `@CookieValue` with `required` and `defaultValue`;
  conversion to the primitives and their boxes, `String`, `BigDecimal`,
  `BigInteger`, `UUID`, enums, `java.time` types under
  `@DateTimeFormat`, `List`, arrays, `Optional`, `Map<String,String>`;
  Spring's type-mismatch and missing-value exceptions with their
  messages. `@RequestBody` as JSON or text, `required`, `Optional`.
- **Validation.** `@Valid`/`@Validated` bodies with the standard
  constraints and Hibernate Validator's English messages, cascading,
  container elements, Spring's error codes; custom constraints through
  the application's own `ConstraintValidator`; constraints on handler
  parameters of a controller under `@Validated`
  (`ConstraintViolationException`).
- **Responses.** `String`, `void`, `@ResponseBody` values,
  `ResponseEntity`, `ProblemDetail`, `byte[]`, `@ResponseStatus` with
  and without a reason; content negotiation, the conditional-request
  headers of an entity, the `Content-Disposition` Spring adds against
  reflected file download.
- **Conditional requests** ([conditional.go](conditional.go), [datefmt.go](datefmt.go)):
  `HttpEntityMethodProcessor.isResourceNotModified` and
  `ServletWebRequest.checkNotModified` of Spring 6.2 and 7.0 (the two are
  the same), with `ETag.parse` and its strong and weak comparison, for a
  `ResponseEntity` with status 200 to a GET or HEAD: the validators leave
  the entity's headers and come back formatted, `If-Match` and
  `If-Unmodified-Since` are judged before `If-None-Match` and
  `If-Modified-Since`, a wildcard counts only for an unsafe method, 304
  for GET and HEAD, 412 where a precondition fails, the dates parsed by
  Tomcat's `FastHttpDateFormat` (three lenient `SimpleDateFormat`
  patterns, trailing text ignored, a number of any script's digits, the
  zone forms of `z`) and then, for an Internet Explorer value, Spring's
  own. A `PUT`, `POST` or `DELETE` returning a `ResponseEntity` is not
  evaluated at all: Spring does not. `ShallowEtagHeaderFilter` and
  `WebRequest.checkNotModified` have no model entry (closure blockers), so
  an application that uses them is refused at translation, by name.
- **Exceptions.** `@ExceptionHandler` in the controller, then advice in
  order with their selectors, the nearest declared type first, causes
  included; a handler that itself throws; `ResponseStatusException`,
  `@ResponseStatus` on an exception class, `ErrorResponse` exceptions,
  `ProblemDetail` under `spring.mvc.problemdetails.enabled`; what is
  left unresolved leaves the servlet.
- **Boot's error handling.** The JSON body under the `include-*`
  properties, the whitelabel page, `/error` requested directly.
- **CORS.** `@CrossOrigin` as the witness resolved it: simple requests,
  preflight, rejection.
- **The container.** A context path; sessions and the session cookie
  (name, `Domain`, `Path` (the context path by default), `Secure`,
  `HttpOnly`, `Max-Age` and `Expires` in the order Tomcat 10.1 or 11
  writes them, `Partitioned` where Tomcat writes it, `SameSite` refused),
  the session's idle expiry (`server.servlet.session.timeout`);
  `sendError` followed by the error dispatch through the filters (the
  dispatch's `getMethod` is `GET` on Tomcat 11, the request's own on 10.1);
  `sendRedirect` as Tomcat's `Response.toAbsolute` makes it, relative on
  Boot 4.2 or under `use-relative-redirects=true` (HTTP/1.0 requests stay
  absolute), a target that climbs out of the context answered 404; what Tomcat refuses before Spring sees it
  (TRACE, `CONNECT`, an encoded slash, backslash or NUL, a fragment, an
  escape that is not UTF-8, a path outside the context), with its error
  page; the limit on the request line and headers (8192 bytes in all,
  `server.max-http-request-header-size`: 400 and Tomcat's page past it);
  a form body past 2MB (Tomcat 10 parses none of it, Tomcat 11 answers
  413 when a parameter is read); what Tomcat has already sent when a
  response body fails half way (the partial JSON, closed, is a 200 once
  more than its 8192-byte buffer has been written).
- **Proxying.** With an upstream configured, every request the Go side
  has no converted handler for goes to the Java service **as the client
  sent it**, and the service's answer comes back as it wrote it
  ([proxy.go](proxy.go), [rawconn.go](rawconn.go)). Go's HTTP server
  parses a request before any handler sees it (it canonicalises header
  names, loses their order, merges repeated headers, trims values,
  rewrites `Content-Length`, moves `Transfer-Encoding` and `Trailer` out
  of the header map), so a proxy built on the parsed request forwards
  something else. `web.Listen(ln)` wraps the listener: it reads the
  byte stream beside the server, finds each request head, frames the
  body that follows (`Content-Length`, or chunks and trailers) and keeps
  the head. A proxied request takes the connection over, forwards the
  head byte for byte and the body as it was framed (nothing is added: no
  `Accept-Encoding`, no `User-Agent`, no `X-Forwarded-For`; `Expect:
  100-continue` is held until the service answers), and relays the
  service's own bytes (its status line, its reason phrase or none, its
  headers, the body whole, whether chunked, compressed or close-delimited;
  a `101` as a tunnel in both directions). One connection to the service
  is kept per client connection; requests pipelined behind a proxied one
  are served afterwards. **The server must be started on the wrapped
  listener** (`srv.Serve(web.Listen(ln))`); on any other connection a
  request that would be proxied is refused with `501` and
  `X-Jago-Not-Converted: the proxy`, never rebuilt from what Go parsed.
  A request the scanner and the server frame differently (a desync) is
  refused by name too. What the proxy cannot carry is declared in
  "Declared residue".
- **Configuration is default-deny** ([properties.go](properties.go)):
  every property the Boot jars bind under `server.*`, `spring.mvc.*`,
  `spring.web.*`, `spring.servlet.*`, `spring.http.*`,
  `spring.jackson.*`, `spring.validation.*` and `spring.resources.*` is
  honoured (with a recording), harmless (with a reason) or refused by
  name; see "Configuration properties" below.

### Response framing

Tomcat delimits a response by what it knew when it committed it, and the
pack reproduces the choice (measured on every recorded exchange of both
lines, `framing` in the fixtures; [app.go](app.go), `flush`):

- a body the **Jackson converter** wrote (a bean, a map, Boot's JSON error
  body, a problem detail) was flushed after it was written, before its
  length was known: **chunked**, and for a HEAD request neither a
  `Content-Length` nor a `Transfer-Encoding`;
- a body a converter that knows its length wrote (**String**, **byte[]**)
  carries its **`Content-Length`**, whatever the size (a 2MB echo has it),
  and a HEAD request the length of the body it did not send;
- any other body (an error page the container wrote, a `sendError` with
  nothing to say) is complete when the handler returns: its
  `Content-Length` while it fits Tomcat's 8192-byte buffer, chunked past it;
- a response the container commits itself before the body (the redirect
  from the context root, a CORS rejection, a body a failed write left
  half sent) is chunked; a HEAD answer with no body written (a 412, a
  304) has no length at all.

Go's server sends the headers in sorted order where Tomcat sends them in
the order they were set (a named limit, "Declared residue").

### Message converters

The converters the application installs, in the order Spring consults
them, are in the witness (`MVCDump.MessageConverters`). `MVCDump.ConverterPlan`
turns them into `Config.Converters`, each marked modelled (ByteArray,
String, Resource, the form converter, Jackson) or not. A dump with no
list is refused (`ConverterRefusal`, `ConverterPlan`): absence of the
evidence is not evidence. An application with a converter this pack does
not model **starts** (when the generator passes the plan: the emitter in
internal/gen still calls `ConverterRefusal` where it should call
`ConverterPlan` and set `Config.Converters`).

**The decision is Spring's own selection, ported** (`converters.go`; the
text of `AbstractMessageConverterMethodProcessor.writeWithMessageConverters`
and of `AbstractMessageConverterMethodArgumentResolver.readWithMessageConverters`
was read in Framework 6.2.19, 7.0.3, 7.0.10 and 7.1.0: the same steps, 7.1
adding only `QUERY` to the methods whose body must match a converter):

- *Writing.* The content type the handler set, else the acceptable
  types of the request (none is `*/*`) against the producible ones (the
  mapping's `produces` condition, else the types every converter that can
  write the type contributes, in order, or `*/*`), their compatible
  intersection sorted by specificity and quality, the first concrete one
  (`application/*` and `*/*` become `application/octet-stream`), then the
  first converter in order that can write the type as that type. With none
  compatible, or none that writes, the answer is a 406 whose `Accept`
  header lists `getSupportedMediaTypes(type)` of every converter: that is
  `HttpMessageConverter.getSupportedMediaTypes(Class)`, empty for a type the
  converter can neither read nor write.
- *Reading.* The request's `Content-Type` (`application/octet-stream` when
  it has none) against the converters in order; the first that can read the
  type as that type reads the body (an empty body is handled without it);
  none is a 415 that lists the same.

A request to a converted operation is **served here** when, in every
world, the answer is one of the modelled converters' and no unmodelled
converter is named in a 406 or a 415. A *world* is a choice of what the
unmodelled converters can read and write where the witness has no fact for
the type (below): each is taken to, and not to; the request is forwarded
unless all worlds give the same answer (the same type selected, the same
modelled converter) and in none of them an unmodelled converter writes,
reads or is listed. That is why a JSON-only mapping (`produces`) answers
here for no `Accept`, `*/*` and JSON, and not for YAML (a 406 that lists
the YAML converter), and why a mapping with no `produces` and a YAML
converter in front answers here for JSON and `application/json, application/yaml`
(JSON is taken first) and not for no `Accept` (YAML is selected).

What goes to Java goes through the proxy, unchanged; with no `Upstream`
it is a `501` with `X-Jago-Not-Converted`, naming the converter.

**What only the run decides** is checked where the answer is written
(`Ctx.foreignWrite`, in `selectMediaType` and Boot's error body): a
`Content-Type` the handler set, the error it raised. Boot's error body is
negotiated without the mapping's `produces`: with a YAML converter first,
real Spring writes that body as YAML when the client says nothing. A
`ProblemDetail` is negotiated without the mapping's `produces` too, and a
YAML converter contributes no media type for it
(`getMediaTypesForProblemDetail` is empty), so the answer stays
`application/problem+json`. The handler has run by then, so the request
cannot be handed to Java: it is refused by name, `501` with
`X-Jago-Not-Converted` and the converter in the text. A handler that sets a
`Content-Type` an unmodelled converter writes is therefore refused, not
forwarded (declared residue: it is not known before the handler runs).

**Measured** (`converters`, recorded on all four lines with the recorder
built `-Pconverters`; the recorder inserts the YAML converter first and JAXB
last — petclinic-rest's order is the opposite, Jackson then its own YAML
converter then JAXB): `converters.json` 273 requests, `converters2.json` 281
(`converters2.gen.py`: mappings that declare `produces` and `consumes` in
every combination of JSON only, JSON and YAML, YAML only and none, against
`Accept` absent, `*/*`, JSON, YAML, JSON and YAML with quality values in
both orders, an unsupported type, and against `Content-Type` absent, JSON,
YAML, XML, text, an unsupported and an invalid type). On each line: **153
of 554 requests are answered here** (85 of the first list, where there were
29; 68 of the second), all equal to Spring's; 396 are forwarded (214 because
of a converter, the rest because no converted mapping matches the request,
which this pack always hands to Java when it has one) and 5 are refused by
name as written by a converter (the errors of `boom` and `boom-json` that
Boot writes as YAML for a client that says nothing). The ones still forwarded for a converter are the requests whose
answer is YAML or XML (writing: 135; reading: 22) or lists them (a 415,
46; a 406, 11); how many of them Spring would answer with Jackson if the
unmodelled converters were known to be unable (JAXB writes only classes
with `@XmlRootElement`) is what the witness's facts decide.

**Converter facts (the reading side is here; the witness does not record
them yet).** Each converter of `MessageConverters` may carry two optional
objects keyed by the type string the dump already uses (`MVCRoute.returns`
and the type of the `@RequestBody` `MVCParameter`, with a `ResponseEntity`,
`HttpEntity` or `Optional` wrapper taken off as the dump spells it) and by
`org.springframework.http.ProblemDetail` and
`java.util.Map<java.lang.String, java.lang.Object>` (Boot's error body):

```json
{ "class": "…Jaxb2RootElementHttpMessageConverter",
  "mediaTypes": ["application/xml", "text/xml", "application/*+xml"],
  "canWrite": { "java.lang.String": { "supported": false, "mediaTypes": [] },
                "com.example.Person": { "supported": true,
                  "mediaTypes": ["application/xml", "text/xml", "application/*+xml"] } },
  "canRead":  { "com.example.PersonIn": { "supported": false, "mediaTypes": [] } } }
```

`supported` is `canWrite(type, null)` (for `canWrite`) and
`canRead(type, null)` (for `canRead`); `mediaTypes` is
`getSupportedMediaTypes(type)`, which is empty for a type the converter can
neither read nor write; `canWrite(type, selected)` is `supported` and a type
of the converter's own (class-less) `mediaTypes` compatible with `selected`.
A type for which the witness has an entry is one world; a type with none is
two (the converter can, and cannot). `TestForeignConverterFacts` checks the
effect with synthetic facts, on 3.5 and 4.2.

### Boot 4.0 against Boot 3.5

Each is selected by `Config.Boot` and held to the `boot-4.0` fixtures.

| | Boot 3.5 | Boot 4.0 |
|---|---|---|
| Error properties | `server.error.*` | `spring.web.error.*`; the old names are ignored |
| `ProblemDetail` | `type` defaults to `about:blank`; members in declaration order | no default `type` (left out); members by name (`detail`, `instance`, `status`, `title`, `type`), then the extension properties |
| Binding error in Boot's body | members in reflection order | fixed order, the tail `bindingFailure`, `code`, `defaultMessage` |
| Error timestamp | `…+00:00` | `…Z` |
| No handler (404) | CORS `Vary` headers added | none |
| Preflight without CORS configuration | 403 `Invalid CORS request` | 200 with the servlet's `Allow` |
| `NoResourceFoundException` message | `No static resource x.` | `No static resource x for request '/x'.` |
| A query parameter that does not decode | ignored | 400, Tomcat's `InvalidParameterException` |
| TRACE | 405, empty | 405 with Boot's error body |
| `ErrorResponseException` message | `type='about:blank'` | `type='null'` |
| Trailing slash | not matched | not matched (same) |
| A preflight request denied with `sendError` (error dispatch) | rejected: 403 `Invalid CORS request` (the error controller has no CORS configuration) | let through to the error page |
| Session cookie, `Max-Age` and `Expires` | `Max-Age` first | `Expires` first |
| `Partitioned` (`server.servlet.session.cookie.partitioned`) | written | not written on 4.0 (written again on 4.1 and 4.2) |
| `OPTIONS` on a mapped path | `Allow` | 4.2 adds `Accept-Query` and `QUERY` to `Allow` |
| `sendRedirect` | absolute | 4.2: relative (as `use-relative-redirects=true` is on) |
| `getMethod` on the error dispatch | the request's | `GET` |

## What fails loudly

Refused by name; the operation then stays on Java (with an upstream) or
answers 501 with `X-Jago-Not-Converted` (without one):

- **a result that is not a body.** A `String` returned without
  `@ResponseBody` (on the method or its class, `@RestController`
  included) is a view name to Spring, and any other object a model
  attribute: Spring forwards, redirects (`redirect:`) or finds no view
  (the static resource handler's 404). This pack does not implement view
  resolution, so such a method is refused: a handler's operation stays on
  Java, a controller's own `@ExceptionHandler` of that kind refuses every
  operation of the controller, and an advice method of that kind fails
  registration, naming the method (`MVCRoute.ReturnRefusal`,
  `MVCHandler.ReturnRefusal`, `MVCAdvice.ReturnRefusal`; recorded in the
  `views` and `viewadvice` profiles). A `void` method counts as a body
  only with `@ResponseStatus` or the response as a parameter. `String`
  is written as text only where `@ResponseBody` says so;
- **asynchronous results**: `Callable`, `DeferredResult`,
  `CompletableFuture`, `WebAsyncTask`, `SseEmitter`,
  `ResponseBodyEmitter`, `StreamingResponseBody`, reactive types (the
  `async` profile);
- **XML**: a converted mapping that produces or consumes `application/xml`,
  `text/xml` or `+xml` (`App.Register`). The refusal is of the operation,
  not of the route: the mapping stays registered with no handler (it
  stays on Java), so what Spring's content negotiation does with it (a
  406 for an `Accept` only XML satisfies, a sibling route chosen or
  rejected by the media types, the `Vary` and `Allow` it contributes)
  is the same as with it in place (`xmlroute`, and 5,000 generated
  requests in `gen*xml`). An application whose message converters are not those this
  pack models (`MessageConverters` in the dump; `TestConvertersAreChecked`)
  is refused at startup naming the converter: Spring's negotiation takes
  its media types from the converter list, and an XML or a custom
  converter changes every route's answer;
- a `java.time` parameter without `@DateTimeFormat` (Spring parses it in
  a locale's short style), `@DateTimeFormat` by style, and conversion to
  a type not listed above;
- `@ModelAttribute`, `@RequestPart` and multipart, `@SessionAttribute`,
  `@MatrixVariable`, `HttpEntity` parameters, `UriComponentsBuilder` as
  a parameter, `Principal`: any parameter without one of the binding
  annotations above. A multipart request to a converted handler is
  answered 501 (or proxied): Spring parses its parts into parameters
  before the handler runs (`container` profile);
- a path variable whose name Spring's `PathPatternParser` refuses
  (`{a.b}`, `{2y}`, `{-a}`: a Java identifier, hyphens after the first
  character) is an error at registration, with Spring's own text;
- Spring MVC's built-in method validation (constraints on the
  parameters of a controller that is not `@Validated`), constraints on
  a return value, validation groups, class-level and composed
  constraints, constraints outside `jakarta.validation.constraints`
  without a translated validator, `flags` on `@Pattern`, an expression
  in a message template. A `@Pattern` expression is compiled with Java's
  default flags, and exactly as Java matches it within the subset of
  [javaregexp.go](javaregexp.go); outside it, as Go reads it, which can
  differ (`\p{L}` follows Go's Unicode version, `[[:alpha:]]` is POSIX in
  Go and a union in Java). A repetition count with a leading zero
  (`a{01}`) is rewritten within the subset and refused outside it, and in
  a path pattern: Go would read it as literal text;
- `@CrossOrigin(originPatterns)`, a headers condition this package
  cannot express, an upstream with a path prefix;
- Boot lines other than 3.5, 4.0, 4.1 and 4.2 (`Config.Boot` takes the
  minor); `jp-removed` (a property 4.1 removed) cannot be recorded;
- a **servlet filter** that wraps the request or the response and then
  reads a part of the wrapper no recording covers (`getRequestURI`, the
  context path, the servlet path, the query string, `getParameter`), or
  changes the method or headers so that the mapping would differ in a way
  this pack cannot represent: refused by name (`501`,
  `X-Jago-Not-Converted`, naming the wrapper method); a filter
  registration whose dispatcher types, order or URL patterns the hook
  cannot honour fails at registration (`webjava.Registration`);
  a wrapper that **delegates** `getParameter` to the container's request
  (rt/security's firewall wrapper) is fine: the container's request answers
  from the container's parameters and never asks the wrapper back
  (`TestWrapperDelegatesGetParameter`, DECISIONS W48);
- **configuration**: every property under a prefix the packs own that is
  neither honoured nor on the harmless list, set to anything but Spring's
  default ("Configuration properties", below);
- **static resources**: `CheckStaticResources` refuses an application
  whose packaged resources hold files under `static/`, `public/`,
  `resources/` or `META-INF/resources/` (`New` calls it when
  `Config.Classpath` is set and there is no upstream).

### Not implemented, and who refuses it

Every feature this pack does not implement has a refuser, and
`TestUnimplementedFeaturesHaveARefuser`, `TestViewReturnsAreRefusedByName`,
`TestXMLRoutesAreRefusedByName` and `TestStaticResourcesAreRefused` show
it. There are two kinds of refuser. A **registration or configuration
refusal** is this package's (the rows marked R). A **closure blocker** is
a framework type with no entry in `packs/models/*.yaml`: the transpiler's
closure analysis cannot translate an application that uses it and
reports it before this pack is asked anything (the test checks the type
is absent from every model file).

| Feature | Refuser |
|---|---|
| view resolution, any non-`@ResponseBody` controller | R: `ReturnRefusal`; blockers `ModelAndView`, `View`, `ViewResolver`, `Model` |
| `HandlerInterceptor`, `WebMvcConfigurer.addInterceptors` | blocker: no model entry for `HandlerInterceptor`, `InterceptorRegistry`, `WebMvcConfigurer` |
| `ResponseBodyAdvice`, `RequestBodyAdvice` | blocker: no model entry |
| custom `HttpMessageConverter`s (and Boot's `HttpMessageConverters`) | blocker: no model entry |
| custom argument resolvers and return value handlers | blocker: no model entry for `HandlerMethodArgumentResolver`, `HandlerMethodReturnValueHandler` |
| asynchronous results | R: `ReturnRefusal` (and `spring.mvc.async.request-timeout` is harmless because of it); blockers `DeferredResult`, `WebAsyncTask`, `SseEmitter`, `ResponseBodyEmitter`, `StreamingResponseBody` |
| XML | R: `App.Register` for a converted mapping; blockers for the XML converters and `XmlMapper` |
| static resources | R: `CheckStaticResources`, `spring.web.resources.*` and `spring.mvc.static-path-pattern` refused; blockers `ResourceHttpRequestHandler`, `ResourceHandlerRegistry` |
| global CORS (`addCorsMappings`) | blocker: no model entry for `CorsRegistry`, `WebMvcConfigurer` (Spring Security's own CORS filter is rt/security's) |
| locale resolution | R: `spring.web.locale`; blockers `LocaleResolver`, `LocaleChangeInterceptor` |
| multipart | R: a parameter without a binding annotation, and a multipart request; blockers `MultipartFile`, `MultipartResolver` |
| MVC's own configuration classes, exception resolver beans, content negotiation and path matching configurers | blocker: no model entry |
| compression, other character encodings, TLS, HTTP/2, `server.servlet.session.cookie.same-site`, `server.servlet.session.persistent` and the other session settings not honoured, `server.tomcat.connection-timeout`, `keep-alive-timeout` and `max-keep-alive-requests`, `server.forward-headers-strategy=native`, the other Tomcat settings that change an answer | R: refused properties |

### Declared residue

Verified by hand or pinned by a test, not matched by the oracle:

- Go's HTTP server parses the request line and the headers before any
  handler and answers what it cannot parse with its own plain-text
  response. Nothing reaches the pack for these requests, so nothing can
  make the answer Tomcat's. The first rows are pinned by `TestFixtures`
  (the `residue` table: Go's answer, with Tomcat's recorded in the
  `container` profile, `@ residue=` requests); the rest by `goAnswers` in
  `proxy_tomcat_test.go`, with Tomcat's recorded answer beside each:

  | Shape | Tomcat / Go status | What a client sees differ |
  |---|---|---|
  | a malformed percent escape in the path (`bad-percent-path`, `bad-percent`) | 400 / 400 | Tomcat's HTML page versus Go's text |
  | a raw NUL byte in the target (`nul-raw`; `%00` is matched) | 400 / 400 | the same |
  | a request line without a version (`no-version`) | HTTP/0.9, a bare body with no status line / 400 | everything |
  | `OPTIONS *` | 200 / 200 | headers and status line |
  | no `Host`, two `Host` | 400 / 400 | Tomcat's HTML versus Go's text |
  | a `Content-Length` with a sign, a list of equal lengths, repeated differing lengths | 400 / 400 | the same |
  | a `Transfer-Encoding` list or `gzip, chunked` | 501 / 501 | the same |
  | an unknown `Expect` | 417 / 417 | Tomcat's error page versus an empty body |
  | a header name with a space | 400 / 400 | Tomcat's HTML versus Go's text |
  | a control character in a header value or in the target | 400 / 400 | the same; the generators leave them out |

  What is **not** pinned: a head or a request line past Go's own limit
  (`MaxHeaderBytes`, 1MB, answered 431 by Go) is not among the pinned
  cases; the 8192 and 16384 byte limits of Tomcat are a different
  threshold and are matched (`container`, `headerlimit`). The header-size
  limit is measured from what Go parsed: a header written with unusual
  whitespace around its value (which Go trims), or folded, can differ
  from Tomcat's count by those bytes.
- **The proxy carries every request the Go server hands to a handler as
  the client sent it** (`TestProxyAgainstTomcat` compares the bytes the
  service receives, with and without the proxy); `Content-Length: 0004`
  is parsed and carried. It does not terminate TLS and does not speak
  HTTP/2 (`server.ssl.*` and `server.http2.*` are refused); a request that
  did not arrive through `web.Listen` is refused.
- A `HEAD` request with a malformed percent escape in its **query string**
  on Boot 4 is answered 400 here and 409 by Tomcat 11 (found by the
  request generator, which leaves that one shape out).
- A handler that sets a 1xx status: Go's server treats it as
  informational and goes on to a final response, Tomcat sends it as the
  final status. The scalar generator leaves out the one route that takes a
  status code.
- **Header order and set order.** Go writes the headers sorted by name;
  Tomcat writes them in the order they were set, and a client that reads
  headers in order sees it: named, not reproduced. The members of a
  header Spring builds from a `HashSet` (`Allow`, the `Accept` of a 405,
  406 or 415, the unmet `params` conditions) come in an order that
  depends on identity hashes and varies between runs of the same Spring:
  the pack writes one order and the comparison sorts them. So do the
  binding errors and constraint violations of a validation body.
- **Fields of a witness that vary between recordings**: the `cascaded`
  flags of the validation dump and the order of its constraints
  (reflection order), and the roots of a JSON witness (a dump records the
  types the application reaches; an older recorder reached fewer). The
  pack's answers do not depend on the first two (replayed against
  recordings that differ in them), and `TestWitnessesAreCurrent` catches
  the last by field. Compressed bodies vary byte for byte between runs;
  compression is refused, so none is reproduced.
- The session's idle expiry is **sourced** (Tomcat's
  `StandardSession.isValid`: the session is gone once
  `now - lastAccessed >= maxInactiveInterval`), not recorded: a recording
  would have to wait out the interval. `TestSessionExpiry` runs it with a
  clock. The recordings cover the interval itself (`getMaxInactiveInterval`)
  and the cookie.
- Tomcat 11's exception for a form body past 2MB is not named by the
  recordings (only the 413); the class used here is a stand-in
  (`org.apache.tomcat.util.http.PostTooLargeException`).
- The identity hash in `Failed to convert … value: '[Ljava.lang.String;@…'`.

### Configuration properties

A property is classified from **Boot's own metadata** of each line, never
from a hand list of names: the order is (1) `stillRead`, the few
properties whose deprecation level is `error` but which Boot's code still
reads by name (`spring.mvc.converters.preferred-json-mapper`); (2) a
property whose deprecation level is `error` is **harmless** (Boot's binder
ignores it); (3) the first rule of [properties.go](properties.go) that
matches (a rule for a name also covers `name.` and its map entries);
(4) a bindable property no rule names is **refused as unclassified**
(`TestEveryBindablePropertyIsClassified`), and one the line's Boot never
bound is ignored. 320 properties on Boot 3.5 are classed 31 honoured, 121
harmless, 168 refused; 280 on Boot 4.0 are 29, 123, 128.

**What "harmless" has to show.** The first falsification set every harmless
property once, to a value picked by hand, and the third review found the
value had been picked to be harmless (`spring.mandatory-file-encoding=UTF-8`
starts anywhere; `US-ASCII` stops Spring). A property is harmless only if
every value Boot's metadata allows leaves the startup and the answers
unchanged: each constant of an enum (read out of the jars:
`testdata/configmeta/EnumDump.java`), true and false for a boolean, and a
small, a typical and an extreme value for a duration, a size, a number, a
charset, a locale, a list; free text takes the typical value and the
default (what it means is not in the metadata). `TestHarmlessProfileIsGenerated`
writes the first profile and six rounds (`harmless-3`, `harmless-3-r1` to
`r6`, and `-4`): round r sets every harmless property to its r-th value.
Real Spring was started with each and answered `harmless-sample.txt` and
the lists: 708 exchanges for the first profile and 166 for each round, per
line, identical to `default` (`TestHarmlessPropertiesChangeNothing`). A
value the binder cannot convert stops Spring Boot itself, with or without
this pack, and is not among them. The rounds stopped Spring, or left a
request unanswered, for these, which moved from harmless to **refused
except at a value that starts everywhere**: `spring.mandatory-file-encoding`
(any charset but UTF-8: Spring stops unless the JVM's default charset is
the one named), `server.tomcat.use-apr` (`always` stops Spring without
the APR library; never and when-available are accepted),
`spring.http.client.factory` and `spring.http.reactiveclient.connector`
(a library not on the class path; `simple` and `jdk` are accepted),
`server.tomcat.threads.max`, `min-spare` and `max-queue-capacity`,
`server.tomcat.accept-count` and `server.tomcat.max-connections` (the
concurrency they set is what a client sees: `max-connections=1` left a
second connection unanswered while the first sat idle, `min-spare=100000`
stops Spring with an OutOfMemoryError the machine decides). **Nine
properties moved on Boot 3.5 (130 harmless to 121) and seven on Boot 4.0
(130 to 123).**

Each class has its evidence:

- **honoured**: a recorder profile that sets the property alone
  (`hp-*`, `session-*`, `jp-*`) over a baseline profile, and
  `TestHonouredPropertiesHaveEffect` fails unless the recorded exchanges
  (or, for `spring.jackson.*`, the witness mapper or the JSON cases)
  **differ** from the baseline's: a property that moves nothing is not
  honoured;
- **harmless**: a one-line reason, and a falsification recording: the
  profile `harmless-3` / `harmless-4` / `harmless-41` / `harmless-42` sets
  every harmless property of the line at once (the file is generated from the table:
  `TestHarmlessProfileIsGenerated`), and
  `TestHarmlessPropertiesChangeNothing` replays it against the `default`
  fixtures, identical in every exchange it does not skip (708 on each
  line, the other 2 belong to operations left on Java), and six rounds of
  other values over 177 requests (166 compared each, 11 left on Java). The first
  falsification found two silent acceptances, now refused:
  `spring.mvc.converters.preferred-json-mapper` and `spring.mvc.format.*`
  where a refused operation made them matter;
- **refused**: set to anything but Spring's default, startup fails
  naming it (`TestRefusedPropertiesAreRefusedByName`).

`ConfigFromProperties` (or `ConfigFromSource`, for a source that can list
its keys, which also sees an entry of a map such as
`spring.mvc.contentnegotiation.media-types.xml` and a property in any of
the binder's relaxed spellings) is **default-deny**. The properties the
auto-configuration behind these packs binds are extracted from
`META-INF/spring-configuration-metadata.json` of each line's Boot jars
(`testdata/configmeta`, `go run ./internal/genconfig`), 320 properties on
Boot 3.5, 280 on Boot 4.0, 288 on 4.1 and 295 on 4.2 under the prefixes `server.`,
`spring.mvc.`, `spring.web.`, `spring.servlet.`, `spring.http.`,
`spring.jackson.`, `spring.validation.`, `spring.resources.` and
`spring.mandatory-file-encoding`. [properties.go](properties.go) puts each
in one set (`TestPropertyClassCounts`):

| Line | Bound | Honoured | Harmless | Refused |
|---|---|---|---|---|
| 3.5 | 320 | 33 | 119 | 168 |
| 4.0 | 280 | 31 | 121 | 128 |
| 4.1 | 288 | 32 | 119 | 137 |
| 4.2 | 295 | 32 | 119 | 144 |

- **honoured**, with a recorder profile that sets it
  (`TestHonouredPropertiesHaveRecordings`): `server.servlet.context-path`,
  `server.servlet.session.timeout` and `cookie.{name,domain,path,secure,http-only,max-age}`,
  `cookie.partitioned` (Boot 3; harmless on Boot 4), `server.tomcat.use-relative-redirects`,
  `spring.mvc.problemdetails.enabled`, the error properties
  (`server.error.*` on Boot 3, `spring.web.error.*` on Boot 4:
  `include-message`, `include-binding-errors`, `include-exception`,
  `include-path`, `path`), `server.max-http-request-header-size`,
  `server.port` and `server.address` (below), and all
  of `spring.jackson.*`, which reaches the pack through the witness (the
  application's own `ObjectMapper`, whose every feature, date format, time
  zone, inclusion and naming strategy the dump records; `rt/json` refuses a
  setting it does not implement);
- **`server.port` and `server.address`** are honoured, **by whoever opens
  the listener**: not by `App`, which is a handler. The generated main
  must pass `web.ListenAddress(get)` to `net.Listen` (`listen.go`: port
  default 8080, 0 any free port, a port that is no integer 0 to 65535 an
  error as Boot's binder is, no address every address). The generated
  main today (internal/gen/emit.go) reads the two properties itself and
  does the same except that it does not reject a bad port before
  `net.Listen`; the generator's maker can check its side against
  `ListenAddress` and `TestListenAddress`. The effect is recorded, on
  every line, in `listener/probes.txt`: the recorded server answered on
  the address and port it was given and nowhere else
  (`TestListenerPropertiesHaveEffect`). They were classed harmless before,
  which on a line without recorded harmless rounds meant refused: the
  stand starts the candidate with `--server.port=<port>`, and the binary
  would not start;
- **harmless**, with a one-line reason: what only tunes the container
  (threads, connection backlog and timeouts, access log), applies to
  features that are refused anyway (`spring.mvc.async.*`,
  `spring.mvc.format.*`, `spring.servlet.multipart.*`, `spring.mvc.view.*`),
  is inert while a refused setting is off (`server.compression.*` other
  than `enabled`), or has been **removed** by Boot (deprecation level
  `error`: Boot's binder ignores it, shown by the `removed` profile, so
  `server.max-http-header-size=16KB` does not move the header limit, and
  `server.error.*` does nothing on Boot 4);
- **refused**: any other, unless set to Spring's own default (the
  metadata's default, or the unset behaviour). Refused although they sound
  harmless: `server.compression.enabled` (recorded in `compress`),
  `server.servlet.encoding.*` on Boot 3 and `spring.servlet.encoding.*` on
  Boot 4 (`latin`: the charset of responses and of form decoding),
  `server.error.whitelabel.enabled=false` (`whitelabel`),
  `server.tomcat.max-http-form-post-size`, `max-swallow-size`,
  `server.tomcat.connection-timeout`, `keep-alive-timeout`,
  `max-keep-alive-requests` (they change when the server closes a
  connection), `server.servlet.session.cookie.same-site` and
  `persistent`, `spring.jackson.datatype.json-node`,
  `spring.jackson.json.read` and `json.write` (Boot 4), Boot 4's
  `spring.jackson.constructor-detector` and
  `find-and-add-modules`, `spring.web.locale`,
  `spring.mvc.hiddenmethod.filter.enabled`,
  `spring.mvc.contentnegotiation.*`, `server.error.include-stacktrace`.

`TestEveryBindablePropertyIsClassified` fails when a property of either
line is in none of the sets, `TestRefusedPropertiesAreRefusedByName`
sets every refused property of each line and checks the start stops
naming it, and `TestReviewedSilentAcceptances` names the properties the
first review found accepted without effect.

## For the generator

Startup:

```go
cfg, err := web.ConfigFromSource("4.0", &web.PropertySource{Get: env.Get, Keys: env.Keys}) // the application's Boot line and configuration
// web.ConfigFromProperties("4.0", env.Get) is the same without the keys: it sees every property the Boot jars
// bind, not an entry of a map the application invents. Both are default-deny (properties.go).
cfg.Classpath = classpath                               // the packaged resources, when there is no upstream: static content is refused
cfg.JSON = mapper                                       // rt/json, from the witness
cfg.Java = webjava.Java()                               // rt/java
cfg.Upstream = "http://127.0.0.1:8081"                  // the Java service; "" when everything is converted
cfg.Filter = webjava.Hook(securityProxy, appFilters...) // servlet filters, in Boot's order
cfg.Advice = []*web.Advice{...}                         // below
cfg.ResponseStatus = func(ex any) (int, string, bool)   // @ResponseStatus of exception classes
app, err := web.New(cfg)
srv := &http.Server{Handler: app}
srv.Serve(web.Listen(ln))                               // not ListenAndServe: the proxy needs the request bytes (Proxying)
```

`web.Listen` is required only when `cfg.Upstream` is set; without it a
request that would be proxied is answered `501` (`X-Jago-Not-Converted:
the proxy`). The harness that starts the generated application is the
generator's to change: a server started with `srv.ListenAndServe()` or
with `Serve` on the bare listener refuses every proxied request.

**Every** handler mapping the witness reports is registered, converted
or not, because the mapping Spring chooses depends on all of them. One
left on Java has a nil `Handler`.

Before a converted route, an `@ExceptionHandler` or an advice bean is
registered, ask the dump whether this pack can write its result:

```go
if err := route.ReturnRefusal(mvc); err != nil { /* leave the operation on Java */ }
if err := mvc.ControllerReturnRefusal(class); err != nil { /* every operation of the controller stays on Java */ }
if err := advice.ReturnRefusal(); err != nil { /* registration fails, naming the method */ }
```

A `String` is `c.Text(s)` only when `@ResponseBody` (on the method or
the class) says it is a body; without it Spring resolves a view name and
these functions refuse the method. They need the dump's `responseBody`
(the recorder's witness writes it); for a dump without it they fall back
to what the controller class's annotations say, which refuses more.
`app.Register(route)` is `Handle` with the refusal (an XML mapping) as
an error instead of a panic.

A route (from one `routes[]` entry of the MVC dump):

```go
app.Handle(&web.Route{
    Method:     "public org.springframework.http.ResponseEntity<…> com.acme.OwnerController.addOwner(com.acme.OwnerFieldsDto)",
    Controller: ownerController,                 // *web.Controller: class, supertypes, annotations, its @ExceptionHandlers
    Methods:    []string{"POST"}, Paths: []string{"/api/owners"},
    Consumes:   []string{"application/json"}, Produces: []string{"application/json"},
    Cors:       &web.Cors{...},                  // the dump's "cors", or nil
    BodyOptional: false,                         // @RequestBody(required = false) or Optional
    Handler: func(c *web.Ctx) {
        body := web.RequestBody(c, ownerFieldsBody).(*OwnerFieldsDto)
        addOwnerValidation.Check(c, []any{body})   // only under "methodValidation": {"mode": "aop"} with constraints
        result := controller.addOwner(th(c), body)
        c.Entity(result, ownerDtoType)
    },
})
```

Each argument kind (the descriptors are built once, at startup):

| Java | Go |
|---|---|
| `@PathVariable("id") int id` | `web.PathVariable(c, &web.Param{Name: "id", Required: true, Type: "int", Descriptor: "<typeDescriptor>"}, web.Int).(int32)` |
| `@RequestParam(defaultValue = "10") Integer n` | `web.RequestParam(c, &web.Param{Name: "n", Default: &ten, Type: "java.lang.Integer", …}, web.IntBox)`; nil is null |
| `@RequestHeader`, `@CookieValue` | `web.RequestHeader`, `web.CookieValue`, same shape |
| `List<T>`, `T[]`, `Optional<T>` | `web.ListOf(conv)` gives `[]any` to wrap in the Java list; `web.ArrayOf(conv, make)`; `web.Optional(conv)` gives the value or nil. For `Optional` the `Descriptor` is the dump's `nestedTypeDescriptor` |
| `BigDecimal`, `BigInteger`, `UUID`, enum, `java.time` | `web.BigDecimal(jdk)`, `web.BigInteger(jdk)`, `web.UUID(jdk)`, `web.Enum(constants)`, `web.Temporal(jdk, kind, &web.DateFormat{ISO: "DATE"})` |
| `@RequestParam Map<String,String>` | `web.ParamMap(c)`: pairs in order |
| `@RequestBody T` | `web.RequestBody(c, &web.BodyArg{Type: t, Required: true, Valid: validator, Name: "ownerFieldsDto", Index: 0})`; `Type` nil for `String`; `Valid` set for `@Valid`/`@Validated`; `Name` is the class's simple name with a lower-case first letter |
| `HttpServletRequest` | `webjava.Request(c)` |

A `Param`'s `Name` is the annotation's name, or the Java parameter's
when it gives none; `Type` is the dump's `qualifiedType`.

Results:

| Java | Go |
|---|---|
| `String`, a body (`@ResponseBody`, `@RestController`) | `c.Text(s)`; without `@ResponseBody` the method is refused (above) |
| `void` | nothing |
| a `@ResponseBody` value | `c.Body(type, v)` |
| `ResponseEntity<T>` | `c.Entity(e, typeOfT)`; nil type for a wildcard, `Void` or `String` |
| `ProblemDetail` | `c.Problem(p)` |
| `@ResponseStatus(code, reason)` on the method | `c.ResponseStatus(code, reason)` after the call and before writing |

An advice chain (from `advice[]` and `controllers`; a handler listed
once per exception type it names, the type with the longest
`exceptionTypes` chain first):

```go
&web.Advice{
    Class: "com.acme.ExceptionControllerAdvice", Order: 2147483647, // the dump's order
    BasePackages: …, AssignableTypes: …, Annotations: …,             // selectors; all empty: global
    Handlers: []*web.ExceptionHandler{{
        Matches: func(ex any) bool { return web.InstanceOf(ex, "org.springframework.web.bind.MethodArgumentNotValidException") || javaInstanceOf(ex, …) },
        Handle: func(c *web.Ctx, x *web.Raised) {
            e := webjava.Throwable(x.Matched).(*webjava.MethodArgumentNotValidException)
            c.Entity(advice.handleMethodArgumentNotValidException(e, webjava.Request(c)), problemDetailType)
        },
    }},
}
```

`web.InstanceOf` knows the hierarchy of the exceptions this package
raises; the Java runtime's own test covers application and JDK
throwables. `webjava.Throwable` gives translated code a Java throwable
for either.

Validation: `web.BuildValidators(dump, &web.ValidatorArgs{JDK, Getter,
Custom})` from the validation dump; `Getter(class, property)` is the
property's accessor, `Custom(validatorClass)` is
`web.Custom(&PetAgeValidator{})` for a translated validator. Method
validation: `web.BuildMethodValidation(methodName,
route.MethodValidation, args)`.

JSON descriptors: `witness.Build(dump, webjava.JDK(), accessors)`
([rt/json](../json/README.md)).

The proxy fallback needs nothing emitted beyond `Config.Upstream` and
the nil `Handler`s: a request is proxied when the mapping Spring would
choose is not converted, when no mapping matches (the Java service
then answers its own 404 or 405), or when a multipart request reaches a
converted handler. Filters do not run for proxied requests.

A bean type is readable only through the constructor the generator
supplies: `witness.BeanAccessors.New` is the translated default
constructor, with its field initialisers ([rt/json](../json/README.md)).

The model files are
[spring-web.yaml](../../packs/models/spring-web.yaml),
[jackson.yaml](../../packs/models/jackson.yaml) and
[validation.yaml](../../packs/models/validation.yaml). The OpenAPI
(`io.swagger.v3.oas.annotations`) annotations are listed there with
`all_members: true`: they are documentation, read by springdoc to
publish the API description and by nothing in request handling
(**sourced**: Spring MVC has no reference to them; **measured** only in
that the pilot's shapes, which carry none, behave as recorded).

### The filter hook

`Config.Filter` runs around the dispatcher for every request the Go
side answers, on the request dispatch and again on the error dispatch
(dispatcher type `ERROR`, with the `jakarta.servlet.error.*`
attributes), and the dispatcher is handed the request and response the
last filter passed on: a filter that wraps the request or the response
(`HttpServletRequestWrapper`, `HttpServletResponseWrapper`) is seen by
the controller and by the error dispatch. The wrapper's `getMethod` and
headers decide the mapping (the lookup is run again on them); status,
headers and content type written through the wrapper are the response's;
what Boot's error controller reads from the request is read through the
wrapper (`wrap` profile, all four lines). A part of a wrapper that no
recording covers is refused by name.

The filter's registration is honoured or refused: `webjava.Registration`
carries the dispatcher types, the order and the URL patterns of a
`FilterRegistrationBean` or `@WebFilter` (`webjava.RegistrationOf`,
`webjava.Registered`); `webjava.Hook` runs a filter only for the
dispatches and the paths its registration names (the `wrap` profile
registers one for `/wrap/*` only, so a request outside it is not
wrapped), and a registration the pack cannot express is an error at
startup. `webjava.Hook` adapts filters written against
rt/security's servlet interfaces.

`*web.ServletRequest`, `*web.ServletResponse` and `*web.Session` carry
the servlet API's method names. Of `HttpServletResponse`, only
`sendRedirect` is modelled; a call to any other method stays on Java.
`ResolveSpEL` is the one place a `@Value` SpEL expression is resolved, and
`#{servletContext.contextPath}` the one expression it knows (the generator
refuses every other by name): the context path Tomcat stores, with the
trailing slash of `server.servlet.context-path` trimmed there and nowhere
else. Those three satisfy rt/security's
`HttpServletRequest`, `HttpServletResponse` and `HttpSession` except
for two methods whose results are interfaces of that package
(`GetSession`, `GetWriter`), which Go does not convert by itself;
`webjava` wraps them in two small types. rt/security was not changed.
To make them the same types, as rt/security's README asks,
rt/security's `HttpSession` and `PrintWriter` would become aliases of
`*web.Session` and `*web.Writer` (or the interfaces would move here,
which needs rt/web to import rt/java for the thread parameter of
`Filter`).

## For the witness

Three dumps per application, all format 1; the recorder's
[Witness.java](testdata/recorder/src/main/java/recorder/rec/Witness.java)
is the reference implementation.

**MVC** (`web.MVCDump`), from the `RequestMappingHandlerMapping` and
the advice beans of the booted application:

- `routes[]`: `controller`, `method` (`Method.toGenericString()`),
  `responseBody` (whether Spring writes the return value as a body:
  `@ResponseBody` on the method or the class, directly or as a
  meta-annotation; the rule of `RequestResponseBodyMethodProcessor`),
  `paths`, `methods`, `params`, `headers`, `consumes`, `produces` (the
  `RequestMappingInfo`'s own expressions), `responseStatus`,
  `returns` (generic), and `parameters[]` with `name`, `type`
  (generic), `qualifiedType` (`ClassUtils.getQualifiedName`),
  `typeDescriptor` (`TypeDescriptor.toString()`),
  `nestedTypeDescriptor` (for `Optional`), and `annotations[]` with
  their attribute values. `HandlerMethod.getMethodParameters()` already
  merges annotations declared on an interface.
- `cors`: the `CorsConfiguration` registered for the handler method
  (merged and defaulted), or null.
- `methodValidation`: `mode` (`aop` when the controller class or an
  interface of it is `@Validated` and the bean is proxied; `builtin`
  when Spring MVC's own method validation applies; `none`), and the
  validator's `ParameterDescriptor`s and return-value descriptor.
- `controllers`: each controller's `@ExceptionHandler` methods
  (`method`, `exceptions`, `parameters`, `responseStatus`, `returns`,
  `responseBody`);
  `controllerTypes`: its class with superclasses and interfaces, and
  its annotation types, for advice selectors.
- `advice[]`: `class`, `order`, `basePackages`, `basePackageClasses`,
  `assignableTypes`, `annotations`, `handlers`.
- `exceptionTypes`: the superclasses of every exception type a handler
  names, nearest first.

**Validation** (`web.ValidationDump`), from the application's
`Validator` for every `@Valid` body class and, transitively, every
class validation cascades into: per property its generic `type`,
`readable` (Spring's `BeanWrapper` finds a getter: only then do error
codes carry the type), `cascaded`, `constraints[]` (`annotation`,
`message` template, `attributes`, `validatedBy` for a custom
constraint, `composing`), and container `elements[]`.

**JSON**: [rt/json](../json/README.md), "For the witness".

The configuration (`server.servlet.context-path`, the error
properties, `spring.mvc.problemdetails.enabled`) comes from the
application's environment, not the dumps.

## Layout

| Path | What |
|---|---|
| `*.go` | the pack (copied into a generated module) |
| `webjava/` | the binding to rt/java and to rt/security's servlet interfaces; the rt/java binding of rt/json |
| `webtest/` | the witness-driven adapter the tests use, and the recorder in Go (`webtest/recorder`) |
| `internal/fixture`, `internal/record` | the fixture format and the recording driver |
| `testdata/recorder/` | the Spring Boot recorder; `src/jackson2`, `src/jackson3` hold what touches Jackson |
| `testdata/requests/`, `testdata/witness.txt` | the committed inputs |
| `testdata/httpstatus`, `testdata/pathvars`, `testdata/configmeta` | what each Boot line's Spring and jars say: `HttpStatus`, path variable names, bindable properties (generators `internal/genstatus`, `internal/genconfig`) |
| `properties.go`, `properties_table.go` | the default-deny configuration rules and the generated table of bindable properties |
| `proxy.go`, `rawconn.go` | the reverse proxy to the Java service, and the listener that keeps the bytes of each request head (`web.Listen`) |
| `conditional.go`, `datefmt.go`, `numparse.go`, `javautil.go`, `cookies.go`, `converters.go` | the conditional-request algorithm and Tomcat's date parsing; the JDK's integer, BigInteger and UUID parsing, whitespace and digits; Tomcat's cookie parser; the converter plan |
| `session.go`, `wrapped.go` | the session cookie, expiry and redirects; a filter's wrapped request and response |
| `internal/gen` | the request generator (below) |
| `testdata/fixtures/boot-<line>/<profile>/` | what real Spring answered, and the dumps |
| `testdata/modelprobe/` | the Java probe of the model files |
| [DECISIONS.md](DECISIONS.md) | the judgement calls |
