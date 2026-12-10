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
Docker (PostgreSQL for the database configurations), JDK 21 and
`gradle` (the model probe compiles against real Spring Security).

| Recorded from | Spring Security | Tomcat |
|---|---|---|
| Spring Boot 3.5.16 | 6.5.11 | 10.1 |
| Spring Boot 4.0.2 | 7.0.2 | 11.0 |
| Spring Boot 4.1.2 (the reitti pilot's) | 7.1.2 | 11.0 |
| Spring Boot 4.2.0 | 7.2.0 | 11.0 |

Every configuration is recorded on every line its request list allows
(the deprecated DSL is Spring Security 6 only, the reitti-shaped
configuration Boot 4 only), and so are the password encoders: no
fixture family rests on one line (DECISIONS.md S17). `RECORDED.txt` in
each `testdata/fixtures/boot-<line>/` says what was recorded and how
many exchanges; the replay logs how many it compared.

The configurations (`testdata/requests/<name>.txt` holds the requests,
`testdata/fixtures/boot-<line>/<name>.json` what Spring answered):

| Configuration | What it exercises |
|---|---|
| **pilot**, pilot-plain | spring-petclinic-rest's configuration exactly (below), with the SQL of each request |
| **form** | form login as the reitti pilot uses it: a custom login page, the saved request, CSRF in a cookie with the plain handler and its rotation at login, session fixation, default and custom success and failure handlers, an HTMX-aware entry point, logout with permitAll and deleteCookies, hasAnyRole, the `SameSite` of the session cookie, and the authentication events a listener receives |
| **text** | text as the JVM handles it (S16): `?` over UTF-16, regex elements and constraints on java.util.regex, decoding, ISO-8859-1 header values, the JDK's replacement of malformed UTF-8 in Basic credentials, case folding of user names, non-ASCII roles, masked CSRF tokens that unmask to chosen bytes |
| basic, basic-noerror | HTTP Basic; rules by pattern, method, role, authority, expression; malformed credentials; account states; pattern edge cases; the firewall |
| stateless, sessions | the session policies and what `Set-Cookie` each sends |
| csrf-session, csrf-cookie | CSRF in the session and in a cookie, both request handlers, ignored paths |
| no-entry-point, handlers | entry points and denied handlers, realm names, a token filter |
| chains, chains-default | several chains, shadowed chains, requests no chain matches |
| token | a JWT-shaped service: stateless, filters placed around the standard ones, the `AuthenticationManager` bean called from a login endpoint |
| anonymous, headers, cors, method, legacy, userdetails, default-user, extra, options | as named (the README of the first maker's pass describes each) |
| default | Boot's own chain (the generated login page): recorded, refused by name |
| adv-rules, adv-context, adv-chains, adv-basic, adv-sessions, adv-csrf-session, adv-csrf-cookie, adv-cors, adv-method, adv-method-advice, adv-logout, adv-headers, adv-jdbc | the independent reviewer's configurations (docs/reviews/rt-security), re-recorded by this recorder on every line (S19): C1, C2, O1, O2 and H1 are among them |
| adv-reitti | the reviewer's configuration in the shape of reitti's SecurityConfig (Boot 4 lines) |
| encoders | every encoder over the committed passwords, stored values and pairs, and Spring's verdict on hashes this pack made (`encoders/go-hashes.txt`) |

`TestModelProbeEveryMember` translates and builds a probe of every
member `packs/models/spring-security.yaml` lists, on Spring Security 6.5
and 7.1 (S21).

This is the maker's evidence. It is not acceptance: a reviewer adds
configurations and requests of their own and re-records.

## The Spring Security lines

`security.UseVersion(version)` selects the line once, at startup, from
the version of `spring-security-core` on the original application's
class path. Only the recorded lines are accepted, in any patch
release: **6.5**, **7.0**, **7.1**, **7.2**. Anything else is refused by
name.

What differs, each difference from the recordings:

| | 6.5 | 7.0 | 7.1 | 7.2 |
|---|---|---|---|---|
| A password login's authorities | the user's | plus `FACTOR_PASSWORD` | as 7.0 | as 7.0 |
| An empty or null password, or stored value (every encoder) | compared | never matches; `encode(null)` is null | as 7.0 | as 7.0 |
| `DelegatingPasswordEncoder.upgradeEncoding("{BCRYPT}...")` | NullPointerException | the encoder of `idForEncode` | as 7.0 | as 7.0 |
| A path with no CORS configuration | `Vary` headers added; a preflight is rejected 403 | left alone; a preflight is answered 200 | as 7.0 | as 7.0 |
| The request cache and `favicon.*` | not saved | saved (a session is created) | as 7.0 | as 7.0 |
| `InMemoryUserDetailsManager`'s not-found message | names the user | `user not found` | as 7.0 | as 7.0 |
| `authorizeRequests()`, `and()` | exist | removed | removed | removed |
| The Basic challenge | `Basic realm="Realm"` | the same | `Basic realm="Realm", charset="UTF-8"` | as 7.1 |
| The login page entry point | an absolute URL | context-relative (the container makes it absolute) | as 7.0 | as 7.0 |
| A chain with a Content-Security-Policy | | | | has `ContentSecurityPolicyNonceGeneratingFilter` before the header writer |

What the servlet container and Spring MVC add, outside this pack: Boot
4.2 leaves a redirect's `Location` relative and answers `OPTIONS` with
`QUERY` and `Accept-Query`; Tomcat 11 (Boot 4) makes the error
dispatch a GET and writes an expired cookie without `Max-Age`; Tomcat
10.1 writes `Max-Age=0; Expires=...`.

## The reitti pilot

reitti (Spring Boot 4.1.2, Spring Security 7.1.2) at its pinned
revision, `SecurityConfig` and its filters read member by member:

| What reitti uses | State |
|---|---|
| Spring Security 7.1 | implemented, recorded (S18) |
| `authorizeHttpRequests` with `requestMatchers(String...)`, `requestMatchers(HttpMethod, String...)`, `permitAll`, `hasRole`, `hasAnyRole`, `authenticated`, `anyRequest` | implemented; `HttpMethod` modelled (S22) |
| `addFilterBefore` / `addFilterAfter` placed by its own filter classes | implemented (adv-reitti's 19-filter chain matches Spring's) |
| a `Filter` bean that is also in the chain (`SetupFilter`) | the chain's part implemented; the servlet registration Boot adds is the web pack's (`form` records both) |
| `csrf` with `CookieCsrfTokenRepository.withHttpOnlyFalse()`, `CsrfTokenRequestAttributeHandler`, `ignoringRequestMatchers(lambda, PathPatternRequestMatcher.withDefaults().matcher(...))`, `CsrfTokenRepository.saveToken` from its `CsrfCookieFilter` | implemented, recorded |
| the token as form field `_csrf` and header `X-XSRF-TOKEN`, its rotation at login | implemented, recorded |
| `formLogin(loginPage("/login"), successHandler(...))` | implemented, recorded (S25) |
| session fixation at login, `server.servlet.session.cookie.same-site=lax` | fixation implemented; the cookie attribute is the web pack's (`sectest` reproduces it) |
| `exceptionHandling(authenticationEntryPoint(...))` (`HtmxAuthenticationEntryPoint`) | implemented |
| `logout(deleteCookies(...), permitAll(), logoutSuccessHandler(...))` | implemented, recorded |
| `LoginAttemptService`'s `@EventListener` on `AuthenticationFailureBadCredentialsEvent` and `AuthenticationSuccessEvent` | the events are published (S26); delivery to the listener is the generator's |
| `spring.security.filter.dispatcher-types=request,error,forward,include` | honoured as `FilterRegistration` (S20); applying it is the web pack's |
| `BCryptPasswordEncoder`, its `UserDetailsService`, `User` | implemented |
| `AbstractAuthenticationToken` and `UsernamePasswordAuthenticationToken` subclasses | extendable (`embed`) |
| `rememberMe(key, rememberMeServices)`, `TokenBasedRememberMeServices` subclassed (`SsoSafeTokenBasedRememberMeServices`), `setCookieCustomizer` | **refused** (not modelled) |
| `oauth2Login`, `oauth2Client`, `oidcLogout` (in a branch taken only when OIDC is configured) | **refused** (not modelled) |
| `HttpSessionSecurityContextRepository.SPRING_SECURITY_CONTEXT_KEY` | not modelled |
| the servlet API its filters use (`Filter`, `FilterChain`, `HttpServletRequest.getCookies()`, `HttpServletResponse.sendError(int)`, `Cookie`) | the web pack's model; not there yet |

**What that means for the pilot's three operations**
(corpus/pilot-operations.md). All three go through `SecurityConfig`,
which calls `rememberMe(...)` unconditionally and declares a
`TokenBasedRememberMeServices` bean, and whose method also names
`oauth2Login` and `oidcLogout`: the security configuration does not
translate while remember-me and OAuth2 login are refused, so all three
operations stay on Java until remember-me is implemented and the OIDC
branch is decided (a decision that the branch is dead when
`reitti.security.oidc.enabled=false`, for instance). The parts of the
three operations that are this pack's, once that is lifted, are
implemented and recorded: operations 1 and 2 (form login, CSRF in the
cookie, the form field and the header, `hasAnyRole` on
`/settings/**`), operation 3 (an unauthenticated `GET /api/v1/visits`
answered 401 by the application's entry point).

## The petclinic configuration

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
  `defaultsDisabled`, `disable`, `addHeaderWriter` with a
  `StaticHeadersWriter` or the application's `HeaderWriter`);
  `requestCache(c -> c.disable())`; `authenticationProvider`,
  `userDetailsService`, `authenticationManager`.
- **Form login** (S25): `formLogin` with `loginPage`,
  `loginProcessingUrl`, `usernameParameter`, `passwordParameter`,
  `defaultSuccessUrl` (and always), `successHandler`, `failureUrl`,
  `failureHandler`, `permitAll`; the saved request; the login-page entry
  point registered for browsers; at login the session-fixation
  protection (a new session id) and the CSRF token's rotation; the logout
  success URL it implies. `logout().permitAll()` and `deleteCookies(...)`.
- **Authentication events** (S26) to `ConfigurationArgs.EventPublisher`.
- **The environment** (S20): `spring.security.user.*` and
  `spring.security.filter.dispatcher-types` honoured; the rest refused.
- `PathPatternRequestMatcher.withDefaults().matcher(...)`,
  `CsrfTokenRepository` (`generateToken`, `saveToken`, `loadToken`, as an
  application filter calls them), `HttpMethod`'s constants.
- **Global authentication.** `AuthenticationManagerBuilder` in an
  `@Autowired` configuration method: `jdbcAuthentication()` with
  `dataSource`, `usersByUsernameQuery`, `authoritiesByUsernameQuery`,
  `groupAuthoritiesByUsername`, `rolePrefix`, `passwordEncoder`;
  `userDetailsService`; `authenticationProvider`. Once it is
  configured the bean lookups back off, as Spring's do.
  `JdbcUserDetailsManager` (the read side) over `rt/jdbc`.
- **Path matching.** Spring MVC's `PathPattern` (a port of its parser
  and elements, `/**` and `/{*x}` at the start or the end) and
  `AntPathMatcher`, with their regexes on java.util.regex (S16).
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

- Any Spring Security line but 6.5, 7.0, 7.1 and 7.2. Nothing is recorded
  for Spring Security 5 (Spring Boot 2): `WebSecurityConfigurerAdapter`,
  `antMatchers` and `mvcMatchers` do not exist here.
- `formLogin` without `loginPage` (the page Spring generates), and with
  it the chain Spring Boot makes when the application declares none.
- Session options other than the creation policy: `sessionFixation`,
  `invalidSessionUrl` (at startup); `maximumSessions`,
  `sessionAuthenticationStrategy` (not modelled: at translation).
- `jdbcAuthentication().withDefaultSchema()` and `.withUser(...)`,
  `inMemoryAuthentication()` and `ldapAuthentication()` on the global
  builder (not modelled).
- Cookies with a positive `Max-Age` (`CookieCsrfTokenRepository.setCookieMaxAge`,
  refused when it is called).
- The properties S20 lists: OAuth2, SAML and any other
  `spring.security.*` property, a filter order other than -100,
  `spring.mvc.pathmatch.matching-strategy=ant_path_matcher`,
  `spring.mvc.servlet.path`, URL session tracking.
- `cors()` with no `corsConfigurationSource` bean, unless the generator
  asserts that Spring MVC has no CORS configuration of its own.
- `RequestAuthorizationContext.getVariables()`; a Content-Security-Policy
  with the `{nonce}` placeholder (7.2); `PathPatternRequestMatcher.Builder.basePath`.
- In expressions: `hasPermission`, `hasIpAddress`, `request`, `#root`,
  `T(...)`, method calls on values, collection selection and
  projection, arithmetic, `matches`, a bean reference outside method
  security, a property of an application object or a `@bean.method()`
  call when the generated code supplies no reader or dispatcher.
  `@PreFilter` and `@PostFilter`.
- Not modelled at all, so a configuration that uses them does not
  convert: `rememberMe` and `TokenBasedRememberMeServices`, `oauth2Login`,
  `oauth2Client`, `oidcLogout`, `oauth2ResourceServer`, `saml2`,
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
- **The saved request** is saved, used for the redirect after a form
  login and removed as Spring does, but a request that matches it is not
  re-played with the saved headers and parameters
  (`SavedRequestAwareWrapper`): a POST saved before a login is not
  replayed as one.
- **Error bodies** negotiated from `Accept` (Whitelabel HTML) are the
  web pack's; such exchanges are marked `@ webbody`.
- **Unicode versions** (S16): the firewall's notion of an assigned
  character is JDK 21's; a JDK 25 application would accept characters
  Unicode 16 added, which are refused here.
- **Spring Framework 7.1's `MaxAttemptsCharSequence`** is not
  reproduced (S16).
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
# every line (3.5.16, 4.0.2, 4.1.2, 4.2.0), detached:
cv -d -label security-record security-record
# one line, or one configuration (RECORDED.txt is left alone):
GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 4.1.2
GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 3.5.16 -profiles basic,encoders
```

It needs JDK 21, the `gradle` CLI and Docker, builds under
`$(scratch-root)/jago-security-rec`, and takes a few minutes per Boot
line. Re-recording changes only `encoders.jsonl` (random salts).
`testdata/recorder/src/adv` is the reviewer's application (`adv-*`
profiles). The encoder inputs are `testdata/encoders/`: passwords,
stored values, pairs, and `go-hashes.txt`, which
`testdata/recorder/gohashes` writes from this pack's encoders (re-record
the encoders after regenerating it). `firewall_defined.go` is written
by `testdata/recorder/unicode/Defined.java` (its header has the
command).

To add a case: add requests to a list in `testdata/requests/` (the
format is in `sectest/fixture.go`), or a configuration class with a
`@Profile` and a list of the same name, re-record, and build the same
configuration in `configs_test.go` in the shape the translator emits.
`TestEveryFixtureIsReplayed` fails for a fixture nobody replays.

## For the generator

**Startup wiring.**

0. Call `security.UseVersion(v)` first, with the version of
   `spring-security-core` found among the application's jars (7.1.2
   for reitti, 7.0.2 for petclinic). An error is a refusal to start:
   the line was not recorded.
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
   before dispatch for the dispatcher types of
   `configuration.FilterRegistration()` (Boot's default is all five;
   `spring.security.filter.dispatcher-types` narrows them), at order
   -100. A translated `Filter` bean is also a servlet filter of its own,
   after the proxy, as Boot registers it (REQUEST only unless it is a
   `OncePerRequestFilter`, which guards itself by request attribute).
5. Give `ConfigurationArgs.EventPublisher` the application's event
   publisher, so the authentication events reach `@EventListener`
   methods (S26), and `ConfigurationArgs.Env` the environment
   (`ConfigurationFromBeans` does both from `$env`).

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
  session policies create and read them; the session cookie with the
  context path, `Secure` for a secure request, and
  `server.servlet.session.cookie.*` (reitti sets `same-site=lax`);
- give header values as Tomcat does, their bytes as ISO-8859-1 (one
  char per byte), not as UTF-8: the firewall refuses what that makes
  of a UTF-8 `Ā` (U+0080 is a control character);
- implement `security.CookieAdder` (`response.addCookie`), rendering as
  Tomcat 10.1 or 11 does and giving a cookie named like the session
  cookie its `SameSite`;
- make the error dispatch a GET under Tomcat 11 (Boot 4);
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

**The model probe.** `TestModelProbeEveryMember` (S21) probes every
member of the model on 6.5 and 7.1; 23 probes are blocked only on the
servlet API types no pack models yet (`HttpServletRequest`,
`HttpServletResponse`, `Filter`, `FilterChain`, `ServletRequest`,
`ServletResponse`): members that take them cannot be used by a
translated application until the web pack models those types.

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
- The properties are checked by `NewConfiguration` itself (S20).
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
