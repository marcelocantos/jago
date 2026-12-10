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
| `boot-3.5` | Boot 3.5.16, Spring 6.2.19, Tomcat 10.1.55, Jackson 2.21.4, Hibernate Validator 8.0.3 | 2,160 | all |
| `boot-4.0` | Boot 4.0.2, Spring 7.0.3, Tomcat 11.0.15, Jackson 3.0.4, Hibernate Validator 9.0.1 | 2,160 | all |

`TestFixtures` builds the recorder's Go side for each recorded profile
from the witness dumps recorded with it, the way generated code does
([webtest](webtest/adapter.go)), and replays every exchange: status,
every header except `Content-Length` and `Transfer-Encoding`, and the
body as text. Two exchanges per profile belong to one operation the pack
refuses (below) and are not compared.

By request list (each line): routing 62, conditions 296, bind-path 219,
bind-param 390, bind-header 66, bind-body 276, response 162, errors
164, advised 168, validation 72, api 207, pilot 78. The profiles are
`default`, `errors` (the `include-*` error properties), `problem`
(`spring.mvc.problemdetails.enabled`), `catchall` (a global
`@ExceptionHandler(Exception.class)` advice), `jackson-a` (another
mapper configuration) and `pilot` (a context path and the pilot
service's advice).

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
lines. Profiles whose properties exist on one Boot major only carry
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
  (TRACE, an encoded slash, backslash or NUL, a fragment, an escape
  that is not UTF-8, a path outside the context), with its error page.
- **Proxying.** With an upstream configured, every request the Go side
  has no converted handler for goes to the Java service unchanged:
  method, path, query, headers and body.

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

- a `java.time` parameter without `@DateTimeFormat` (Spring parses it in
  a locale's short style), `@DateTimeFormat` by style, and conversion to
  a type not listed above;
- `@ModelAttribute`, `@RequestPart` and multipart, `@SessionAttribute`,
  `@MatrixVariable`, `HttpEntity` parameters, `UriComponentsBuilder` as
  a parameter, `Principal`: any parameter without one of the binding
  annotations above;
- Spring MVC's built-in method validation (constraints on the
  parameters of a controller that is not `@Validated`), constraints on
  a return value, validation groups, class-level and composed
  constraints, constraints outside `jakarta.validation.constraints`
  without a translated validator, `flags` on `@Pattern`, an expression
  in a message template;
- `@CrossOrigin(originPatterns)`, a headers condition this package
  cannot express, an upstream with a path prefix;
- Boot lines other than 3.x and 4.x; `server.error.include-stacktrace`,
  `spring.mvc.servlet.path`, `spring.mvc.pathmatch.matching-strategy`,
  content negotiation by parameter and
  `server.forward-headers-strategy` set away from their defaults.

Not implemented and not detected by this package (the generator must
not convert an application that relies on them): view resolution and
any non-`@ResponseBody` controller, `HandlerInterceptor`s,
`ResponseBodyAdvice`/`RequestBodyAdvice`, custom `HttpMessageConverter`s
and argument resolvers, async results (`DeferredResult`, `Callable`,
`SseEmitter`), locale resolution beyond `Accept-Language` for the
whitelabel page, XML, static resources (every unmapped path is a 404),
global CORS configuration (`addCorsMappings`).

Declared residue (verified by hand, not by the oracle):

- Go's HTTP server answers a request line it cannot parse (a malformed
  percent escape, `CONNECT` with a path) with its own 400 before any
  handler runs; Tomcat answers with its error page. Both refuse.
- The identity hash in `Failed to convert … value: '[Ljava.lang.String;@…'`.

## For the generator

Startup:

```go
cfg, err := web.ConfigFromProperties("4.0", env.Get)   // the application's Boot line and configuration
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
| `String` | `c.Text(s)` |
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
choose is not converted, or when no mapping matches (the Java service
then answers its own 404 or 405). Filters do not run for proxied
requests.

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
  (`method`, `exceptions`, `parameters`, `responseStatus`, `returns`);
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
| `testdata/fixtures/boot-<line>/<profile>/` | what real Spring answered, and the dumps |
| `testdata/modelprobe/` | the Java probe of the model files |
| [DECISIONS.md](DECISIONS.md) | the judgement calls |
