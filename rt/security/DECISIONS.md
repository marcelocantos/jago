# rt/security: judgement calls

Made by the maker of the pack on 10 December 2026, without asking
anyone, as the task required. Each can be reversed; the cost is stated.

## S1. The servlet seam is declared here, as interfaces

**Question.** The security filters work on the servlet request,
response and session. Those are the web pack's types, and when this
pack was written `rt/web` had no servlet objects and no filter hook.

**Choice.** `servlet.go` declares the part of the servlet API the pack
calls as Go interfaces with Java's method names. `sectest.Container`
implements them over `net/http` for the tests. The web pack is expected
to make its own types these (or these aliases of its own).

**Alternatives.** A shared `rt/servlet` package (the right home, but
outside what this maker owns, and a claim on another maker's design).
Waiting for `rt/web` (nothing could have been replayed).

**Why.** The response has to be an interface whoever owns it: Spring's
filters wrap it, and so do these.

**Reversal cost.** Low: one file of declarations to replace by aliases,
if the method names agree; a rename if they do not.

## S2. A test servlet container in this pack

**Question.** Replaying a denied request needs Tomcat's `sendError`
and Boot's error dispatch to `/error`, sessions and the commit rules.

**Choice.** `sectest.Container` reproduces them, as far as the recorded
exchanges need, and emulates three things Tomcat does before any filter
runs (its `TRACE` refusal, a fragment in the request target, non-UTF-8
escapes). It is test support, not part of a generated module.

**Risk.** It is this maker's reading of Tomcat and Boot, checked only
through the same fixtures. The web pack's real container must pass the
same replay; `README.md` states what it must do.

**Reversal cost.** None for the pack; the replay moves onto `rt/web`
when it has a container.

## S3. BCrypt is ported from Spring's source, not taken from x/crypto

**Question.** Hashes must be byte-compatible in both directions.

**Choice.** A port of `org.springframework.security.crypto.bcrypt.BCrypt`
(itself jBCrypt), with Blowfish's tables generated from that source.

**Why.** Spring's has behaviour `x/crypto/bcrypt` does not: the `$2a`
safety tweak, the `$2x` sign-extension bug, the bare `$2`, its own
salt validation and messages, and it rejects passwords over 72 bytes
when encoding but not when checking. 110 fixed-salt hashes and the
malformed-input results match.

**Reversal cost.** Low.

## S4. golang.org/x/crypto is a new dependency

**Question.** scrypt, Argon2 and MD4 are not in the standard library.

**Choice.** `golang.org/x/crypto v0.42.0`, the newest version that
leaves `golang.org/x/text` where the module already had it.

**Alternatives.** Refuse those encoders by name. They are what
`DelegatingPasswordEncoder` registers, so a stored `{scrypt}` or
`{argon2}` hash would have made a login fail to convert.

**Reversal cost.** Low: three encoders become refusals.

## S5. The Spring Security line is process-wide, and only recorded lines exist

*7.1 was added (S18); the lines are 6.5, 7.0, 7.1 and 7.2.*

**Question.** Behaviour differs between 6.5, 7.0 and 7.2, in classes
the application constructs itself (`DaoAuthenticationProvider`,
`BasicAuthenticationEntryPoint`, `InMemoryUserDetailsManager`).

**Choice.** `security.UseVersion` selects the line once for the
process, from the `spring-security-core` version on the application's
class path. The lines are 6.5, 7.0 and 7.2; any patch release of a
recorded line is accepted, anything else refused.

**Why.** The line is a property of the library the application was
compiled against; a per-configuration setting could not reach objects
built with `new`.

**Risk.** A patch release may change behaviour. The recordings are of
6.5.11, 7.0.2 and 7.2.0; the Boot version is a parameter of the
recorder, so another patch is a re-recording away.

**Reversal cost.** Low.

## S6. Spring Boot 2.7 is not recorded

**Question.** Corpus services include Boot 2 (Spring Security 5.7:
`WebSecurityConfigurerAdapter`, `antMatchers`, the session-based
context repository, non-deferred CSRF tokens).

**Choice.** Still not done. The recorder's build takes the Boot
version as a property and picks its sources by major version
(`src/boot2/java` would hold the `javax` configurations), so recording
is a matter of writing those configurations. Generation 5 is refused.

**Consequence.** A Boot 2 service with Spring Security stays on Java.
This is the largest gap of the pack against the corpus.

**Reversal cost.** A second set of configuration classes, and the
generation-5 differences in the filters.

## S7. Form login is refused, and so is Boot's default chain

*Superseded by S25 for form login with a login page of the
application's; the generated page and Boot's default chain stay refused.*

**Question.** `formLogin` brings the login page generator, the saved
request replay, redirects and session-based authentication.

**Choice.** Refused by name. Boot's chain for an application that
declares none uses it, so that chain is refused too; its nine recorded
exchanges stay as the record.

**Why.** REST services declare their own chain. An honest refusal costs
those that do not one risk-free decision (keep on Java).

**Reversal cost.** Medium: the form-login filter family.

## S8. No rt/jwt

**Question.** Token services call jjwt or java-jwt from their filter.

**Choice.** Not built in this pass. The README says so plainly.

**Reversal cost.** A pack of its own, held to fixtures from the real
library.

## S9. Interfaces, with a function adapter for lambdas

**Question.** `AccessDeniedHandler`, `AuthenticationEntryPoint`,
`RequestMatcher` and others are functional interfaces that applications
implement both with classes and with lambdas. The encoding makes a
functional interface a Go func type.

**Choice.** They are Go interfaces here, each with an `XxxFunc` adapter
for a lambda. `Customizer<T>`, which is only ever a lambda, is a plain
`func(T)`.

**Why.** A class instance must be passable as the interface without the
translator knowing which method to take a method value of.

**Risk.** The translator must wrap lambdas for these types. If its
convention turns out to be the opposite, the adapters go the other way.

**Reversal cost.** Low.

## S10. Recordings are normalised when recorded

**Question.** Session ids, CSRF tokens and timestamps change every run.

**Choice.** The driver replaces them by a description of their shape
(`<session-id>`, `<uuid>`, `<masked-token:96>`, `<timestamp>`) with
`sectest.Normalize`, which the replay applies to the Go side too.

**Alternative.** Record raw and normalise when comparing: more honest
to the letter, but every re-recording would rewrite every fixture and
hide real changes.

**Evidence.** Re-recording Boot 3.5 leaves every HTTP fixture unchanged.

**Reversal cost.** Low.

## S11. Expressions get their variables from generated code

**Question.** `#doc.owner` and `principal.id` read properties of
application objects, which Spring resolves by reflection.

**Choice.** The compiled expression lists the paths it needs; the
generated proxy supplies each value through a function it emits from
the Java types. A property or `@bean` call with no supplied reader or
dispatcher is refused when the expression is compiled.

**Reversal cost.** Low.

## S12. Some error bodies are compared without the body

**Question.** Boot's error controller picks HTML, JSON or nothing from
the `Accept` header. That is the web pack's behaviour, and reproducing
it in the test container would test the test container.

**Choice.** Four requests carry `@ webbody` in the list: the replay
compares their status and the other headers only, and says how many.

**Reversal cost.** None: the marks go when the replay runs on `rt/web`.

## S13. JDBC authentication imports rt/jdbc; its PostgreSQL comes from the JDBC pack's harness

**Question.** The pilot authenticates with `jdbcAuthentication()`, and
the SQL it sends is observable.

**Choice.** `JdbcUserDetailsManager` runs its queries through
`jdbc.Template`, so the connection, the bind and the wire behaviour
are the JDBC pack's, whatever that pack is held to. The recorder and
the replay start PostgreSQL through `rt/jdbc/jdbctest/harness` and
read its statement log with that harness's transcript, so the SQL is
captured the same way for both packs. The harness gained `ExtraLabels`
(an additive change in another maker's package) so these containers
carry `jago-security` beside its own label.

**Consequence.** Every generated service that uses this pack links
`rt/jdbc`.

**Reversal cost.** Low: an interface in this pack for the two queries.

## S14. The pilot's catch-all advice is part of the recorded configuration

**Question.** The pilot has `@ExceptionHandler(Exception.class)`. Does
a denial by method security reach Spring Security's 403?

**Finding (measured).** No: under the pilot's advice the response is a
500 problem document titled `AuthorizationDeniedException`.
`pilot-plain` records the same configuration without the advice: 403.

**Choice.** Both are recorded. The advice's body is the application's
and the web pack's; this pack owns the exception that is thrown and
where it is thrown from.

## S15. One auto-configuration condition is modelled, one is not

**Choice.** `DefaultWebSecurityCondition` stays (Boot 3's name);
`MissingAlternativeOrUserPropertiesConfigured` is removed from the
model and the pack: it depends on class-path facts and no recording
could be put behind it. It becomes an open decision point.

---

The entries below were made by the second maker (Claude Opus 5.5) on
10 December 2026, taking the pack over after the independent review
(docs/reviews/rt-security-review.md) rejected it. Same rules: each can
be reversed; the cost is stated.

## S16. Text is handled as the JVM handles it (the class of C1)

**Question.** C1 was one instance of a class: the pack measured,
sliced, compared and folded text in Go's terms (UTF-8 bytes, runes,
Unicode folding) where Spring works in UTF-16 code units, the JDK's
decoders and java.util.regex. Which sites are in the class, and what
does each do now?

**Choice.** Every site was audited against Spring's source; where the
semantics differ the pack now uses Java's. The sites and their state:

| Site | Spring | Now | Pinned by |
|---|---|---|---|
| `PathPattern` parsing and every element | `InternalPathPatternParser`, char[] | a port, element for element; `?` is one UTF-16 unit; `/**` and `/{*x}` at the start are now parsed as Spring parses them | text.txt, adv-rules.txt |
| regex path elements, capture constraints | `java.util.regex` with DOTALL, built by `Pattern.quote` | rt/java's java.util.regex engine, the same string built the same way (a constraint Go's RE2 could not express is no longer refused); a capture group in a constraint throws as Spring does | text.txt (`.` on an emoji, `(?i)` and the Kelvin sign, `\w` on é and ٣, NEL under DOTALL, a lookahead) |
| Ant patterns (`AntPathMatcher`) | `AntPathStringMatcher`, java.util.regex | the same construction on rt/java's engine | the 6.5 legacy and CORS fixtures |
| path segment decoding | `StringUtils.uriDecode`, UTF-8 | the JDK's decoder ported (`decodeUTF8`: each malformed sequence its own U+FFFD) | text.txt (malformed escapes are Tomcat's 400) |
| header values | ISO-8859-1 to Tomcat | `sectest.Container` decodes them so; **rt/web must too** | text.txt (U+0080 and NEL from raw bytes are refused 400 by the firewall) |
| the firewall's `\p{IsAssigned}` | `Character.isDefined` of the running JDK | a table generated from JDK 21 (`firewall_defined.go`); Go's tables are Unicode 17, the JDK's 15 (21) and 16 (25), so Go would admit characters the JVM refuses | the generator is committed; a JDK 25 application is refused a character Unicode 16 added that its JVM would accept (over-denial, stated) |
| Basic credentials | `header.trim()`, `startsWithIgnoreCase`, `substring(6)`, `new String(bytes, UTF_8)` | `java.StringTrim`, Java's case-insensitive comparison over UTF-16, `java.StringSubstringFrom`, `decodeUTF8` | text.txt: 19 Basic cases (Latin-1 bytes, every malformed-sequence shape of the JDK decoder, CESU surrogates, NUL, `BASIC`, NBSP after the scheme, a non-ASCII scheme) |
| password bytes | BCrypt and PBKDF2: `getBytes(UTF_8)` (an unpaired surrogate is `?`); digest, scrypt, LDAP: Spring's `Utf8.encode` (it throws "Encoding failed"); Argon2: Bouncy Castle's `toUTF8ByteArray` (pairs a high surrogate with the next char unchecked; a low one first throws) | three functions, one per behaviour (`utf8GetBytes`, `springUtf8Encode`, `bouncyCastleUTF8`) | encoders.jsonl on four lines (a lone high and low surrogate, NUL, BCrypt's 72 bytes in two-byte characters, combining sequences, and Go-made hashes verified by Spring) |
| CSRF token comparison and unmasking | `Utf8.encode` both sides; `Utf8.decode` of the unmasked bytes reports malformed input | the same; an unmasked token that is not UTF-8 is a 500 as on Spring, not a 403 | text.txt (a masked token built to unmask to chosen bytes) |
| cookie values | Tomcat keeps non-ASCII bytes | kept | text.txt |
| CORS origins | `hasText`, `equalsIgnoreCase`, the `OriginPattern` regex | Java's, on rt/java's engine | adv-cors.txt, cors.txt |
| user names | `toLowerCase()` (in-memory manager) | rt/java's `StringToLowerCase` (unchanged) | text.txt (`JÜRGEN`, `STRAßE`, `STRASSE`) |
| roles | compared as strings | unchanged | text.txt (ROLE_ÉDITEUR, ROLE_éditeur) |
| SpEL keywords, media types, schemes | ASCII or `Locale.ROOT` folding of ASCII text | unchanged (keywords), media types now through Java's `toLowerCase` | — |

**Residue.** The engine is rt/java's: a defect there is a defect here.
rt/java's own `new String(bytes, UTF_8)` uses Go's run-collapsing
replacement (reported to the orchestrator); this pack does not call it.
Spring's bound on regex work (`MaxAttemptsCharSequence`) is not
reproduced; the shapes that could reach it are refused (S28, which
corrects where the bound applies).

**Reversal cost.** Low per site.

## S17. Every fixture family on every line (the class of C2)

**Question.** C2 came through a fixture family recorded on one line:
the encoders, from 6.5 only. Which families were recorded once?

**Choice.** The driver now records the encoders with every Boot line;
`make security-record` records all four lines; every configuration
(the maker's, the reviewer's and the new ones) is recorded on each line
its request list allows; the encoder replay runs per line under that
line's `UseVersion`. The families: HTTP exchanges and chains (all
lines), JDBC SQL (pilot, pilot-plain, adv-jdbc: all lines), method
security (method, adv-method, adv-method-advice: all lines), encoders
(all lines), form login and events (form: all lines; adv-reitti: Boot 4
only, as the reviewer wrote it).

**Finding.** Spring Security 7 changed more than empty passwords:
`matches(null, null)` is false (6.5: true), `encode(null)` is null,
and `DelegatingPasswordEncoder.upgradeEncoding` of `{BCRYPT}...` asks
the encoder of `idForEncode` (6.5: a NullPointerException).

## S18. Spring Security 7.1 is a line of its own

**Choice.** `UseVersion` accepts 7.1. Its behaviour is that of 7.0 but
for the Basic challenge, which carries `charset="UTF-8"` as 7.2's does;
redirects stay absolute (Tomcat 11 under Boot 4.1 makes them so) and
there is no CSP nonce filter. Recorded with this pack's recorder on
Boot 4.1.2.

## S19. The reviewer's configurations are a second application in the recorder

**Choice.** `testdata/recorder/src/adv` holds the reviewer's Java
(`adv.AdvApp`, its controllers and the configuration classes) as it was
written, under a provenance header; the driver boots `adv.AdvApp` for
the `adv-*` profiles. The request lists are copied into
`testdata/requests` (two gained an `@ webbody` mark, so their ids moved);
the answers are this recorder's, on every line. `AdvEncoders.java` was
not copied: its passwords, pairs and the Go-made hashes it verified are
inputs of `Encoders.java` now.

## S20. The environment is checked when the configuration is built

**Choice.** `ConfigurationFromBeans` passes the environment to
`NewConfiguration`, which refuses by name every `spring.security.*`
property it does not implement (OAuth2, SAML, any other), a filter order
other than -100, `spring.mvc.pathmatch.matching-strategy` other than
`path_pattern_parser`, a `spring.mvc.servlet.path`, and URL session
tracking. `spring.security.filter.dispatcher-types` is honoured: it is
parsed as Boot binds it and exposed as `Configuration.FilterRegistration()`
for the web pack, which runs the proxy for those dispatcher types only
(Boot's default is all five, not three as the README said).

**Reversal cost.** Low.

## S21. The model is probed member by member

**Choice.** `TestModelProbeEveryMember` generates, from the class files
(javap), a Java method that uses each member the model lists (each
overload of a bare name, each lambda entry, each constant; a protected
method through a subclass, an abstract class's constructor through a
subclass implementing its abstract methods), compiles it against real
Spring on 6.5 and 7.1, translates it with the real translator and
builds the Go. A probe whose only diagnostic names a type another pack
must model (the servlet API) is counted as blocked, not failed; a model
entry that names a member of no line fails.

**Found and fixed by it.** `HttpSecurity.and()` (no such member),
`RequestRejectedException(String, Throwable)` (no such constructor),
the erasures `SecurityBuilder`, `HttpSecurityBuilder` and
`AbstractDaoAuthenticationConfigurer` (and(), disable(),
passwordEncoder() could not be used), `AbstractAuthenticationToken`
and `OncePerRequestFilter` not extendable, the two header enums, the
gensalt templates, the setter that returned nothing.

## S22. HttpMethod is modelled here, as its name

**Question.** `requestMatchers(HttpMethod.GET, ...)` did not translate:
no pack models `org.springframework.http.HttpMethod`.

**Choice.** It is in this pack's model as a string (the constants are
their names), since this pack only ever reads a method's name. If rt/web
models it, the entry moves there; `packs.LoadModel` refuses a type two
packs model, so the conflict cannot pass unnoticed.

## S23. The template language has no escape for `$`

**Finding.** `"security.BCryptGensalt(\"$2a\", $0)"` reads `$2` as an
argument; internal/translate/README.md documents no escape.
**Choice.** The prefix lives in Go (`BCryptGensaltRounds`,
`BCryptGensaltDefault`). Reported to the orchestrator.

## S24. Some refusals moved from startup to translation

**Choice.** `maximumSessions`, `sessionAuthenticationStrategy`,
`requestCache().requestCache(...)`, `jdbcAuthentication().withUser` and
`withDefaultSchema` are no longer in the model: their signatures carry
types no pack models, so the model entries (which refused at startup)
could not be translated at all. They are now unmodelled members, which
the translator reports by name. `CookieCsrfTokenRepository.setCookieMaxAge`
with a positive value is refused when it is called (the bean's
configuration), not when the first token is saved.

## S25. Form login is implemented; the generated login page is not

**Choice.** `formLogin()` with `loginPage(...)`: the processing filter,
the parameter names, `defaultSuccessUrl` (with and without always), the
saved request, `failureUrl`, the application's success and failure
handlers, `permitAll()`, the login-page entry point (absolute under 6.5,
context-relative under 7, the container making it absolute or not), the
session-fixation and CSRF strategies at login, and the logout success
URL it implies. Recorded (`form`, `adv-reitti`). Without `loginPage`
Spring generates an HTML page; that is refused by name, and with it
Boot's own default chain.

## S26. Authentication events

**Choice.** `ConfigurationArgs.EventPublisher` receives what Boot's
`DefaultAuthenticationEventPublisher` and the filters publish:
`AuthenticationSuccessEvent` and the failure event of the exception's
exact class from the managers Spring builds (not from one the
application constructs), `SessionFixationProtectionEvent`,
`InteractiveAuthenticationSuccessEvent`, `LogoutSuccessEvent`, in
Spring's order. Recorded through a listener in the recorder (`form`).
The generated wiring delivers them to the application's
`@EventListener` methods by type.

## S27. Cookies go through the container

**Finding.** Spring writes the CSRF cookie, and logout's
`deleteCookies`, with `response.addCookie`; Tomcat 10.1 renders an
expired cookie `Max-Age=0; Expires=...` and Tomcat 11 `Expires=...`
alone, and gives a cookie named like the session cookie the session
cookie's `SameSite`.

**Choice.** `CookieAdder` in the servlet seam: the container renders
the cookie. Without it the pack renders Tomcat's format for the line.

---

The entries below were made by the third maker (Claude Opus 5.5) on
11 December 2026, after the second review
(docs/reviews/rt-security-review-round2.md) rejected the pack. Same
rules.

## S28. Spring's bound on path-regex work is refused where it could be reached

**Finding (sourced from the jars, by javap and by listing classes).**
S16 placed the bound in Spring Framework 7.1. It is wider:
`AntPathMatcher` matches each segment's regex over a
`MaxAttemptsCharSequence` from 6.2.19 and 7.0.8 (6.2.10 to 6.2.18 and
7.0.3 to 7.0.7 lack it), and from 7.1.0 so do PathPattern's
`RegexPathElement` and `CaptureVariablePathElement` (7.0.10 and 6.2.19
lack it there). The sequence counts `charAt` calls and throws
`IllegalStateException` at the 1,000,000th; the request fails. Of the
recorded lines, Boot 3.5.16 (Framework 6.2.19) and 4.1.2 (7.0.10) bound
Ant matching, and 4.2.0 (7.1.0) both; 4.0.2 (7.0.3) neither.

**Question.** Implement the bound, or refuse what could reach it?

**Choice.** Refuse, by name, when the pattern is built. rt/java's regex
engine backtracks differently from java.util.regex, so it cannot make
the same `charAt` calls, and an approximate budget would deny where
Spring admits or admit where Spring fails. A pattern segment is
accepted only when its regex cannot reach the bound on a segment the
container admits (`server.max-http-request-header-size`, 8 KB by
default): literal text, `?`, constraints made of single-character
atoms with `*`, `+` or `{n}` (n ≤ 16), at most one run that can fail (a
trailing `*` or `{name}` never fails), and at most `1,000,000 / (2·n)
− 3` elements. Everything else (two runs that can fail, groups,
alternation, flags, properties, repetition ranges, lazy or possessive
quantifiers) is refused where the Framework has the bound:
`AntPathRequestMatcher`, `UrlBasedCorsConfigurationSource.registerCorsConfiguration`
(the CORS filter matches mappings with `AntPathMatcher`), and PathPattern
request matchers. `security.UseFrameworkVersion` takes the version of
spring-core; until it is called, both matchers are taken to have the
bound.

**Evidence.** The cost bound is a reading of java.util.regex's
backtracking; `pathdiff_test.go` measures it, counting Spring's own
`charAt` calls on the longest admitted segments for the accepted shapes.

**Consequence.** The recorded `text` configuration (a `(?i)` constraint
and a look-ahead) is refused on Boot 4.2; its exchanges still replay
with the bound check off, as regex semantics only.

**Reversal cost.** Low per shape: widening the accepted set needs the
measurement extended to it.

## S29. The filter registration and the authentication events are refused unless the wiring honours them

**Finding (sourced, round 2).** The generated service installs
`webjava.Hook(proxy)` for every dispatch and gives the security
configuration no event publisher, so a narrower
`spring.security.filter.dispatcher-types` and the application's
listeners for authentication events were accepted here and lost at
that boundary.

**Choice.** `NewConfiguration` refuses, by name, a dispatcher set other
than Boot's default (all five) unless `ConfigurationArgs.FilterRegistrationApplied`
says the hook runs the proxy only for `FilterRegistration().DispatcherTypes`,
and refuses the listeners named in `ConfigurationArgs.AuthenticationEventListeners`
when there is no `EventPublisher`. At translation, a listener is already
refused: the event types are not modelled and `@EventListener` is a
generator blocker (`TestRefusedAtTranslation`). The test container
applies the registration and records the events, so the pack's own
replays set both.

**Consequence.** reitti, which sets `request,error,forward,include`,
is refused at startup until the generator and rt/web apply the
registration.

**Reversal cost.** None in this pack: the generator sets the flag and
the publisher once it can honour them.

## S30. Completeness is checked from the real classes, not from the model

**Finding (round 2).** Eight form-login members the README claimed were
not in the model; the all-member probe iterated over declared entries,
so it could not see them.

**Choice.** For each configurer and DSL type the pack claims, every
public member of the real class on each line (javap, own and
inherited, one per name and parameters, the most specific result) is
probed with the real translator. It translates and builds, or
`testdata/members/refused.tsv` lists it with the outcome measured on
exactly those lines; the test rewrites the table only on request
(`JAGO_SECURITY_WRITE_REFUSALS=1`) and otherwise fails on any change.
The probe runs on all four lines, not two.

**Consequence.** The table is long (324 members: object post-processors,
`init`/`configure`, the features refused by name, members over the
servlet API). It is the statement of what the pack refuses at
translation, kept true mechanically.

## S31. HTTP comparisons move to the shipping container where they can

**Choice.** Configurations whose controller is the reviewer's
application are replayed through rt/web (`webjava.HookRegistered`
with the security filter's registration) and no longer on
`sectest.Container`; the translator's output for the two form chains is
replayed there too. The rest stay on the test container, for the
reasons README.md tabulates (properties rt/web refuses; a controller
written against the test container). `adv-logout` gained the review's
eight requests on its logout destinations; its earlier exchanges
re-recorded unchanged.

**Risk.** The rt/web replay builds against the working rt/web, which
another session is changing: its result follows that package's state.
Differences it tolerates are named by what rt/web's owner is fixing; at
this commit none occurred.

## S32. Which chains get a CorsFilter is taken from the application, and every chain is held to the application's filters

**What was wrong (third review, finding 1).** The pack applied `cors()`
to every `HttpSecurity` whenever the CORS source bean was an
`UrlBasedCorsConfigurationSource`, on the strength of a comment that
said Spring Security does the same. It does not. On Spring Framework 7
the extra `CorsFilter` answered a preflight request for a path with no
CORS configuration with 200 and ended the chain, so an unauthenticated
`OPTIONS` to a protected path got 200 where Spring answers 401: an
authorization bypass on Boot 4.0, 4.1 and 4.2.

**What Spring does (sourced from the bytecode of spring-security-config
6.5.11, 7.0.2, 7.1.2 and 7.2.0; measured by the corsorder recordings).**
`HttpSecurityConfiguration.applyCorsIfAvailable` calls
`http.cors(withDefaults())` when
`getBeanNamesForType(UrlBasedCorsConfigurationSource.class)` is not
empty at the moment the prototype `HttpSecurity` is created. A bean
declared as `UrlBasedCorsConfigurationSource` is found from the start.
A bean declared as a supertype (the usual `@Bean CorsConfigurationSource`)
is found only once it has been instantiated. So the chains that get
the filter are those whose `HttpSecurity` is created after the bean's
first instantiation, and that order is the creation order of every
singleton of the application, not only of the chains. Recorded on all
four lines (`co-*`, 19 configurations, 14 exchanges each):

| Configuration | A | B | C |
|---|---|---|---|
| declared as the interface; no chain calls `cors()` | no | no | no |
| chain A calls `cors()` | yes | yes | yes |
| chain B calls it (source bean method after the chains) | no | yes | yes |
| chain B calls it, **source bean method before the chains** | yes | yes | yes |
| the same on a class with `@EnableWebSecurity`, source before or after | no | yes | yes |
| chain C calls it | no | no | yes |
| chain methods declared C, B, A with `@Order` 3, 2, 1; B calls it | yes | yes | no |
| B calls it, C calls `cors(disable)` | no | yes | no |
| B gives `cors()` a source of its own | no | yes | no |
| B gives `cors()` the bean by calling its `@Bean` method | no | yes | yes |
| another bean, declared first, injects the source | yes | yes | yes |
| chain A's method takes `HttpSecurity`, then the source | no | yes | yes |
| chain A's method takes the source, then `HttpSecurity` | yes | yes | yes |
| declared `UrlBasedCorsConfigurationSource`; none, or B, calls `cors()` | yes | yes | yes |
| declared `UrlBasedCorsConfigurationSource`; A calls `cors(disable)` | no | yes | yes |

Chains are built in the order their bean methods are declared, whatever
`@Order` says; a bean method declared before them is instantiated
before them, unless the class carries `@EnableWebSecurity`; a parameter
is resolved before the next one. None of this is something the pack
can compute from the configuration it is shown: a `Filter` bean, a
`BeanPostProcessor` or any eagerly created bean that reaches the source
moves it.

**Choice.** The pack does not compute the order. Three things replace
the old rule.

1. `HttpSecurity()` applies `cors()` for certain only when a bean is
   declared as `UrlBasedCorsConfigurationSource`
   (`ConfigurationArgs.UrlBasedCorsConfigurationSourceDeclared`). When
   the source bean's instance is one and no bean is declared so, the
   chain's `CorsFilter` is *undecided*: the chain is built with it in
   Spring's position and gives out no filters until it is settled. The
   application's own `cors(...)` or `cors(disable)` settles it.
2. `NewFilterChainProxy` takes `FilterChainProxyArgs.SpringChains`, the
   chains of the real application's `FilterChainProxy` as the witness
   recorded them (`security_chains`), and keeps or drops each undecided
   filter by them. This is the design's own rule: real Spring is the
   build-time witness.
3. With them it holds **every** chain to exactly the filters Spring
   gave it, and refuses the proxy by name on any difference. This is
   the general defence. The pack derives a chain's filters from the
   configuration it is shown; what it is not shown changes them in the
   real application, and CORS is one instance: on Spring Security 7.1
   and 7.2 a `PreFlightRequestHandler` bean adds a
   `PreFlightRequestFilter` (recorded: `co-name-iface`, `co-name-url`),
   and a bean declared as an unrelated type whose instance is an
   `UrlBasedCorsConfigurationSource` is found by the lookup once
   instantiated. Neither is visible in the bean definitions the pack
   is given; both are refused by the comparison.

`SpringChains` is required. A caller with no real application to
compare with (a test building chains by hand) sets
`FilterChainProxyArgs.Unwitnessed`, and an undecided chain is still
refused. Generated wiring never sets it. A cost, accepted: the
harnesses of the earlier reviews (docs/reviews/rt-security*) build
their proxies by hand without either, so on this tree they are refused
at startup until whoever reruns them passes the chains their own
recordings hold (each recording has a `.chains.txt`) or marks the
proxy unwitnessed. Their configurations, request lists and recordings
are untouched by that.

**The bean's name.** `CorsConfigurer` takes its source from the bean
named `corsFilter`, then the bean named `corsConfigurationSource`, then
Spring MVC. The model's bean entry passed the bean found by type,
whatever its name, so an application whose only source bean is named
otherwise would have had its configuration used where Spring ignores
it. `NewConfigurationFromContext` now does the lookups in the wiring
container itself: the source by name, the declared type from the bean
definitions, and a bean named `corsFilter`, which makes `cors()`
without a source of its own a refusal by name
(`ConfigurationArgs.CorsFilterBean`).

**Not implemented, refused by name.** A CORS source bean not named
`corsConfigurationSource` in an application where Spring applies
`cors()` by itself: Spring then uses Spring MVC's CORS configuration
(a `CorsFilter` on Security 6.5 and 7.0, a `PreFlightRequestFilter` on
7.1 and 7.2). `co-name-url` is refused when its chains are built
("cors() without a corsConfigurationSource bean"), `co-name-iface` by
the comparison with the application's chains.

**What the generator must do.** Pass the witness's `security_chains`
as `SpringChains` (the pack's README, "For the generator", step 3).
Until it does, a generated service with Spring Security refuses to
start, naming `SpringChains`.

**Evidence and its limits.** Spring's side: 19 configurations recorded
on Boot 3.5.16, 4.0.2, 4.1.2 and 4.2.0, each with the filters of every
chain and the matcher of each (`.matchers.txt`, new: the order chains
are built in is not the order the proxy holds them in). They were
recorded by a partial run of the driver (`-profiles`), which does not
rewrite `RECORDED.txt`; each fixture names the Boot release and library
versions it was recorded from. Go's side:
`TestChainFilters` builds each and holds its chains to Spring's;
`TestReplayOnWeb` replays 17 of them through rt/web, 14 exchanges per
line, and expects the named refusal of the other two. The ignoring
chains' position in Spring's proxy (first, without filters) is sourced
from `WebSecurity.performBuild` on 6.5.11 and 7.2.0, not recorded
through the witness. On Boot 3.5 one difference remains and is rt/web's:
a preflight request that the chain denies with `sendError` is rejected
by Spring MVC on the error dispatch (403, "Invalid CORS request"),
where rt/web answers the chain's 401; both deny; the replay names it
and counts it (two exchanges per configuration with a chain that has
no `CorsFilter`).

**Who made this.** Started by a Claude Opus 5.5 delegate (the
undecided-filter idea and thirteen recorder configurations, unrecorded),
cancelled after eleven minutes on the owner's instruction, and
finished by the orchestrator (Claude Mythos 5.2), which removed the
delegate's tracking of bean instantiation in Go's own build order (a
guess: Go does not build beans in Spring's order), made the comparison
with the application's chains required, added the lookup by name and
the six configurations that show parameter order, the `@Bean` method
call, the bean's name and the undisturbed declared case, and recorded
all nineteen.

## S33. A bean of a type Spring Security looks up and the pack does not implement is refused

**The class S32's defect belongs to.** The CORS filter was wrong
because Spring Security's configuration asks the application context
what beans exist, and the pack answered from a comment. That is one
lookup of many. `testdata/lookups/LookupScan.java` reads the bytecode
of `spring-security-config`, `-web` and `-core` on each line and lists
every site that asks the context for beans (`getBeanNamesForType`,
`getBeanProvider`, `getBean`, `containsBean`, Spring Security's own
helpers that take the type, and the parameters of `@Autowired` and
`@Bean` methods): 363, 362, 364 and 369 sites on the four lines,
committed as `testdata/lookups/boot-*.tsv`. The classes that build the
servlet chains and the global `AuthenticationManager` look up 54 types.

**Choice.** `contextLookups` (lookups.go) classifies each of the 54:

- 13 the pack implements (`UserDetailsService`, `PasswordEncoder`,
  `AuthenticationProvider`, the CORS source by name and by declared
  type, `SecurityFilterChain`, ...);
- 12 that are the context's own objects, type arguments, or beans
  Spring Security declares for itself;
- 29 whose effect it does not implement: `RoleHierarchy`,
  `GrantedAuthorityDefaults`, `PermissionEvaluator`,
  `AuthenticationTrustResolver`, `AuthenticationEventPublisher`,
  `AuthorizationEventPublisher`, `AuthorizationManager` post-processors,
  `AuthorizationManagerFactory`, `CompromisedPasswordChecker`,
  `Customizer` beans (Security 7 applies them to every `HttpSecurity`),
  `ObjectPostProcessor`, `SecurityContextHolderStrategy`,
  `SessionRegistry`, `HttpFirewall`, `RequestRejectedHandler`,
  `RequestCache`, `PortMapper`, `PortResolver`,
  `ContentNegotiationStrategy`, `PreFlightRequestHandler`,
  `PathPatternRequestMatcher.Builder`, `ObservationRegistry` and the
  rest of the table.

For the 29 the pack builds what Spring builds when the only beans of
the type are Spring's own, which is what every recording is of.
`NewConfigurationFromContext` refuses by name a bean of such a type
that is declared outside Spring's own configuration (a candidate whose
declaring class is not under `org.springframework`), and several beans
of one such type. The translator's default-deny does not cover this:
it refuses code that uses a type the model lacks, and here no code of
the application's need use the bean at all; Spring Security finds it
by type.

**What holds the table.** `TestEveryContextLookupIsClassified` fails
for a type a line looks up that the table does not classify, and for a
table entry no line looks up. `TestLookupScanIsCurrent` runs the scan
again over each line's jars and compares it with the committed one.

**Limits.**
- The evidence for "what Spring does without such a bean" is the
  recordings; the evidence that these 54 are the lookups is the
  bytecode scan (sourced). A lookup made through a type held in a
  field or computed at run time shows in the scan as `?` (7 sites in
  the servlet classes, each a helper whose callers are scanned); the
  `Customizer` beans of Security 7's `applyTopLevelCustomizers` are
  found through a `ResolvableType` built in a loop and are covered by
  refusing every `Customizer` bean.
- Spring's own beans of these types that an application gets from
  Boot's auto-configuration and that change behaviour
  (`ObservationRegistry` from the actuator, for one) are not this
  pack's to refuse: the build asks about each such participant, and a
  decision that it is harmless needs the oracle's evidence.
- The application's own `AuthenticationManager` bean is implemented
  for wiring by hand (`ConfigurationArgs.AuthenticationManager`) and is
  not passed by `NewConfigurationFromContext`. An application that
  relies on it alone has no global manager in Go, and a chain that
  needs one fails when it is built ("authenticationManager cannot be
  null"): loud, not silent, and not yet support.
- By-hand wiring (`ConfigurationFromBeans`, tests) has no container to
  ask and is not guarded.
