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

Everything below is measured by `make security-test` against fixtures
recorded from real Spring by `testdata/recorder`. The test needs
Docker (PostgreSQL for the pilot configuration), JDK 21 and `gradle`
(the translator probe compiles against real Spring Security).

| Recorded from | Spring Security | Exchanges | Replayed in Go |
|---|---|---|---|
| Spring Boot 3.5.16, Tomcat 10.1 | 6.5.11 | 1043 over 23 configurations | all but the 9 of Boot's default chain (refused): 1019 identical in status, headers and body, 15 answered by Tomcat before any filter (only checked not to be served) |
| Spring Boot 4.0.2, Tomcat 11.0 | 7.0.2 | 1018 over 22 | all but the same 9: 994 identical, 15 answered by Tomcat |
| Spring Boot 4.2.0, Tomcat 11.0 | 7.2.0 | 1018 over 22 | as 4.0 |

On every line the chains have the filters Spring logged for them, in
its order, and the pilot configuration's SQL matches statement for
statement. The 3452 password-encoder results (recorded once, from
6.5.11) are all identical.

Exchanges per configuration (`testdata/requests/<name>.txt` holds the
requests, `testdata/fixtures/boot-<line>/<name>.json` what Spring
answered):

| Configuration | Exchanges | What it exercises |
|---|---|---|
| **pilot** | 48 | the pilot service's configuration exactly (below), with the SQL of each request |
| pilot-plain | 7 | the same without the service's catch-all exception advice |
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
| method | 254 | 51 method-security rules and an unadvised self-call, as anonymous and as four users |
| legacy | 25 | the deprecated chained DSL and `authorizeRequests` (Spring Security 6 only) |
| userdetails | 19 | the application's own `UserDetailsService`, encoder, provider and manager |
| default-user | 5 | the user of `spring.security.user.*` |
| extra | 86 | logout, the request cache, path variables, a lambda rule, CSRF with an explicit session policy |
| options | 47 | `web.ignoring()`, matcher lambdas, token repositories under other names, logout options, header policies, a chain's own users, provider and manager, the firewall on a header value, `@AuthenticationPrincipal` |
| default | 9 | Boot's own chain (form login): recorded, refused by name |

This is the maker's evidence. It is not acceptance: a reviewer adds
configurations and requests of their own and re-records.

## The Spring Security lines

`security.UseVersion(version)` selects the line once, at startup, from
the version of `spring-security-core` on the original application's
class path. Only the recorded lines are accepted, in any patch
release: **6.5**, **7.0**, **7.2**. Anything else is refused by name.

What differs, each difference from the recordings:

| | 6.5 | 7.0 | 7.2 |
|---|---|---|---|
| A password login's authorities | the user's | plus `FACTOR_PASSWORD` | as 7.0 |
| A path with no CORS configuration | `Vary` headers added; a preflight is rejected 403 | left alone; a preflight is answered 200 | as 7.0 |
| The request cache and `favicon.*` | not saved | saved (a session is created) | as 7.0 |
| `InMemoryUserDetailsManager`'s not-found message | names the user | `user not found` | as 7.0 |
| `authorizeRequests()` | exists | removed | removed |
| The Basic challenge | `Basic realm="Realm"` | the same | `Basic realm="Realm", charset="UTF-8"` |
| A chain with a Content-Security-Policy | | | has `ContentSecurityPolicyNonceGeneratingFilter` before the header writer |

Between Boot 4.0 and 4.2, 198 of the 910 exchanges of the first 19
configurations differ, and only in the
two 7.2 rows above and in two things that are not this pack's: Spring
MVC 7.1 answers `OPTIONS` with `QUERY` in `Allow` and an `Accept-Query`
header, and a redirect's `Location` is left relative. The pilot is on
7.0: its Basic challenge has no `charset`.

The servlet container changes with Boot 4 as well (Tomcat 11, Servlet
6.1): **the error dispatch is made as a GET**, whatever the request's
method. A request the firewall refused for its method (`FOO`, `TRACE`)
therefore gets Boot's JSON error body under Boot 4 and a bare status
under Boot 3. That is the container's to reproduce.

## The pilot configuration

`pilot` is spring-petclinic-rest's `BasicAuthenticationConfig` with a
profile in place of its property condition and nothing else changed,
recorded against PostgreSQL in Docker with the pilot's `users` and
`roles` tables and its BCrypt hash, under the context path
`/petclinic/` with Boot's default error handling, and with a copy of
the service's `@ExceptionHandler(Exception.class)` advice. What real
Spring answers on Boot 4.0.2:

- **`GET /petclinic/api/owners` with no `Authorization`**: 401, no
  body, `WWW-Authenticate: Basic realm="Realm"`,
  `Set-Cookie: JSESSIONID=...; Path=/petclinic; HttpOnly` (the request
  cache saves the request in a session), and the security headers
  (`Cache-Control`, `Pragma`, `Expires`, `X-Content-Type-Options`,
  `X-Frame-Options`, `X-XSS-Protection`). The body is empty because the
  error dispatch to `/error` is itself denied. No SQL.
- **Wrong password, unknown user, disabled user, a user with no
  roles**: the same 401.
- **An authenticated user without the role**: with the service's
  advice, **500** `application/problem+json` with title
  `AuthorizationDeniedException`. The advice catches the denial before
  Spring Security's filter sees it. Without the advice (`pilot-plain`)
  it is 403 through `AccessDeniedHandlerImpl` and Boot's JSON error
  body. A path with no handler is a 500 the same way.
- **With `X-Requested-With: XMLHttpRequest`**: 401 with no challenge
  and no cookie. With `Accept: application/json`: the challenge, no
  cookie.
- **Outside the context path**: Tomcat's own 404; `/petclinic` itself
  redirects to `/petclinic/`.

The SQL, from PostgreSQL's statement log, for every request that
carries well-formed Basic credentials, outside any transaction, both
on the same pooled connection:

```
select username,password,enabled from users where username=?    [$1 = '<name>']
select username,role from roles where username=?                 [$1 = '<name>']
```

The second is not sent when the first finds no row. A wrong password
sends both (the user is loaded, then the password is checked). The
first request on a new connection is preceded by the pool's
`SHOW TRANSACTION ISOLATION LEVEL`. Nothing is cached: every request
with credentials sends them again.

The replay builds the same configuration in Go over `rt/jdbc` against
the same PostgreSQL and compares every exchange and every statement
(text, bind values, order, connection): 48 + 7 exchanges and 55
statements, identical on all three lines.

## Implemented

- **The chain.** `FilterChainProxy` with `StrictHttpFirewall`'s
  refusals (of the request line, and of header values when they are
  read), per-request selection of the first chain that matches,
  `securityMatcher` / `securityMatchers`, `web.ignoring()`, the error
  dispatch, the standard filters in `FilterOrderRegistration`'s order,
  `addFilterBefore` / `addFilterAfter` / `addFilterAt`.
- **The DSL** (lambda style, method references, and under 6.5 the
  deprecated chained style): `authorizeHttpRequests` and
  `authorizeRequests` with `requestMatchers` by pattern, by method and
  by `RequestMatcher`, `anyRequest`, `permitAll`, `denyAll`,
  `authenticated`, `fullyAuthenticated`, `anonymous`, `rememberMe`,
  `not()`, `hasRole`, `hasAnyRole`, `hasAuthority`, `hasAnyAuthority`,
  `access` with an `AuthorizationManager`, a lambda, or an expression;
  `csrf` (session and cookie repositories and their names, the
  XOR-masked and the plain request handler, `ignoringRequestMatchers`,
  `requireCsrfProtectionMatcher`, `disable`); `cors` with a
  `CorsConfigurationSource`; `httpBasic` (realm, entry point);
  `sessionManagement().sessionCreationPolicy` (all four);
  `exceptionHandling` (entry point, denied handler, default entry point
  for a matcher); `anonymous`; `logout` (URL, matcher, success URL and
  handler, handlers, keeping the session or the authentication);
  `headers` (content type options, XSS protection, cache control, HSTS,
  frame options, CSP and report-only, referrer policy, permissions
  policy, the three cross-origin policies, static headers,
  `defaultsDisabled`, `disable`); `requestCache` disabled;
  `authenticationProvider`, `userDetailsService`,
  `authenticationManager`.
- **Global authentication.** `AuthenticationManagerBuilder` in an
  `@Autowired` configuration method: `jdbcAuthentication()` with
  `dataSource`, `usersByUsernameQuery`, `authoritiesByUsernameQuery`,
  `groupAuthoritiesByUsername`, `rolePrefix`, `passwordEncoder`;
  `userDetailsService`; `authenticationProvider`. Once it is
  configured the bean lookups back off, as Spring's do.
  `JdbcUserDetailsManager` (the read side) over `rt/jdbc`.
- **Path matching.** Spring MVC's `PathPattern` and `AntPathMatcher`.
- **Authentication.** `AuthenticationManager`, `ProviderManager`,
  `DaoAuthenticationProvider`, `UserDetailsService`, the in-memory
  manager, `User` and its builder, tokens, the `SecurityContextHolder`
  bound to the logical thread, Boot's default user, and the exceptions
  with Spring's messages.
- **Password encoders**, byte-compatible: BCrypt (a port of Spring's
  own), the delegating encoder with every `{id}` Spring registers,
  NoOp, PBKDF2, scrypt, Argon2, the salted SHA-256 encoder, the digest
  encoders, LDAP SHA.
- **Method security.** `@PreAuthorize`, `@PostAuthorize`, `@Secured`,
  `@RolesAllowed`, `@PermitAll`, `@DenyAll` as `security.MethodRule`,
  with a compiled subset of SpEL (`expression.go` lists it), including
  a bean's property as a value and as a role:
  `hasRole(@roles.OWNER_ADMIN)`.

## Refused by name

Asking for any of these stops the build of the chain or of the rule:

- Any Spring Security line but 6.5, 7.0 and 7.2. Nothing is recorded
  for Spring Security 5 (Spring Boot 2): `WebSecurityConfigurerAdapter`,
  `antMatchers` and `mvcMatchers` do not exist here.
- `formLogin`, and with it the chain Spring Boot makes when the
  application declares none.
- Session options other than the creation policy: `maximumSessions`,
  `sessionFixation`, `invalidSessionUrl`, `sessionAuthenticationStrategy`.
- `jdbcAuthentication().withDefaultSchema()` and `.withUser(...)`;
  `inMemoryAuthentication()` and `ldapAuthentication()` on the global
  builder (not modelled).
- `logout().deleteCookies`; cookies with a positive `Max-Age`.
- `cors()` with no `corsConfigurationSource` bean, unless the generator
  asserts that Spring MVC has no CORS configuration of its own.
- `RequestAuthorizationContext.getVariables()`; a path pattern with
  `**` anywhere but at the end; a pattern constraint Go's regular
  expressions cannot express; a Content-Security-Policy with the
  `{nonce}` placeholder (7.2).
- In expressions: `hasPermission`, `hasIpAddress`, `request`, `#root`,
  `T(...)`, method calls on values, collection selection and
  projection, arithmetic, `matches`, a bean reference outside method
  security, a property of an application object or a `@bean.method()`
  call when the generated code supplies no reader or dispatcher.
  `@PreFilter` and `@PostFilter`.
- Not modelled at all, so a configuration that uses them does not
  convert: `rememberMe`, `oauth2Login`, `oauth2ResourceServer`, `saml2`,
  `x509`, `jee`, `requiresChannel`, `portMapper`, `passwordManagement`,
  `oneTimeTokenLogin`, `webAuthn`, role hierarchies, subclasses of
  `UsernamePasswordAuthenticationFilter` or `BasicAuthenticationFilter`,
  `SecurityContextRepository` and `RequestCache` implementations.

**JWT.** There is no `rt/jwt`. A service whose filter calls jjwt
(`io.jsonwebtoken`) or auth0 java-jwt has unmodelled references and
stays on Java until that pack exists.

## Following Spring's source with no recording behind it

- `DefaultWebSecurityCondition` (Boot 3's class name; Boot 4's is not
  verified and not listed). Its Go form is "no `SecurityFilterChain` is
  registered"; the `default` recording shows Boot's chain when the
  application has none, which is indirect.
- `jdbcAuthentication()`'s `groupAuthoritiesByUsername` and
  `rolePrefix`; the global builder's `userDetailsService` and
  `authenticationProvider`.
- The password upgrade on login, which no exchange can observe.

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

0. Call `security.UseVersion(v)` first, with the version of
   `spring-security-core` found among the application's jars
   (`7.0.2` for the pilot). An error is a refusal to start: the line
   was not recorded.
1. Build one `*security.Configuration` with `security.NewConfiguration`
   (the model's bean for `AuthenticationConfiguration`). Its arguments
   are the bean lookups Spring does by type: the single
   `UserDetailsService`, `PasswordEncoder`, `UserDetailsPasswordService`
   beans, the `AuthenticationProvider` beans, the application's
   `AuthenticationManager` bean (lazily), and the bean named
   `corsConfigurationSource`.
1a. Run the application's `@Autowired` configuration methods that take
   an `AuthenticationManagerBuilder` (`configureGlobal`) with
   `configuration.AuthenticationManagerBuilder()` **before any
   `SecurityFilterChain` bean method**, as Spring runs them when it
   creates the configuration class. Configuring the builder after the
   first chain is built panics.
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
pack's tests. The web pack's own container runs the same filters
through `rt/web/webjava.Hook`, which bridges the two methods whose
results are this package's interfaces (`GetSession`, `GetWriter`); its
`TestSecuritySeam` replays the `basic` and `extra` recordings of Boot
3.5 (241 exchanges) with no difference. Not yet run through the web
pack's container: the Boot 4 recordings, the pilot configuration, the
context path, and Tomcat 11's error dispatch as a GET.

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
  `LogoutSuccessHandlerFunc`, `CorsConfigurationSourceFunc`, and for
  `AuthorizationManager` `CheckFunc` (Spring Security 6, whose
  functional method is `check`) or `AuthorizeFunc` (7, `authorize`);
  the model's `lambda:` entries say which. `Customizer<T>` is the named
  func type `security.Customizer[T]`; a method reference such as
  `AbstractHttpConfigurer::disable` is a func literal converted to it.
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

`rule.VariablePaths()` lists the paths the rule reads:
`#argument.property`, `returnObject.property`, and `@bean.property`
for a field or property of a bean (the pilot's
`hasRole(@roles.OWNER_ADMIN)` asks for `"@roles.OWNER_ADMIN"`). The
generator resolves each against the Java types at build time and emits
the accessor.

When the application has an `@ExceptionHandler` that catches
`Exception` (the pilot does), a denial raised by a proxy inside a
handler goes to that advice, not to Spring Security's filter: the web
pack must offer the `AuthorizationDeniedException` to the
application's exception handlers first, as Spring MVC does.
`Expression.BeanCalls()` lists the `@bean.method` calls for the
dispatcher. A denial panics with `AuthorizationDeniedException`.

**The generated module** needs `golang.org/x/crypto` (scrypt, Argon2,
MD4), `rt/jdbc` (JDBC authentication) and `rt/wiring` (the
auto-configuration condition) beside this package.

**The translator probe.** `TestProbeTranslatesAndBuilds` runs the real
translator over `testdata/probe` (the pilot's configuration member for
member, and a configuration, login endpoint and service that use the
common members), compiled against Spring Security 7.0, and builds the
Go against this pack. Members whose signatures carry servlet types
(filters, entry points, handlers, matchers written as classes or
lambdas) are not in the probe: no pack models
`HttpServletRequest` and `HttpServletResponse` yet.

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
