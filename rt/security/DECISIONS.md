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

## S5. Spring Security 7 is recorded and refused

**Question.** The recorder builds and runs under Boot 4.2. Should the
pack accept generation 7 on the strength of generation 6's tests?

**Choice.** No. The 910 recorded exchanges differ from 6.5 in the Basic
challenge, in the authorities of a password login, in a CORS preflight
case and in the request cache. `NewConfiguration` refuses generation 7
and says why. The fixtures are committed for whoever implements it.

**Reversal cost.** The work of implementing the differences; the
recordings exist.

## S6. Spring Boot 2.7 is not recorded

**Question.** Corpus services include Boot 2 (Spring Security 5.7:
`WebSecurityConfigurerAdapter`, `antMatchers`, the session-based
context repository, non-deferred CSRF tokens).

**Choice.** Not done in this pass. The recorder's build takes the Boot
version as a property and picks its sources by major version
(`src/boot2/java` would hold the `javax` configurations), so recording
is a matter of writing those configurations. Generation 5 is refused.

**Consequence.** A Boot 2 service with Spring Security stays on Java.
This is the largest gap of the pack against the corpus.

**Reversal cost.** A second set of configuration classes, and the
generation-5 differences in the filters.

## S7. Form login is refused, and so is Boot's default chain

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
