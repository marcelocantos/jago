# rt/web: Spring MVC and Boot's error handling

`rt/web` is the Go side of Spring MVC under Spring Boot: which handler
the `DispatcherServlet` chooses, argument binding, response writing,
exception resolution, Boot's error response, bean validation of request
bodies, CORS, and the servlet container around them (sessions, the
error dispatch, the filter hook). A request whose mapping is not
converted is proxied to the original Java service.

JSON is [rt/json](../json/README.md). Spring Security is
[rt/security](../security/README.md); it plugs into the filter hook.

## Evidence

Everything below is **measured** unless marked otherwise. The oracle is
real Spring Boot: the recorder under
[testdata/recorder](testdata/recorder) is a Spring Boot application, and
[testdata/fixtures](testdata/fixtures) holds what it answered. No
fixture is written or edited by hand.

| Line | Recorded from | Exchanges | Replayed |
|---|---|---|---|
| `boot-3.5` | Boot 3.5.16, Spring 6.2.19, Tomcat 10.1.55, Jackson 2.21.4, Hibernate Validator 8.0.3 | 2,409 | all |
| `boot-4.0` | Boot 4.0.2, Spring 7.0.3, Tomcat 11.0.15, Jackson 3.0.4, Hibernate Validator 9.0.1 | 2,409 | all |

`TestFixtures` builds the recorder's Go side for each recorded profile
from the witness dumps recorded with it, the way generated code does
([webtest](webtest/adapter.go)), and replays every exchange: status,
every header except `Content-Length` and `Transfer-Encoding`, and the
body as text, and whether the server dropped the connection mid-body.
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
- **The container.** A context path; sessions and `JSESSIONID`;
  `sendError` followed by the error dispatch through the filters;
  redirects made absolute; what Tomcat refuses before Spring sees it
  (TRACE, `CONNECT`, an encoded slash, backslash or NUL, a fragment, an
  escape that is not UTF-8, a path outside the context), with its error
  page; the limit on the request line and headers (8192 bytes in all,
  `server.max-http-request-header-size`: 400 and Tomcat's page past it);
  a form body past 2MB (Tomcat 10 parses none of it, Tomcat 11 answers
  413 when a parameter is read); what Tomcat has already sent when a
  response body fails half way (the partial JSON, closed, is a 200 once
  more than its 8192-byte buffer has been written).
- **Proxying.** With an upstream configured, every request the Go side
  has no converted handler for goes to the Java service as the client
  sent it, and the service's answer comes back as it wrote it
  ([proxy.go](proxy.go)): the request line and target byte for byte,
  `Host`, every header with its values (nothing is added: no
  `Accept-Encoding`, no `User-Agent`, no `X-Forwarded-For`;
  `Proxy-Authorization`, `Connection`, `Keep-Alive`, `TE`, `Trailer`,
  `Upgrade` and `Expect` are forwarded), the body framed as the client
  framed it (`Content-Length`, or chunked with its trailers), `Expect:
  100-continue` held until the service answers, an upgrade as a tunnel.
  The response is the service's own bytes: its status line with its
  reason phrase (Tomcat sends none: `HTTP/1.1 200 `), its headers
  without a `Date` or `Content-Type` it did not send, the body whole
  (compressed or not, chunked with its trailers, close-delimited), a
  `101` as a tunnel. `TestProxyForwardsWhatTheClientSent`,
  `TestProxyUpgrade` and `TestProxyDeclaredResidue` use a raw upstream
  that records the bytes it receives.
- **Configuration is default-deny** ([properties.go](properties.go)):
  every property the Boot jars bind under `server.*`, `spring.mvc.*`,
  `spring.web.*`, `spring.servlet.*`, `spring.http.*`,
  `spring.jackson.*`, `spring.validation.*` and `spring.resources.*` is
  honoured (with a recording), harmless (with a reason) or refused by
  name; see "Configuration properties" below.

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
  `text/xml` or `+xml` (`App.Register`);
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
  in a message template;
- `@CrossOrigin(originPatterns)`, a headers condition this package
  cannot express, an upstream with a path prefix;
- Boot lines other than 3.x and 4.x;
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
| compression, other character encodings, TLS, HTTP/2, `server.servlet.session.*`, the other Tomcat settings that change an answer | R: refused properties |

### Declared residue

Verified by hand or pinned by a test, not matched by the oracle:

- Go's HTTP server parses the request line before any handler and answers
  what it cannot parse with its own `400 Bad Request` (a plain-text
  body), where Tomcat answers 400 with its error page: a malformed
  percent escape in the path (`bad-percent-path`, `bad-percent`), a raw
  NUL byte in the target (`nul-raw`; `%00` is matched), and a request
  line without a version (`no-version`: Tomcat serves it as HTTP/0.9, a
  bare body with no status line). The Go answers are pinned
  by `TestFixtures` (the `residue` table); Tomcat's are recorded in the
  `container` profile (`container.txt`, requests marked `@ residue=`).
  The header-size limit is measured from what Go parsed: a header
  written with unusual whitespace around its value (which Go trims), or
  folded, can differ from Tomcat's count by those bytes.
- The proxy forwards what Go's server parsed: header names arrive in
  canonical form (`te` is `Te`), their order is alphabetical by name
  (repeated values keep their order), and a `POST` with neither a
  `Content-Length` nor a body reaches the service as it came, without
  one. `TestProxyDeclaredResidue` captures these.
- Tomcat 11's exception for a form body past 2MB is not named by the
  recordings (only the 413); the class used here is a stand-in
  (`org.apache.tomcat.util.http.PostTooLargeException`).
- The identity hash in `Failed to convert … value: '[Ljava.lang.String;@…'`.

### Configuration properties

`ConfigFromProperties` (or `ConfigFromSource`, for a source that can list
its keys, which also sees an entry of a map such as
`spring.mvc.contentnegotiation.media-types.xml` and a property in any of
the binder's relaxed spellings) is **default-deny**. The properties the
auto-configuration behind these packs binds are extracted from
`META-INF/spring-configuration-metadata.json` of each line's Boot jars
(`testdata/configmeta`, `go run ./internal/genconfig`), 320 properties on
Boot 3.5 and 280 on Boot 4.0 under the prefixes `server.`,
`spring.mvc.`, `spring.web.`, `spring.servlet.`, `spring.http.`,
`spring.jackson.`, `spring.validation.`, `spring.resources.` and
`spring.mandatory-file-encoding`. [properties.go](properties.go) puts each
in one set:

- **honoured**, with a recorder profile that sets it
  (`TestHonouredPropertiesHaveRecordings`): `server.servlet.context-path`,
  `spring.mvc.problemdetails.enabled`, the error properties
  (`server.error.*` on Boot 3, `spring.web.error.*` on Boot 4:
  `include-message`, `include-binding-errors`, `include-exception`,
  `include-path`, `path`), `server.max-http-request-header-size`, and all
  of `spring.jackson.*`, which reaches the pack through the witness (the
  application's own `ObjectMapper`, whose every feature, date format, time
  zone, inclusion and naming strategy the dump records; `rt/json` refuses a
  setting it does not implement);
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
  `server.servlet.session.*`, `spring.web.locale`,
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
```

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
last filter passed on. `webjava.Hook` adapts filters written against
rt/security's servlet interfaces.

`*web.ServletRequest`, `*web.ServletResponse` and `*web.Session` carry
the servlet API's method names. They satisfy rt/security's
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
| `proxy.go` | the reverse proxy to the Java service |
| `testdata/fixtures/boot-<line>/<profile>/` | what real Spring answered, and the dumps |
| `testdata/modelprobe/` | the Java probe of the model files |
| [DECISIONS.md](DECISIONS.md) | the judgement calls |
