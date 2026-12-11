# rt/web and rt/json: judgement calls

Each entry: the question, the choice, the alternatives, why, and what
reversing it costs. Evidence is marked measured (run here against the
fixtures), sourced (read in the library or its metadata) or judgement.

## W1. The recorder uses the Boot BOM, not the Boot Gradle plugin

**Question.** How does one recorder build serve several Boot lines?
**Choice.** Plain `java` and `application` plugins with
`spring-boot-dependencies:<bootVersion>` as a platform; the version is
a Gradle property. **Alternatives.** The Boot plugin (its version must
match Boot's, so one build file per line). **Why.** One build file;
only the BOM changes. **Reversal.** Cheap: a build file.

## W2. The driver is Go and shares its sender with the tests

**Choice.** `internal/record` sends each request over a raw TCP
connection with `fixture.Send`; the tests replay with the same function.
**Alternatives.** curl, or a Java client. **Why.** The request target
must reach the server byte for byte (encoded slashes, bad escapes), and
recording and replay must put the same bytes on the wire.
**Reversal.** Cheap.

## W3. The JVM is pinned to UTC and en-US while recording

**Why.** Message language and `Date.toString()` take the JVM's
defaults; a recording must not depend on the machine. The whitelabel
page's `Content-Language` is therefore `en-US`. **Consequence.**
`Config.Locale` exists for an application whose JVM default differs
(the security recordings were made under en-AU; the seam test sets it).
**Reversal.** Re-record.

## W4. rt/web and rt/json do not import rt/java

**Question.** Whose types are the JDK values and the throwables?
**Choice.** Both packs reach the Java runtime through binding structs
(`json.JDK`, `web.Java`); `rt/web/webjava` binds them to rt/java and to
rt/security's servlet interfaces. **Alternatives.** Import rt/java
directly. **Why.** rt/java was being written while these packs were;
the fixtures could be replayed against stand-ins from the first day,
and the JSON pack's 7,204 cases do not depend on another agent's work
compiling. **Cost.** Spring MVC's own exceptions are Go types of this
package, wrapped as Java throwables at the boundary
(`webjava.Throwable`); `ErrorResponseException.getMessage()` called
directly by translated code words the type as Spring 6 does (W14).
**Reversal.** Moderate: move the exception types onto rt/java's
`Throwable` and drop the wrappers; the fixtures stay valid.

## W5. Every mapping is registered, converted or not

**Why.** Which mapping Spring selects depends on all of them (best
match, ambiguity, 405 and 415 answers). A mapping left on Java has a
nil handler and its requests are proxied. **Alternative.** Register
only converted mappings and proxy on no match: a more specific
unconverted mapping would then lose to a converted one. **Reversal.**
None wanted.

## W6. With an upstream, what the Go side does not answer is proxied unfiltered

**Choice.** A request is proxied when the chosen mapping is not
converted or nothing matches; the filter hook runs only for requests
the Go side answers. **Why.** The Java service runs its own filters;
running them twice would authenticate twice and create two sessions.
**Risk (judgement).** Session state is then split between the two
processes for a session-based application: a login handled by Java is
not known here. The security pack's stateless configurations are
unaffected. **Reversal.** A design question for the cut-over, not a
code change.

## W7. Tomcat's own refusals are reproduced; Go's are residue

**Choice.** What Tomcat refuses before Spring (TRACE, encoded slash,
backslash, NUL, fragment, non-UTF-8 escape, a path outside the context)
is answered with Tomcat's error page. What Go's HTTP server refuses
before any handler (a malformed escape in the request line, `CONNECT`
with a path) cannot be: declared residue. **Evidence.** Measured: the
web fixtures and three exchanges of the security seam. **Reversal.**
Needs another HTTP server in front.

## W8. Unstable parts of a response are compared without their order

**Choice.** `Allow`, `Accept`, the representations of a 406, unmet
`params` conditions, binding errors, constraint violations and (Jackson
2) the members of a binding error are compared as sets; a `String[]`'s
identity hash is masked. **Why.** Measured: two recordings of the same
application differed in each (Spring builds them from hash sets and
maps whose order depends on identity hash codes; Jackson 2 orders bean
properties by reflection order). **Alternative.** Fix an order in Go
and call the first recording right: it would fail on the next
recording. **Reversal.** None wanted.

## W9. `java.time` parameters without `@DateTimeFormat` are refused

**Why.** Spring then parses with the locale's short style
(`FormatStyle.SHORT`), which needs the JDK's locale data. **Evidence.**
Measured: recorded, and the two exchanges are counted as left on Java.
**Reversal.** Port the short-style patterns for the locales wanted.

## W10. Jackson views are ignored unless a handler selects one

**Why.** `DEFAULT_VIEW_INCLUSION` only matters under an active view;
`@JsonView` on a handler method is not implemented and the generator
must not convert such a handler. **Reversal.** Implement views.

## W11. Non-UTF-8 JSON input is refused

**Why.** Jackson detects UTF-16 and UTF-32 from the first bytes; one
recorded case per profile. Refusing by name (`json.ErrEncoding`) was
judged better than a second decoder nobody sends input to.
**Reversal.** Cheap: transcode before parsing.

## W12. Validation messages are Hibernate Validator's English ones

**Why.** The recordings run under en-US; other bundles are data nobody
recorded. `spring.messages.basename` and message interpolation from the
application's bundles are not implemented (judgement: the pilot sets a
basename but its constraints use the default keys and literals).
**Reversal.** Load the bundles; record them.

## W13. Jackson 3's wording is a ratchet, not a port

**Question.** Boot 4 uses Jackson 3, which reworded many messages.
**Choice.** rt/json words failures as Jackson 2 does on both lines. On
the Jackson 3 line the test compares acceptance, written text and
Spring's exception for every case, and keeps the 668 cases whose
wording differs in a committed list that must match exactly.
**Alternatives.** Port every message (several hundred sites); or skip
the comparison. **Why.** The pilot's responses never carry Jackson's
text (its advice answers a fixed detail), behaviour is fully compared,
and the list makes the gap visible and unable to grow silently.
**Reversal.** Port messages; the list shrinks case by case.

## W14. Spring-line differences hang off `Config.Boot`

**Choice.** One package serves Boot 3 and Boot 4; the differences
(`README.md`, "Boot 4.0 against Boot 3.5") are branches on the line,
each recorded. **Alternative.** Two packages. **Why.** Eleven
differences out of the whole of Spring MVC. **Cost.** A value built
without an application in hand cannot know the line:
`ProblemDetail`'s default type is resolved when it is written, and
`ErrorResponseException.GetMessage()` is line-aware only through
`App.MessageOf`. **Reversal.** Moderate.

## W15. The servlet types stay rt/security's interfaces

**Question.** rt/security asks that the web pack's request, response
and session be its interfaces. **Choice.** rt/web's concrete types
carry the same method names; `webjava` wraps the two methods Go's type
system keeps apart; the model maps `HttpServletRequest` to
`security.HttpServletRequest`. rt/security is unchanged.
**Alternatives.** Alias rt/security's `HttpSession` and `PrintWriter`
to rt/web's types (a change in rt/security), or move the interfaces to
rt/web (rt/web then imports rt/java). **Why.** No edit to another
agent's pack, and the seam is exercised end to end by 241 of its own
recorded exchanges. **Cost.** A generated service that uses
`HttpServletRequest` imports rt/security for the type even without
Spring Security. **Reversal.** Cheap either way.

## W16. An unresolved exception leaves the servlet

**Choice.** When no resolver handles an exception, it propagates out
through the filters; the container then answers 500 through the error
dispatch. **Why.** Measured: Spring Security's
`ExceptionTranslationFilter` turns an `AccessDeniedException` thrown by
a handler into 401 or 403 (security recordings, `/public/throw/*`). An
earlier version answered 500 inside the dispatcher. **Reversal.** None
wanted.

## W17. Method validation: only the `@Validated` (AOP) form

**Why.** The pilot's controllers implement an interface under
`@Validated`, so the method-validation proxy applies and a violated
parameter constraint is a `ConstraintViolationException` (recorded).
Spring MVC's built-in form (6.1 and later, without `@Validated`)
raises `HandlerMethodValidationException` with another response; it is
refused by name. **Reversal.** Record and implement it.

## W18. CORS comes resolved from the witness

**Choice.** The witness records the `CorsConfiguration` Spring
registered per handler method; the pack processes requests against it.
`@CrossOrigin` is not interpreted in Go. Global CORS configuration
(`addCorsMappings`, a `CorsConfigurationSource` bean for MVC) is not
recorded and not implemented. **Reversal.** Record the global
configuration too.

## W19. The context root redirect and outside-context answers are the container's

Measured under the `pilot` profile: the bare context path redirects to
its directory form with an absolute `Location`; a path outside the
context gets Tomcat's 404 page; with an upstream those requests are
proxied like any other the Go side does not answer.

## W20. A model entry for an annotation never weakens behaviour

**Choice.** `jackson.yaml` and `validation.yaml` list annotations with
`all_members: true` even where rt/json or rt/web does not implement
their effect. **Why.** The effect is observed by the witness, not read
from the annotation: an unimplemented one shows up as a class or a
constraint the Go side refuses by name, and the operation stays on
Java. Not listing the annotation would refuse the class at translation
for no gain. The OpenAPI annotations are listed as documentation-only
(sourced: nothing in spring-web or spring-webmvc refers to them).
**Reversal.** Remove entries.

## W21. A result that is not a body is refused, never written as text

**Question.** What does the pack do with a `String` returned from a
handler or an advice method that has no `@ResponseBody`?
**Choice (the architect's ruling).** Refuse the method by name at
registration. A handler's operation stays on Java; a controller's own
`@ExceptionHandler` of that kind refuses every operation of the
controller (an exception from any of them could reach it); an advice
method of that kind fails registration, naming the method, because
advice applies to every operation of the controllers it selects.
`void` is a body only with `@ResponseStatus` or the response as a
parameter; `ResponseEntity`, `HttpEntity` and `ProblemDetail` are
written without `@ResponseBody`. Asynchronous return types are refused
whatever `@ResponseBody` says. **Alternatives.** Implement what Spring
writes when no view resolves (the 404 the review recorded): not chosen,
because `redirect:` and `forward:` are also view names and the answer
depends on every view resolver bean. **Why.** Measured (`views`,
`viewadvice`, `async` profiles, both lines): a view name is a 404, a 302
or a forward, never the text. **Cost.** An application whose controllers
use views stays on Java. **Reversal.** Implement view resolution.

## W22. The dump says whether a result is a body

**Choice.** The MVC dump gains `responseBody` for each route and
`@ExceptionHandler` method, computed as
`RequestResponseBodyMethodProcessor.supportsReturnType` does (the
method's or its containing class's `@ResponseBody`, directly or as a
meta-annotation). A dump without it falls back to the controller
class's annotation types, which refuses more. **Why.** `@ResponseBody`
on one method of a `@Controller` is common. The recorder's witness
writes it; the copy of the witness in `internal/witness` is the
generator's to update (the fallback keeps its dumps safe, refusing a
method-level `@ResponseBody` in a `@Controller`).

## W23. Reason phrases and status names are generated from Spring

**Question.** Boot 4 says "Unprocessable Content" for 422. **Choice.**
`testdata/httpstatus/HttpStatusTable.java` dumps the `HttpStatus` enum of
each line (every constant, and the constant `resolve(code)` answers for
every code), `internal/genstatus` writes `status_table.go`, and every
reason phrase the pack writes (`error` in Boot's body, a problem's
title, `HttpStatus.getReasonPhrase()`) reads the selected line's table.
A process runs one Boot line, which `New` (or `UseBoot`) selects for the
members that have no application in hand. **Measured.** 6.2.19 and 7.0.3
differ for 413 (Payload Too Large, Content Too Large), 421, 422 and
the codes 305, 419 and 420, which 7 drops.

## W24. Configuration is default-deny, with three explicit sets

**Choice (the architect's ruling).** Honoured, harmless with a reason, or
refused; the list is built from the Boot jars' own metadata
(`testdata/configmeta`) and a test fails when a property of either line
is in none of them. A refused property set to Spring's default is
accepted. **Judgements.** (1) A property deprecated at level `error` is
ignored by Boot's binder, so it is harmless: measured by the `removed`
profile (seventeen of them, both lines). It follows that
`server.servlet.encoding.*` does nothing on Boot 4 and `server.error.*`
does nothing on Boot 4, as the review measured. (2) `spring.jackson.*`
is honoured as a whole, through the witness, which reads the effective
mapper; what `rt/json` does not implement it refuses by name when the
mapper is built. (3) Compression and a character encoding other than
UTF-8 are refused, not implemented: the architect allowed either, and
compression needs Tomcat's size, mime-type, user-agent and `Vary` rules
and its weakening of ETags, none of which a converted operation needs.
(4) `server.error.whitelabel.enabled=false` is refused: the answer is the
view `error`, which Spring does not find (recorded). (5) The pack cannot
list the keys of a source it is given only `Get` of; map-valued
properties whose keys an application invents are seen only through
`ConfigFromSource`.

## W25. Tomcat's request-head limit is reproduced from what Go parsed

**Choice.** The request line, every header line and the blank line, as
the client sent them, may total `server.max-http-request-header-size`
bytes (8192 by default); past it the answer is Tomcat's 400 page.
**Measured.** The boundary is exactly 8192 on both lines (8192 passes,
8193 is 400), counts the request line and is the total, not a limit per
header; 16KB moves it to 16384. **Residue.** Go has parsed and trimmed
the head: the size is rebuilt from the parsed request, so whitespace
around a value that Go trims is not counted.

## W26. The proxy writes the request and relays the response itself

**Question.** How can the Java service see what the client sent?
**Choice.** Neither `httputil.ReverseProxy` nor `http.Transport`
(`proxy.go`). **Why.** Measured by the first review and again here: they
add `Accept-Encoding: gzip` and a `User-Agent`, drop `Connection`,
`Keep-Alive`, `Trailer`, `Upgrade` and `Proxy-Authorization`, decode a
gzip body, and write the status line with Go's reason phrase (Tomcat
sends none). The proxy dials the service, writes the request head and
body as the client framed them, and relays the response bytes. **Cost.**
One connection per proxied request, no pooling. **Residue.** Names in
canonical form and sorted, because Go's server parsed the request first.
*Superseded in part by W31: the request is now forwarded as it arrived,
and one upstream connection is kept per client connection.*

## W27. What Tomcat has committed is emulated for a failed JSON write

**Choice.** `rt/json` returns the partial text of a failed write; rt/web
answers a 200 with it (closed) when it is more than 8192 bytes, and for a
definition error appends Boot's error body and drops the connection.
**Why.** Measured: the committed answers differ from the error responses
in status, body and framing, and the boundary is one byte. **Alternative.**
Declare it residue: it needs a body over 8KB before the failure, which is
rare, but a self-referencing graph is exactly where it appears.

## W28. A form body past 2MB

**Choice.** Tomcat 10 parses none of an `application/x-www-form-urlencoded`
body past 2097152 bytes (the parameters are the query's); Tomcat 11
answers 413 when a handler reads a parameter. **Measured** at 2097152
and 2097153 bytes on both lines, and for a handler that reads none (200).
The exception Tomcat 11 raises is not named by the recordings; the stand-in
class is `org.apache.tomcat.util.http.PostTooLargeException`.

## W29. Path variable names are checked as Spring checks them

**Question.** The review's one harness hole was a variable named
`{item-id}`. **Measured.** `PathPatternParser` accepts a Java identifier
with hyphens after the first character, refuses the rest (`{a.b}`,
`{2y}`, `{-a}`, a variable captured twice) with an exception at startup,
and accepts an empty name. `ParsePattern` is held to that
(`testdata/pathvars`, `TestPathVariableNames`), and `rvbind` records the
requests.

## W30. Multipart is refused per request

**Choice.** A request with a `multipart/*` content type to a converted
handler is answered 501 with `X-Jago-Not-Converted` (or proxied):
Spring's multipart resolver turns the parts into request parameters
before the handler runs, which this pack does not do. **Measured**
(`container` profile): the parts bind as parameters.

## W31. The proxy forwards the bytes the client sent, from a wrapped listener

**Question.** The second review: a proxy built on the parsed request cannot
forward `Trailer` on a request with a `Content-Length`, `Content-Length:
0004`, a header's case or order, a folded value, a pipelined request.
**Choice.** `web.Listen(ln)` wraps the accepted connections in a reader
that finds each request head and frames the body after it (with
`http.ReadRequest`, the parser the server uses, on the head); a proxied
request hijacks the connection, forwards the head and body bytes, relays
the service's bytes and serves what was pipelined behind it through
`Server.Serve` on the rest (`rawconn.go`, `proxy.go`). **Alternatives.**
Stay on the parsed request and declare every normalisation residue (the
first repair's choice); a TCP proxy in front of Go's server (it would
also catch what Go answers itself, but is a process the generated
application does not otherwise have). **Why.** The brief's contract is
bytes forwarded or a named refusal, held by a recording of the same raw
requests sent to Tomcat directly and through the proxy
(`TestProxyAgainstTomcat`, `testdata/proxy`). **Cost.** The server must be
started on `web.Listen(ln)`; without it a proxied request is a named 501.
**The generator's harness has to change** (`srv.Serve(web.Listen(ln))`):
it is not in this pack's paths. **Residue.** What Go answers before a
handler (`OPTIONS *`, no or two `Host`, a bad `Content-Length`, a
`Transfer-Encoding` that is not `chunked`, an unknown `Expect`, a bad
header name) is pinned beside Tomcat's answer; no TLS, no HTTP/2.

## W32. A refused XML mapping stays registered

**Question.** `Register` used to leave an XML mapping out, so a route it
shadowed (or a 406 it caused) changed for its siblings. **Choice.** The
mapping is registered with a nil handler like any operation left on Java,
and the application's message converters are checked
(`MessageConverters` in the dump): those this pack models are accepted,
any other (XML, a custom converter) refuses startup, naming it. **Why.**
Spring's negotiation takes the producible types from the converters, and
a mapping's own `produces` takes part in selecting a route whether or not
the operation is converted. **Measured.** `xmlroute` (all four lines) and
5,000 generated requests with an XML mapping (`gen*xml`).
**Alternative.** Reproduce XML: a converter this pack does not have.

## W33. A property is classified from Boot's metadata, and each class has a recording

**Choice.** The class of every `server.*`, `spring.mvc.*`, `spring.web.*`,
`spring.servlet.*` and `spring.jackson.*` property is decided from the
line's `spring-configuration-metadata.json` (its deprecation level
included) and the rules in `properties.go`; none by a list of names kept
by hand. Honoured: the recorded profile that sets it alone must **differ**
from its baseline. Harmless: a reason, and `harmless-3` / `harmless-4` (all
of them set, generated from the table) must replay identical to `default`.
Refused: the start fails naming it. **Why.** The first review found the
table accepting names that did nothing; "this changes nothing" is a claim
a recording can falsify. **Found by the falsification.** Two properties
that do change what Spring does: `spring.mvc.converters.preferred-json-mapper`
(Boot's condition still reads it, though its deprecation level is `error`)
and `spring.mvc.format.*` on the operations that are refused. Three Tomcat
settings that decide when a connection closes
(`connection-timeout`, `keep-alive-timeout`, `max-keep-alive-requests`)
are refused rather than called harmless: they decide when the server
closes a connection, which this pack does not reproduce.

## W34. The session cookie and redirects follow Tomcat's own code, per line

**Choice.** `session.go` writes the cookie as Tomcat 10.1 (`Max-Age`, then
`Expires`) or Tomcat 11 (`Expires`, then `Max-Age`) writes it, with the
attributes `server.servlet.session.cookie.*` sets; `Partitioned` where the
line writes it (3.5, 4.1 and 4.2, not 4.0). `sendRedirect` is
`Response.toAbsolute` plus `normalize` (a target that climbs out of the
context is a 404); Boot 4.2 and `use-relative-redirects=true` leave it
relative, an HTTP/1.0 request stays absolute. **Measured:** `session-*`
profiles on four lines. `SameSite` and the native forwarded-header strategy
stay refused (not implemented, not recorded). **Sourced, not recorded:** the
idle expiry (`StandardSession.isValid`), run with a clock.

## W35. The error body's timestamp is an instant on Boot 4, the filter's wrappers reach the dispatcher

**Choices.** (1) Boot 4's error timestamp is written by Jackson 3 as an
instant (`…Z`), Boot 3's as Jackson 2 writes a `Date` (`…+00:00`)
(`TestErrorTimestampFollowsTheBootLine`). (2) The request and response the
last filter passed on, wrappers included, are what the controller and the
error dispatch receive (`Ctx.in`/`out`); the mapping is looked up again
from the wrapper's method and headers, and a wrapper read no recording
covers (`getRequestURI`, context and servlet path, query string,
`getParameter`) is refused by name. The error dispatch's `getMethod` is
`GET` on Tomcat 11. (3) `webjava.Registration` holds the dispatcher types,
order and URL patterns of a filter, and the hook honours them or fails at
startup. **Measured:** `wrap` on all four lines, `TestFilterWrappers`,
`TestFilterRegistration`. **Why refuse the unrecorded reads.** A wrapper
can return anything from them; answering with the original request's
value would be a guess.

## W36. The request generator is a regression net, with held-out seeds

**Choice.** `internal/gen` draws requests over the witness's mappings from
a seed; eight lists (21,000 requests) are committed and recorded on 3.5 and
4.0. The first two seeds drove repairs; four more were drawn after them
and found more; all six replay with 0 differences. **Why.** The first
review's hand-written lists missed the interactions (a `params` condition
beside a method mismatch, `produces` parameters, a semicolon in a path).
**Residue.** The Boot 4 `HEAD` request with a malformed percent escape
(409 recorded, 400 produced) is left out of the lists.

## W37. Conditional requests are Spring's algorithm, not a rule of thumb

**Question.** The third review: `If-None-Match` with an equal strong tag, a
weak tag, a list or `*`, and `If-Unmodified-Since` answered wrongly.
**Choice.** `ServletWebRequest.checkNotModified` and `ETag.parse` of
Spring 6.2.19 and 7.0.3 (identical), read from their sources, and Tomcat's
`FastHttpDateFormat` for the dates; applied as `HttpEntityMethodProcessor`
applies them (a `ResponseEntity` with status 200 to a GET or HEAD only).
**Why.** The behaviour has quirks no rule of thumb finds: `*` does not match
on a GET (it is compared as a tag), `If-Unmodified-Since` is judged on a
GET and gives 412, a PUT is not evaluated at all. **Measured:** 4,200
requests per line (`cond`), every one equal, including malformed tags and
dates. **Alternative.** `ShallowEtagHeaderFilter` and
`WebRequest.checkNotModified`: not modelled, so refused at translation.

## W38. Go's library stands in for Java's only where a recording shows it agrees

**Choice.** A sweep of every parser and formatter (README, table). The
JDK's integer parsing is ported (digits of every script, `isWhitespace`,
the 21 messages), header values are Latin-1 and cookies Tomcat's RFC 6265
parser decoded as UTF-8, form posts read as bodies are re-encoded. **Why.**
A fullwidth digit, an Arabic-Indic digit and an em space bound in Spring and
gave 400 here; the class was open, so the scalar generator draws every
parameter from the input classes (6,000 requests, 0 differences). **Named
limits:** zone names of a date header beyond the US abbreviations, charset
and origin names in non-ASCII.

## W39. "Harmless" is shown for every value, not for one

**Choice.** Six rounds of values per line (each enum constant, true and
false, small, typical and extreme numbers, durations and sizes, each charset
of a list): a property is harmless only if all of them start Spring and
leave every answer as it was. Nine properties on Boot 3.5 and seven on Boot 4.0
moved to refused (mandatory file encoding, APR, the HTTP client library, the
thread and connection limits). **Why.** The first profile picked a value that
was harmless. **Excluded:** a value the binder cannot convert: Spring stops
with or without this pack.

## W40. A filter registered with no dispatcher types runs for REQUEST

**Choice.** `HookRegistered` follows `AbstractFilterRegistrationBean`: REQUEST
only, every type for a `OncePerRequestFilter`; the Filter bean order is that of
the bean itself (an `@Order` on its `@Bean` method is not read), after the
registration beans. `Hook(filters...)` keeps every type, for the security
chain, which Boot registers for REQUEST, ERROR and ASYNC. **Measured:**
`dispatch` on both lines (16 requests, eight registrations).

## W41. Response framing is reproduced, header order is named

**Choice.** Chunked after a Jackson write, `Content-Length` after a String or
byte write whatever the size, the buffer's 8192 for the rest, HEAD without a
length when nothing was written. **Why.** Measured on every exchange of both
lines (`framing`). Go writes headers sorted; to send them in Tomcat's order
the pack would have to write the response itself: named.

## W42. A converter the pack does not model starts, and what it may serve goes to Java

**Question.** Refusing the application at startup stopped the petclinic
demonstration. **Choice.** The converter plan (witness inventory, each
converter modelled or not) decides per request, before the handler runs, with
the assumption that an unmodelled converter reads and writes any type its
media types allow; what it may serve goes through the proxy, or is a named
501. **Measured:** `converters` (273 requests per line): 29 answered here, all
equal; 244 forwarded, every one an unmodelled converter wrote among them.
**Cost.** Most forwards are not needed; a per-type `canRead` / `canWrite` fact
in the dump would remove them.

## W43. A preflight request meets MVC again on the error dispatch

**Choice.** On Framework 6 the error dispatch rejects a preflight request for
the error controller (no CORS configuration): 403 `Invalid CORS request`, the
chain's headers kept; on Framework 7 the error page is served, and a direct
preflight to `/error` is the servlet's OPTIONS. **Measured:** `corserr`, 115
requests per line.

## W44. A witness that the recorder would write differently is stale

**Choice.** `TestWitnessesAreCurrent` compares the fields of every committed
witness with the freshest recording (the `cond` profile) and fails for a
missing one; every witness of 3.5 and 4.0 was recorded again, a dump with no
converter list is refused (`ConverterRefusal`, `ConverterPlan`).

## W45. Boot 4.1 and 4.2 are claimed for every profile family recorded on them

**Choice.** `Config.Boot` takes "4.1" and "4.2" as lines of their own
(`spring71()` for Boot 4.1 and later, `boot42()` for 4.2). Both were recorded
for every profile except `harmless-4*` and `jp-removed`; the property
classification is generated from each line's configuration metadata, and a
property a line has no harmless recording for is refused unless it is the
default. **Measured:** 35,252 exchanges per line, 0 differ; 137 exchanges
differ in status between the two lines, all separated by `boot42()`.
**Cost.** The harmless properties of 4.1 and 4.2 are not accepted; recording
`harmless-4` on those lines would admit them.

## W46. Converter facts are read when present and never required

**Choice.** `MVCConverter.CanWrite` / `CanRead` (per type, `supported` and
`mediaTypes`) narrow `foreignConverter`; absent, the converter's own media
types stand and the request is forwarded as before. The witness does not
record them yet: the generator's maker owns that (README, "Message
converters"). **Measured:** only with synthetic facts
(`TestForeignConverterFacts`); the 244 forwards of `converters` are
unchanged until the witness records them.

## W47. server.port and server.address are honoured, by whoever opens the listener

**Choice.** They were harmless by a rule that said "read by the generated
main", which on a line with no recorded harmless rounds meant refused: a
candidate started with `--server.port=P` did not start. They are honoured,
the component is named (`web.ListenAddress`, passed to `net.Listen`), and the
recorded effect is the `listener` probes on every line. The harmless rounds
were then recorded on 4.1 and 4.2 (`harmless-41`, `harmless-42` and six
rounds each: 708 and 6 x 166 exchanges identical to `default`), so the class
is derived by recording there as on 3.5 and 4.0. **Measured.** Honoured /
harmless / refused: 3.5 33/119/168, 4.0 31/121/128, 4.1 32/119/137,
4.2 32/119/144. **Residue.** The probes record that Spring listens where it is
told; that the generated main does is the generator's to check against
`ListenAddress`.

## W48. The container's request answers getParameter from the container

**Choice.** `ServletRequest.GetParameter` answers from the container's
parameters (`Ctx.containerParam`) and never asks the wrapper a filter passed
on; only the dispatcher's own read (`Ctx.param`, argument binding and
conditions) goes through the wrapper and is compared with the container's
answer (`checkParameter`). A wrapper that delegates, as rt/security's
firewalled request does, used to come straight back to `GetParameter`:
`TestWrapperDelegatesGetParameter` reproduced the stack overflow, on all four
lines. A wrapper that answers differently is refused by name: 501 with
`X-Jago-Not-Converted` and the parameter in the text (it was a bare panic).
**Swept** (no other re-entry): `GetHeader` and `GetMethod` read the original
request, `GetAttribute` the request's attribute map, `GetRequestURI`,
`GetQueryString` and `GetServletPath` fixed fields, `GetSession` the
request's session; the container's request has no body reader. The test calls
each through a delegating wrapper.

## W49. The converter plan is Spring's selection, in every possible world

**Choice.** The plan that forwards a request to Java for an unmodelled
converter was a union test (an acceptable type compatible with a converter's
media types), which forwarded every request with no `Accept` header or `*/*`
whatever the mapping produced. It is now the Framework's own steps
(`writeWithMessageConverters`: acceptable types, producible types from the
mapping or the converters, compatible intersection by specificity, first
concrete, first converter that can write it; `readWithMessageConverters`),
ported from the source of 6.2.19, 7.0.3, 7.0.10 and 7.1.0 (the same text; 7.1
adds `QUERY` to the methods that must find a reader), and run in every world
where an unmodelled converter the witness has no fact about is taken to read
or write the type, and not to. What differs between worlds, or reaches an
unmodelled converter (it writes, it reads, a 406 or a 415 lists it), is
forwarded. An answer decided at run time (a Content-Type the handler set, the
error it raised, Boot's error body) is checked where it is written, and
refused by name when an unmodelled converter would write it: the handler has
run. Boot's error body is negotiated without the mapping's `produces`, and
with a YAML converter first Spring writes it as YAML when the client says
nothing. A ProblemDetail is not that body (W50).
**Measured.** `converters` on all four lines, 554 requests (273 + 281): 153
answered here (before: 29 of the first 273, now 85), all equal to Spring's; 396
forwarded (214 for a converter); 5 refused by name. **Cost.** Without facts
the plan forwards what depends on what JAXB or YAML can write; and a handler
that sets a Content-Type an unmodelled converter writes is refused, not
forwarded.

## W50. A ProblemDetail is not a YAML or JAXB body

**Choice.** `getProducibleMediaTypes` adds `getSupportedMediaTypes(valueClass)` from each converter that can write the class (`AbstractMessageConverterMethodProcessor`, 6.2.19 lines 421-443, 7.0.3 and 7.0.10 lines 421-443, 7.1.0 lines 543-566). For a `ProblemDetail`, Jackson's `getSupportedMediaTypes(Class)` returns `getMediaTypesForProblemDetail` (`AbstractJackson2HttpMessageConverter` 6.2.19 line 209; `AbstractJacksonHttpMessageConverter` 7.0.3, 7.0.10 and 7.1.0 line 245). The JSON converters override that with `application/problem+json` (6.2.19 line 98; 7.0.3, 7.0.10 and 7.1.0 line 119). The YAML converters do not, so the base method's empty list stands (6.2.19 line 221; 7.0.3, 7.0.10 and 7.1.0 line 257) and they contribute nothing. JAXB's `canWrite` is false (`Jaxb2RootElementHttpMessageConverter` 6.2.19 line 126, 7.1.0 line 125): `ProblemDetail` has no `@XmlRootElement`. When nothing the client accepts intersects the producible list, `writeWithMessageConverters` tries the problem media types against that list (6.2.19 line 282, 7.0.3 line 280, 7.0.10 line 279, 7.1.0 line 402), which is how `Accept: application/yaml` on a `ProblemDetail` is still `application/problem+json`. A witness fact that says the YAML converter writes a `ProblemDetail` as `application/yaml` is `canWrite(type, null)` against the class-less media types; the pack does not treat it as a media type a `ProblemDetail` can be written as. An unknown converter class is unchanged: a request it may answer is forwarded, or refused by name once the handler has run. A declared return that is not a `ProblemDetail` (a String, a bean, Boot's error map) is still YAML's when the client says nothing and the YAML converter is first, and that request is forwarded or refused by name.
**Measured.** `problemneg` and `problemnegc`, 162 requests on each of 3.5.16, 4.0.2, 4.1.2 and 4.2.0. The content type does not differ across the lines. `problemneg` is compared in full (0 differ). On `problemnegc`, on every line, 101 are answered here and match, 57 are forwarded and 4 are refused by name (the rows Spring writes as YAML, and the rows a 406 would name the YAML or JAXB converter). The `converters` counts are unchanged: 153 answered, 396 forwarded, 5 refused.
