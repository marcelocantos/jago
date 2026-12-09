# rt/security

Spring Security's servlet behaviour in Go, for the surface REST services
use. The application's own security configuration (its
`SecurityFilterChain` bean methods, `UserDetailsService`,
`PasswordEncoder`, filters, entry points, `@PreAuthorize` annotations)
is translated; every call it makes into Spring Security lands here.

The rule of the pack is default-deny. A DSL member, configurer option or
expression it does not implement stops the chain from being built, at
startup, naming the member (`*security.NotImplementedError`). Nothing
runs with weaker protection than the application configured.

## What it is held to

Everything below is measured by `go test ./rt/security/...` against
fixtures recorded from real Spring by `testdata/recorder`.

| Recorded from | What | Replayed in Go |
|---|---|---|
| Spring Boot 3.5.16, Spring Security 6.5.11, Tomcat 10.1.55 | 935 HTTP exchanges over 20 configurations | 19 configurations: 915 exchanges identical in status, headers and body; 11 more are answered by Tomcat before any filter runs (below) |
| the same | the filters of 45 chains, from Spring's own log line | the same filters in the same order |
| the same | 3452 password-encoder results | all identical |
| Spring Boot 4.2.0, Spring Security 7.2.0 | 910 exchanges over 19 configurations | none: generation 7 is refused (below) |

Exchanges per configuration (Boot 3.5; `testdata/requests/<name>.txt`
holds the requests, `testdata/fixtures/boot-3.5/<name>.json` what Spring
answered):

| Configuration | Exchanges | What it exercises |
|---|---|---|
| basic | 155 | HTTP Basic; rules by pattern, method, role, authority, expression; malformed credentials; account states; pattern edge cases; the firewall |
| basic-noerror | 20 | the same with `/error` not open: the error dispatch is itself denied |
| stateless | 16 | `STATELESS`; a session the application made |
| sessions | 43 | one chain per session policy; what `Set-Cookie` each sends |
| csrf-session | 44 | CSRF on, token in the session, every state-changing method |
| csrf-cookie | 40 | cookie token repository, the masked and the plain request handler, ignored paths |
| no-entry-point | 7 | no mechanism configured: `Http403ForbiddenEntryPoint` |
| handlers | 36 | custom and default entry points and denied handlers, realm names, a token filter |
| chains, chains-default | 27 + 27 | several chains, shadowed chains, requests no chain matches |
| token | 41 | the shape of a JWT service: stateless, a filter before the standard ones, filters placed around them, the `AuthenticationManager` bean called from a login endpoint |
| anonymous | 17 | anonymous off and customised |
| headers | 26 | the security response headers and their options |
| cors | 44 | simple and preflight requests, origin patterns, wildcards |
| method | 248 | 49 method-security rules and an unadvised self-call, as anonymous and as four users |
| legacy | 25 | the deprecated chained DSL and `authorizeRequests` |
| userdetails | 19 | the application's own `UserDetailsService`, encoder, provider and manager |
| default-user | 5 | the user of `spring.security.user.*` |
| extra | 86 | logout, the request cache, path variables, a lambda rule, CSRF with an explicit session policy |
| default | 9 | Boot's own chain (form login): recorded, refused by name |

This is the maker's evidence. It is not acceptance: a reviewer adds
configurations and requests of their own and re-records.

## Implemented

Spring Security 6.x semantics (`security.Generation6`).

- **The chain.** `FilterChainProxy` with `StrictHttpFirewall`'s
  refusals, per-request selection of the first chain that matches,
  `securityMatcher` / `securityMatchers`, `web.ignoring()`, the error
  dispatch, the standard filters in `FilterOrderRegistration`'s order,
  `addFilterBefore` / `addFilterAfter` / `addFilterAt`.
- **The DSL** (lambda style and the deprecated chained style):
  `authorizeHttpRequests` and `authorizeRequests` with `requestMatchers`
  by pattern, by method and by `RequestMatcher`, `anyRequest`,
  `permitAll`, `denyAll`, `authenticated`, `fullyAuthenticated`,
  `anonymous`, `rememberMe`, `not()`, `hasRole`, `hasAnyRole`,
  `hasAuthority`, `hasAnyAuthority`, `access` with an
  `AuthorizationManager`, a lambda, or an expression; `csrf` (session
  and cookie repositories, the XOR-masked and the plain request handler,
  `ignoringRequestMatchers`, `requireCsrfProtectionMatcher`, `disable`);
  `cors` with a `CorsConfigurationSource`; `httpBasic` (realm, entry
  point); `sessionManagement().sessionCreationPolicy` (all four);
  `exceptionHandling` (entry point, denied handler, default entry point
  for a matcher); `anonymous`; `logout` (URL, matcher, success URL and
  handler, handlers, session invalidation); `headers` (content type
  options, XSS protection, cache control, HSTS, frame options, CSP and
  report-only, referrer policy, permissions policy, the three
  cross-origin policies, static headers, `defaultsDisabled`, `disable`);
  `requestCache` disabled; `authenticationProvider`,
  `userDetailsService`, `authenticationManager`.
- **Path matching.** Spring MVC's `PathPattern` (what `requestMatchers`
  uses under Boot 3) and `AntPathMatcher` (CORS sources, the saved
  request).
- **Authentication.** `AuthenticationManager`, `ProviderManager`,
  `DaoAuthenticationProvider`, `UserDetailsService`, the in-memory
  manager, `User` and its builder, tokens, the `SecurityContextHolder`
  bound to the logical thread, the global manager of
  `AuthenticationConfiguration`, Boot's default user, and the exceptions
  with Spring's messages.
- **Password encoders**, byte-compatible: BCrypt (a port of Spring's own
  implementation: `$2a`, `$2b`, `$2y`, `$2x`, `$2`, its validation and
  messages), the delegating encoder with every `{id}` Spring registers,
  NoOp, PBKDF2, scrypt, Argon2, the salted SHA-256 encoder, the MD5 /
  SHA-1 / SHA-256 / MD4 digest encoders, LDAP SHA.
- **Denied responses** as Spring gives them: unauthenticated and
  unauthorised, with and without Basic, the default and custom entry
  points and handlers, through the error dispatch and without it.
- **Method security.** `@PreAuthorize`, `@PostAuthorize`, `@Secured`,
  `@RolesAllowed`, `@PermitAll`, `@DenyAll` as `security.MethodRule`,
  with a compiled subset of SpEL (`expression.go` lists it).

## Refused by name

Asking for any of these stops the build of the chain or of the rule:

- Spring Security 5 (Spring Boot 2) and 7 (Spring Boot 4). Generation 7
  is recorded under `testdata/fixtures/boot-4.2` and differs from 6 in
  measured ways (the Basic challenge carries `charset="UTF-8"`, a
  password login gains the `FACTOR_PASSWORD` authority, a preflight
  request for a path with no CORS configuration is let through, the
  request cache no longer skips favicons); running it on the 6 behaviour
  would be a guess. Nothing is recorded for Spring Security 5:
  `WebSecurityConfigurerAdapter`, `antMatchers` and `mvcMatchers` do not
  exist here.
- `formLogin`, and with it the chain Spring Boot makes when the
  application declares none.
- Session options other than the creation policy: `maximumSessions`,
  `sessionFixation`, `invalidSessionUrl`, `sessionAuthenticationStrategy`.
- `logout().deleteCookies`; cookies with a positive `Max-Age`.
- `cors()` with no `corsConfigurationSource` bean (Spring falls back to
  Spring MVC's `@CrossOrigin` configuration), unless the generator
  asserts that Spring MVC has none.
- `RequestAuthorizationContext.getVariables()` (path variables in a
  rule); a path pattern with `**` anywhere but at the end; a pattern
  constraint Go's regular expressions cannot express.
- In expressions: `hasPermission`, `hasIpAddress`, `request`, `#root`,
  `T(...)`, method calls on values, collection selection and
  projection, arithmetic, `matches`, a property of an application
  object or a `@bean` call when the generated code supplies no reader
  or dispatcher. `@PreFilter` and `@PostFilter`.
- Not modelled at all, so a configuration that uses them does not
  convert: `rememberMe`, `oauth2Login`, `oauth2ResourceServer`, `saml2`,
  `x509`, `jee`, `requiresChannel`, `portMapper`, `passwordManagement`,
  `oneTimeTokenLogin`, `webAuthn`, role hierarchies, subclasses of
  `UsernamePasswordAuthenticationFilter` or `BasicAuthenticationFilter`,
  `SecurityContextRepository` and `RequestCache` implementations.

**JWT.** There is no `rt/jwt`. A service whose filter calls jjwt
(`io.jsonwebtoken`) or auth0 java-jwt has unmodelled references and
stays on Java until that pack exists. The filter-chain side of such a
service is covered (the `token` configuration); the token library is
not.

## Implemented from Spring's source, not covered by a recorded exchange

These follow the 6.5.11 source and no fixture exercises them yet; a
reviewer's cases should start here: `web.ignoring()`;
`securityMatcher(RequestMatcher)`; `requireCsrfProtectionMatcher`;
`defaultAuthenticationEntryPointFor`; `logoutRequestMatcher`,
`addLogoutHandler`, `invalidateHttpSession(false)`,
`clearAuthentication(false)`; `anonymous().key`; HSTS `preload`; the
cross-origin embedder and resource policies; the setters of the two
CSRF token repositories; `http.userDetailsService` and
`http.authenticationManager`; `setHideUserNotFoundExceptions(false)`;
`ProviderManager` with a parent that fails; header and parameter
validation by the firewalled request; `@AuthenticationPrincipal`; the
auto-configuration conditions; comparisons of strings with `<` and `>`
in expressions.

## Declared residue

What the replay does not decide, checked by hand or left to another
pack:

- **Requests Tomcat refuses itself** (11 in `basic`: encoded slashes and
  backslashes, NUL, malformed and non-UTF-8 escapes, a fragment in the
  request target, `CONNECT`). The replay only checks they are not
  served. They are the web pack's.
- **Framing headers** (`Content-Length`, `Transfer-Encoding`) are not
  compared. Four exchanges marked `@ webbody` compare without the body
  and content type, which Boot's error controller negotiates from
  `Accept`.
- **The firewall's message** names one forbidden string when several
  apply; Spring picks by `HashSet` order, this by sorted order. The
  message is not observable over HTTP (the status is).
- **The saved request** is saved and removed as Spring does, but a
  request that matches it is not re-played with the saved headers and
  parameters (that matters to form login only).
- **Servlet API integration** (`request.getUserPrincipal()`,
  `isUserInRole`, `login`, `logout`) is not provided: the web pack must
  not model those members.
- **The password upgrade** on login (`{noop}` to `{bcrypt}` in the
  in-memory manager) is implemented and not observable in the fixtures.
- An expression that reads a property through a null value fails with
  the exception of the generated accessor, not Spring's
  `IllegalArgumentException`; both are a 500.

## Re-recording

The recorder is a Spring Boot application (`testdata/recorder`, Gradle,
no Boot plugin, the Boot version a property) with one configuration per
profile, and a Go driver that builds it, boots it once per
configuration on a free port, sends the committed requests, and writes
what came back. Values that change from run to run (session ids, CSRF
tokens, timestamps) are replaced by a description of their shape, by
the same function the replay applies to the Go side
(`sectest.Normalize`). Fixtures are never edited.

```bash
GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 3.5.16
GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 4.2.0
# one configuration only (RECORDED.txt is left alone):
GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 3.5.16 -profiles basic,encoders
# or, detached:
cv -d -pool default -label security-record security-record
```

It needs JDK 21 and the `gradle` CLI, builds under
`$(scratch-root)/jago-security-rec`, and takes about two minutes per
Boot version. Re-recording 3.5.16 changes only `encoders.jsonl` (random
salts).

To add a case: add requests to a list in `testdata/requests/` (the
format is in `sectest/fixture.go`), or a configuration class with a
`@Profile` and a list of the same name, re-record, and build the same
configuration in `configs_test.go` in the shape the translator emits.
`TestEveryFixtureIsReplayed` fails for a fixture nobody replays.

## For the generator

**Startup wiring.**

1. Build one `*security.Configuration` with `security.NewConfiguration`
   (the model's bean for `AuthenticationConfiguration`). Its arguments
   are the bean lookups Spring does by type: the single
   `UserDetailsService`, `PasswordEncoder`, `UserDetailsPasswordService`
   beans, the `AuthenticationProvider` beans, the application's
   `AuthenticationManager` bean (lazily), the bean named
   `corsConfigurationSource`, and the Spring Security generation of the
   original application.
2. `HttpSecurity` is a prototype bean: call
   `configuration.HttpSecurity()` once per injection point. A second
   chain built from one instance panics.
3. Run each translated `SecurityFilterChain` bean method. Collect the
   chains in bean order (`@Order`, then registration order) and build
   `security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: ...})`.
   A `WebSecurityCustomizer`'s `web.ignoring()` matchers go in
   `Ignoring`. An error, or a `*security.NotImplementedError` panic
   from any of this, is a refusal to start: print it and exit.
4. Install the proxy in the web pack's filter hook so that it runs
   before dispatch for the **request and the error dispatch** (Boot
   registers it for `REQUEST`, `ERROR`, `ASYNC`, order -100). A
   translated `Filter` bean is also a servlet filter of its own, after
   the proxy, as Boot registers it.

**The servlet seam.** `servlet.go` declares the part of the servlet API
the pack calls, as Go interfaces with Java's method names. The web
pack's Go types for `HttpServletRequest`, `HttpServletResponse`,
`HttpSession`, `Filter` and `FilterChain` must be these (make these
aliases of them). The container must:

- hand the dispatcher the request and response the chain passed on,
  not its own: the filters wrap them (firewall checks, writing the
  security headers before a commit);
- implement `sendError` as Tomcat does: the response counts as
  committed, and after the filter chain unwinds an error dispatch to
  `/error` runs through the filter hook again with dispatcher type
  `ERROR` and the `jakarta.servlet.error.*` attributes; a second
  `sendError` inside it leaves the bare status;
- provide sessions (`JSESSIONID`): the request cache, CSRF and the
  session policies create and read them;
- give `getWriter()` the servlet default charset, and make a relative
  `sendRedirect` location absolute, as Tomcat 10 does (the filters pass
  a relative one, as Spring's do);
- not model `getUserPrincipal`, `getRemoteUser`, `isUserInRole`,
  `authenticate`, `login`, `logout`.

`sectest.Container` is a working reference of all of this, used by the
pack's tests.

**Translated code.**

- A member marked `thread: true` takes `th *java.Thread`; so does every
  interface method an application class implements for this pack
  (`LoadUserByUsername`, `DoFilterInternal`, `Commence`, `Handle`,
  `Authenticate`, `Check`, `Logout`, `OnLogoutSuccess`).
- An interface of this pack that an application class implements is the
  Go interface; the class's method takes the capitalised name. A lambda
  for the same interface is wrapped in its adapter:
  `security.AccessDeniedHandlerFunc(func(...) {...})`, and likewise
  `AuthenticationEntryPointFunc`, `RequestMatcherFunc`,
  `AuthorizationManagerFunc`, `UserDetailsServiceFunc`,
  `AuthenticationManagerFunc`, `LogoutHandlerFunc`,
  `LogoutSuccessHandlerFunc`, `CorsConfigurationSourceFunc`.
  `Customizer<T>` is a plain `func(T)`.
- An application filter class embeds `security.OncePerRequestFilter`
  (or `GenericFilterBean`), declares `DoFilterInternal`, and has a
  `Class_()`: `addFilterBefore` and friends place filters by class
  name, and a filter runs once per request by class name, so two
  instances of one class in a chain run once, as in Spring.
- An exception handed to an entry point or handler is the
  `*AuthenticationException` / `*AccessDeniedException` part of the
  thrown object; `Self()` gives the object.
- `UserDetails`' four account-state methods are default methods in
  Java: calls go through `security.UserIsEnabled` and friends, so an
  application class need not declare them.

**A proxy for a secured method.** For each method with a security
annotation (merged with its class's; method security only applies when
the application has `@EnableMethodSecurity`, with `securedEnabled` /
`jsr250Enabled` for those annotations), compile a rule once at startup
and emit `m__proxy`:

```go
var rule_docOwner = mustRule(&security.MethodRuleArgs{
    Method:       "SecuredService.docOwner",
    PreAuthorize: "#doc.owner == authentication.name",
    Beans:        beanDispatcher,     // for @bean.method(...); nil refuses them
    Properties:   propertyReader,     // for principal.<property>; nil refuses them
})

func (this *SecuredService) docOwner__proxy(th *java.Thread, doc *Doc) string {
    rule_docOwner.Before(th, func(path string) any {
        switch path {
        case "doc.owner":
            return java.SAny(doc.getOwner())
        }
        panic("unreachable")
    })
    r := this.docOwner(th, doc)
    rule_docOwner.After(th, nil) // @PostAuthorize; its paths start with "returnObject"
    return r
}
```

`rule.VariablePaths()` lists the `#argument.property` and
`returnObject.property` paths the rule reads; the generator resolves
each against the Java types at build time and emits the accessor.
`Expression.BeanCalls()` lists the `@bean.method` calls for the
dispatcher. A denial panics with `AuthorizationDeniedException`.

**The generated module** needs `golang.org/x/crypto` (scrypt, Argon2,
MD4) and `rt/wiring` (the two auto-configuration conditions) beside
this package.

**Build-time checks.**

- `security.NewMethodRule` and `security.CompileExpression` for every
  annotation and every `access("...")` string: an error is a refusal,
  and the operation stays on Java.
- The filters of each chain the Go binary builds
  (`DefaultSecurityFilterChain.FilterClassNames()`) must equal the
  `security_chains` the witness boot observed for the same
  configuration.
- `spring.mvc.pathmatch.matching-strategy` must not be
  `ant_path_matcher`: the rules are matched with `PathPattern`.
- `spring.security.filter.dispatcher-types` and `.order` at their
  defaults; `server.servlet.context-path` empty unless the web pack
  reports the context path through the seam.
- A handler parameter annotated `@AuthenticationPrincipal` is
  `security.AuthenticationPrincipal(th)`, cast to the parameter type
  (null when it is not of that type); a parameter of type
  `Authentication` or `Principal` is `security.CurrentAuthentication(th)`.

## Layout

| Path | What |
|---|---|
| `*.go` | the pack (copied into every generated module) |
| `sectest/` | the fixture format, the request runner, the test servlet container (not copied) |
| `testdata/recorder/` | the Spring Boot recorder and its Go driver |
| `testdata/requests/`, `testdata/encoders/` | the committed inputs |
| `testdata/fixtures/boot-<line>/` | what real Spring answered; `RECORDED.txt` says from what |
| `DECISIONS.md` | the judgement calls |
| `packs/models/spring-security.yaml` | the model entries, checked against this source by `TestModelMatchesPack` |
