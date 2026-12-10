# Independent Review of `rt/security`

- **Reviewer:** Gemini 4 Neon (independent of maker, Claude Fable 5.2)
- **Date:** 2026-12-10
- **Scope:** [`rt/security`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security), [`packs/models/spring-security.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-security.yaml), and the servlet seam in [`rt/web`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web)
- **Supporting artefacts:** [`docs/reviews/rt-security/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security) (Java configurations including `adv-reitti`, request lists, Spring Boot 3.5.16 / 4.0.2 / 4.1.2 / 4.2.0 recordings, PostgreSQL schema/data, Go recorder/verifier, translator probes, and [`commands.txt`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/commands.txt))

## Verdict: **REJECT**

**(Judgement, grounded in measured evidence below.)** Although `rt/security` is well-engineered across most of its surface — its committed fixtures are genuine, and 347/356 adversarial Boot 3.5 exchanges, 346/356 adversarial Boot 4.0 exchanges, all 19 JDBC+PostgreSQL exchanges (with SQL transcripts), all CORS, CSRF, multi-chain, context-path, session, and method-security cases matched real Spring — adversarial testing uncovered **two distinct critical vulnerabilities where Go ADMITS what real Spring DENIES**, one security-header enforcement weakness, two over-denial bugs, silent acceptances, and concrete translation/`go build` failures in `packs/models/spring-security.yaml` and `rt/security/cors.go`. Under the pack's contract ([`docs/design/runtime-packs.md`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/design/runtime-packs.md)) and default-deny rule, this pack cannot be accepted until every item in [Required Changes](#required-changes) is fixed and re-verified against real Spring.

---

## 1. Maker's Test Suite (`make security-test`)

- **Measured (via `cv`):** Running `cv -d -label review-sec-test security-test` (job `1014`) hit Go's default 10-minute test timeout (`FAIL github.com/marcelocantos/jago/rt/security 600.433s`) inside `TestReplay/3.5/method` while evaluating `bcryptState.encipher` under heavy concurrent machine load (6 other jobs active in `cv`).
- **Measured (direct with 20m timeout):** `GOWORK=off go vet ./rt/security/... && GOWORK=off go test -v -timeout 20m ./rt/security/...` passed in `103.044s`:
  - `TestEncodersAgainstSpring`: PASS (`15.49s`; 3,452 cases from Boot 3.5 only)
  - `TestModelMatchesPack`: PASS (`0.02s`; 135 modelled types, 422 members)
  - `TestPilot`: PASS (`25.34s`; `pilot` 44 exchanges + 42 SQL statements, `pilot-plain` 7 exchanges + 13 SQL statements on each of Boot 3.5, 4.0, 4.2)
  - `TestProbeTranslatesAndBuilds`: PASS (`2.71s`; 3 probe classes -> 2 files)
  - `TestChainFilters`: PASS (`0.01s`; 51 chains on 3.5, 50 on 4.0, 50 on 4.2)
  - `TestDefaultDeny`, `TestExpressionSubset`, `TestEveryFixtureIsReplayed`, `TestRefusedConfigurations`: PASS
  - `TestReplay`: PASS (`59.13s`; 968 exchanges on 3.5, 943 on 4.0, 943 on 4.2; 4 `@ webbody` in `extra` per line)
- **Note on concurrent `rt/jdbc` rework (measured):** During the follow-up pass, a concurrent refactor of `rt/jdbc` changed `jdbc.RowMapper` from a function type to an interface, transiently breaking compilation of [`rt/security/jdbcauth.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/jdbcauth.go) against the committed tree (last clean committed `rt/security` revision: `8c6f3f1`). By the time of the Boot 4.1.2 runs, the `rt/jdbc` working tree had updated `rt/security/jdbcauth.go` so `GOWORK=off go test ./rt/security` compiled again. All adversarial verification in Sections 1–7 was measured against the committed `8c6f3f1` state of `rt/security`.

---

## 2. Fixture Authenticity

- **Sourced:** Read [`rt/security/testdata/recorder/driver/main.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/testdata/recorder/driver/main.go) and [`rt/security/testdata/recorder/build.gradle`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/testdata/recorder/build.gradle). The recorder is a genuine Spring Boot application built with Gradle against `spring-boot-dependencies` (`3.5.16`, `4.0.2`, `4.2.0`), booted per profile on loopback, and queried over raw TCP by `sectest.RunWith`.
- **Measured:** Copied `recorder`, `requests`, and `encoders` into a scratch directory and re-recorded **4 whole configurations** (`basic`, `cors`, `csrf-session`, `method`; 497 exchanges per line) on **both Spring Boot 3.5.16 and Spring Boot 4.0.2** using the documented `driver` command.
- **Result (measured):** All 8 re-recorded fixture JSON files (`boot-3.5/{basic,cors,csrf-session,method}.json`, `boot-4.0/{basic,cors,csrf-session,method}.json`) and all 8 chain filter logs (`*.chains.txt`) were **byte-for-byte identical** (`diff -u` exit 0) to the committed fixtures under [`rt/security/testdata/fixtures/`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/testdata/fixtures).
- **Gap (measured & sourced):** `encoders.jsonl` was recorded **only once**, under Spring Boot 3.5.16 (Spring Security 6.5.11), and never under Boot 4.0.2 (Spring Security 7.0.2) or Boot 4.2.0 (7.2.0). As shown in Finding C2 below, that omission hid a critical Spring Security 7.0 password-encoder breaking change.

---

## 3. Adversarial Differential Testing (13 Configurations, 356 Exchanges × 2 Boot Lines + 848 Encoder Cases × 2 Boot Lines)

Built 13 new Spring Boot configurations ([`AdvConfigs.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/config/AdvConfigs.java), [`AdvApi.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/AdvApi.java), [`AdvMethodService.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/AdvMethodService.java), [`AdvAdvice.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/AdvAdvice.java)), recorded all 356 HTTP exchanges + 848 password-encoder cases ([`AdvEncoders.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/AdvEncoders.java), two-way Spring↔Go) against real Spring Boot **4.0.2** (Spring Security 7.0.2) and **3.5.16** (Spring Security 6.5.11), and replayed them against Go `rt/security` ([`verify/main.go`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/go/verify/main.go)).

### Summary by Configuration (Measured)

| Configuration | Exchanges | Boot 3.5 diffs | Boot 4.0 diffs | What it tested |
|---|---:|---:|---:|---|
| `adv-rules` | 75 | **2** (1 critical admit, 1 over-deny) | **2** (1 critical admit, 1 over-deny) | Overlap (`permitAll` before/after narrower rule), `anyRequest().denyAll()`, method matchers with/without pattern, trailing slashes, `*`/`**`/`?`/`{var}`/`{var:\d+}`/`{*tail}`, mixed case, trailing dot, `%2F`/`%2e%2e`/`;param`/`//`/`/./`/`../`/`%00`/`%0d%0a`/UTF-8, HEAD/OPTIONS/TRACE/FOO/lowercase `get` |
| `adv-context` | 23 | 0 | 0 | Servlet context path `/appctx`: redirects, outside-context 404, trailing slash, firewall, logout, session cookie path, error dispatch |
| `adv-chains` | 18 | 0 | 0 | 5 ordered `SecurityFilterChain` beans: loose before strict (shadowed), strict before loose, method-scoped chain, unmatched request, firewall on unmatched request |
| `adv-basic` | 37 | 1 (container `@ webbody`) | **2** (**1 critical admit**, 1 container `@ webbody`) | Empty user/pw, colons in pw, UTF-8 vs Latin-1 bytes, invalid base64, scheme casing, extra spaces, duplicate `Authorization` headers, Bearer alone, challenge & session cookie creation (`IF_REQUIRED` vs `STATELESS`) |
| `adv-sessions` | 32 | 0 | 0 | All 4 policies (`ALWAYS`, `IF_REQUIRED`, `NEVER`, `STATELESS`): unauthenticated cookie creation, cookie reuse without creds, same-user wrong-pw reuse, session fixation rotation + old-SID rejection, invalid SIDs |
| `adv-csrf-session` | 26 | 0 | 0 | `HttpSessionCsrfTokenRepository` + Basic: safe vs unsafe methods, missing/wrong/right token in header/query/form, empty header fallback to param, cross-session token theft, post-auth token rotation |
| `adv-csrf-cookie` | 22 | 0 | 0 | `CookieCsrfTokenRepository.withHttpOnlyFalse()` (XOR & plain handlers) + Basic: raw cookie rejected by XOR, ignored path, empty header + param, cross-client mismatch |
| `adv-cors` | 31 | 0 | 0 | Simple & preflight on secured vs permitted paths: allowed/disallowed/`null`/uppercase/trailing-slash/same-origin, credentials, disallowed methods & headers (including mixed allowed+disallowed), origin patterns with ports & uppercase, no-CORS path (Boot 3.5 `403` vs Boot 4.0 `200`) |
| `adv-method` | 41 | 0 | 0 | `m__proxy` without advice: `hasRole` vs `hasAuthority` against `ROLE_ADMIN` and bare `ADMIN`, `hasRole('ROLE_ADMIN')`, `and`/`or`/`not`, arg refs, nested property paths (`#item.meta.owner`, `#item.level >= 5`), `@advRoles.*`, `@PostAuthorize`, `@RolesAllowed` bare & prefixed, `@Secured`, `@PermitAll`, `@DenyAll`, anonymous on `permitAll` |
| `adv-method-advice` | 9 | 0 | 0 | Same with `@ExceptionHandler(Exception.class)`: confirmed against real Spring 3.5 & 4.0 that controller-level method-security denials (both authenticated and anonymous on `permitAll` paths) become **500** `application/problem+json`, while filter-level denials on `/guarded/**` remain **401/403** |
| `adv-logout` | 15 | **3** (2 over-deny, 1 cascade cookie diff) | **3** (2 over-deny, 1 cascade cookie diff) | `logout().logoutSuccessUrl(...).permitAll()`, session invalidation, `invalidateHttpSession(false)` & `clearAuthentication(false)`, CSRF on logout |
| `adv-headers` | 8 | **3** (2 security header diffs, 1 container `Secure` cookie diff) | **3** (2 security header diffs, 1 container `Secure` cookie diff) | Unusual configurer order, `defaultsDisabled()`, double `headers()`, HSTS with `X-Forwarded-Proto: https`, CSP reportOnly, COOP/COEP/CORP, handler-set `Cache-Control` & `X-Frame-Options`, `304 Not Modified` |
| `adv-jdbc` | 19 | 0 (HTTP + SQL identical) | 0 (HTTP + SQL identical) | PostgreSQL in Docker (`jago-review-security`), custom queries, `DelegatingPasswordEncoder`, `$2a/04`, `$2b/05`, `$2y/06`, `$2a/10`, `{noop}`, disabled user, no authorities, case-differing authorities (`ROLE_admin`, `perm:Read`), malformed hashes (`{bcrypt}not-a-valid...` -> 401, `{unknown}secret` -> 500, `secret` -> 500), repeat request SQL verified (2 queries, same pooled conn, no caching, outside tx; 1 query for missing user; 0 for unauthenticated) |
| `adv-encoders` | 848 | 0 | **32** (**16 critical admits** + 16 Spring-rejects-Go-empty) | Empty, 71/72/73/100-byte ASCII, 72/74-byte UTF-8, NUL bytes (`abc\0def` vs `abc\0xyz` vs `abc`), emoji, `$2a/$2b/$2y/$2x/$2`, two-way Spring↔Go across 16 encoders |

All 13 configurations' filter chains (`*.chains.txt`) matched Spring's logged filters in exact order on both Boot 3.5.16 and Boot 4.0.2 (measured).

---

## 4. Every Disagreement (Ordered by Severity)

### Severity 1 — CRITICAL: Go ADMITS what Spring DENIES

#### C1. Multi-byte UTF-8 bypass of `?` wildcard in `PathPattern` (Boot 3.5 & Boot 4.0)
- **Configuration:** `adv-rules` (`.requestMatchers("/slash/protect/q?").hasRole("ADMIN").requestMatchers("/slash/protect/**").permitAll()`)
- **Request:** `adv-rules.txt:99` — `GET /slash/protect/q%C3%A9` (no `Authorization` header; decoded segment is `qé`, 2 characters / 3 UTF-8 bytes)
- **Spring (measured, Boot 3.5.16 & 4.0.2):** `401 Unauthorized` (`WWW-Authenticate: Basic realm="Realm"`)
- **Go `rt/security` (measured, Boot 3.5 & 4.0):** `200 OK` (`GET /slash/protect/q%C3%A9 name=anonymousUser ...`)
- **Root cause (sourced):** [`rt/security/pathpattern.go:275-290`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/pathpattern.go#L275-L290) checks `len(value) != len(e.text)` in UTF-8 **bytes** and compares `e.text[i] != value[i]` byte-by-byte. A `?` in Spring's `SingleCharWildcardedPathElement` matches one Java `char` (UTF-16 code unit), not one UTF-8 byte. Any single multi-byte character (`é`, etc.) therefore fails to match the restrictive rule and falls through to a subsequent `permitAll()` rule.

#### C2. Spring Security 7.0 empty-password bypass in HTTP Basic and ALL 16 PasswordEncoders (Boot 4.0)
- **Configuration:** `adv-basic` (user `empty` with `{noop}` empty password) and `adv-encoders` (all 16 encoders)
- **HTTP Request:** `adv-basic.txt:11` — `GET /api/data` with `Authorization: Basic ZW1wdHk6` (`empty:`)
  - **Spring Boot 4.0.2 / Spring Security 7.0.2 (measured):** `401 Unauthorized` (`WWW-Authenticate: Basic realm="Realm"`)
  - **Go `rt/security` (measured, Boot 4.0):** `200 OK` (`GET /api/data name=empty type=UsernamePasswordAuthenticationToken authenticated=true principal=User authorities=[FACTOR_PASSWORD, ROLE_USER]`)
- **Encoder Cases (`adv-encoders`, Boot 4.0, measured):** 16 `matches("", encoded)` cases (`lines 2, 33, 64, 95, 126, 157, 194, 231, 268, 305, 342, 379, 416, 453, 490, 527`) across all 16 encoders (`bcrypt`, `bcrypt($2a,4)`, `bcrypt($2b,5)`, `bcrypt($2y,6)`, `delegating`, `noop`, `pbkdf2(v5_8)`, `pbkdf2(v5_5)`, `scrypt(v5_8)`, `scrypt(v4_1)`, `argon2(v5_8)`, `argon2(v5_2)`, `sha256`, `MD5`, `SHA-256`, `ldap`):
  - **Spring Security 7.0.2:** `false` (denies authentication)
  - **Go `rt/security`:** `true` (admits authentication)
  - Symmetrically, all 16 `spring-matches-go` cases for `pwLen=0` (`lines 657..837`) failed because Spring 7.0.2 rejected the empty password against Go's own encoded hashes.
- **Root cause (measured via `javap -c` on `spring-security-crypto-7.0.2.jar`):** Spring Security 7.0 introduced `AbstractValidatingPasswordEncoder` as the base class for password encoders. Its `final matches(CharSequence rawPassword, String encodedPassword)` immediately returns `false` if `rawPassword == null || rawPassword.length() == 0 || encodedPassword == null || encodedPassword.length() == 0` (and `encode(null)` returns `null`; `upgradeEncoding(null|"")` returns `false`). Because `rt/security` only recorded `encoders.jsonl` once on Spring Security 6.5.11 and never branched encoders by `line().major`, Go reproduces Security 6.5's acceptance of empty passwords on Security 7.0/7.2.

---

### Severity 2 — OVER-DENIAL: Go DENIES what Spring ADMITS

#### O1. `LogoutConfigurer.PermitAll()` does not permit `logoutSuccessUrl` (Boot 3.5 & Boot 4.0)
- **Configuration:** `adv-logout` (`.logout(l -> l.logoutUrl("/signout").logoutSuccessUrl("/after-logout").permitAll())` and `.logout(l -> l.logoutUrl("/keep/out").logoutSuccessUrl("/keep/done")...permitAll())` with `.anyRequest().authenticated()`)
- **Requests:** `adv-logout.txt:6` (`GET /after-logout`), `adv-logout.txt:29` (`GET /keep/done`)
- **Spring (measured, Boot 3.5 & 4.0):** `200 OK`
- **Go `rt/security` (measured, Boot 3.5 & 4.0):** `401 Unauthorized`
- **Root cause (sourced):** [`rt/security/httpsecurity.go:929-931`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/httpsecurity.go#L929-L931) implements `PermitAll()` as a no-op (`return c`), assuming only `logoutUrl` matters. In Spring Security, `LogoutConfigurer.permitAll()` adds `permitAll` rules to `authorizeHttpRequests` for both `logoutUrl` and `logoutSuccessUrl` (which is why unauthenticated redirect targets after logout are accessible).
- **Cascade (measured):** In `adv-logout.txt:31` (`GET /keep/csrf`), Go's erroneous `401` on `GET /keep/done` caused `RequestCache` to create a session early, suppressing `Set-Cookie: JSESSIONID=...` on `GET /keep/csrf` where Spring emitted it.

#### O2. `PathPattern` `?` wildcard denies permitted multi-byte UTF-8 segment (Boot 3.5 & Boot 4.0)
- **Configuration:** `adv-rules` (`.requestMatchers("/slash/q?").permitAll()`)
- **Request:** `adv-rules.txt:94` — `GET /slash/q%C3%A9`
- **Spring (measured, Boot 3.5 & 4.0):** `200 OK`
- **Go `rt/security` (measured, Boot 3.5 & 4.0):** `401 Unauthorized`
- **Root cause:** Same byte-length bug in [`rt/security/pathpattern.go:275-290`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/pathpattern.go#L275-L290) as C1.

---

### Severity 3 — Security Header & Cookie Differences

#### H1. `X-Frame-Options` weakened when handler sets header (Boot 3.5 & Boot 4.0)
- **Configuration:** `adv-headers` (`headers.frameOptions(f -> f.sameOrigin())`; handler `/hdr/cached` sets `X-Frame-Options: CUSTOM`)
- **Requests:** `adv-headers.txt:10` (`GET /hdr/cached`), `adv-headers.txt:12` (`GET /hdr/cached` with `X-Forwarded-Proto: https`)
- **Spring (measured, Boot 3.5 & 4.0):** `X-Frame-Options: SAMEORIGIN`
- **Go `rt/security` (measured, Boot 3.5 & 4.0):** `X-Frame-Options: CUSTOM`
- **Root cause (sourced):** [`rt/security/dsl_headers.go:325`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/dsl_headers.go#L325) uses `staticHeader("X-Frame-Options", c.frameOptions)` which skips writing if `response.ContainsHeader("X-Frame-Options")` is true ([`filters.go:180`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/filters.go#L180)). Spring's `XFrameOptionsHeaderWriter` calls `response.setHeader` unconditionally, enforcing the security policy even if application code wrote a weaker header.

#### H2. Missing `; Secure` attribute on `JSESSIONID` over HTTPS (`X-Forwarded-Proto: https`) — container/seam issue (Boot 3.5 & Boot 4.0)
- **Configuration:** `adv-headers` (`server.forward-headers-strategy=native`)
- **Request:** `adv-headers.txt:19` (`GET /secured/item` with `X-Forwarded-Proto: https`)
- **Spring (measured):** `Set-Cookie: JSESSIONID=<session-id>; Path=/; Secure; HttpOnly`
- **Go `sectest.Container` (measured):** `Set-Cookie: JSESSIONID=<session-id>; Path=/; HttpOnly`
- **Sourced note:** Both [`rt/security/sectest/container.go:275`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/sectest/container.go#L275) and the real web pack's [`rt/web/servlet.go:272`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/servlet.go#L272) omit `; Secure` when `request.IsSecure()` is true (security regression for HTTPS deployments).

#### H3. Content-negotiated error page on `Accept: text/html, application/json` — declared container residue
- **Configuration & Request:** `adv-basic`, `adv-basic.txt:104` (`GET /api/data` with `Accept: text/html, application/json`). Status `401` and `WWW-Authenticate` match; Spring returns Whitelabel HTML where `sectest.Container` returns JSON (declared residue S12).

---

## 5. Refusals & Silent Acceptances

### Confirmed Refusals (Measured)
- **Never calling `security.UseVersion`:** `NewConfiguration` returns `security: UseVersion was not called: the Spring Security line to reproduce is not selected`; calling `BasicAuthenticationEntryPoint.Commence` directly panics with `IllegalStateException` naming the same cause.
- **Unsupported Spring Security versions:** `""`, `"5.8.0"`, `"6.0.0"`, `"6.4.9"`, `"7.1.0"`, `"7.3.0"`, `"8.0.0"`, `"abc"` are all refused by name.
- **Form login / Boot default chain:** `BootDefaultSecurityFilterChain` returns `NotImplementedError: formLogin()`.
- **`authorizeRequests()` on Security 7.0:** panics with `NotImplementedError: authorizeRequests() (removed in Spring Security 7)`.
- **CSP `{nonce}` on Security 7.2:** panics with `NotImplementedError: a Content-Security-Policy with the {nonce} placeholder`.
- **`sessionManagement().Refuse(...)` & `jdbcAuthentication().Refuse(...)`:** panic with `NotImplementedError` at build time.
- **Unreachable chain after `anyRequest` chain:** `NewFilterChainProxy` returns error naming the misconfiguration.
- **Unsupported Java regex in `PathPattern` (`/a/{id:(?!admin).+}`):** panics with `IllegalArgumentException` naming Go regex incompatibility.
- **`@PreFilter` / `@PostFilter`:** `NewMethodRule` returns error naming both annotations.

### Silent Acceptances Found (Measured & Sourced)
1. **`ConfigurationFromBeans` ignores `env` completely ([`context_helpers.go:60-79`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/context_helpers.go#L60-L79)):** Passing `spring.security.filter.order=10`, `spring.security.filter.dispatcher-types=REQUEST`, `spring.security.oauth2.resourceserver.jwt.issuer-uri=https://idp.example`, `spring.security.saml2.relyingparty.registration.x=y`, and `spring.mvc.pathmatch.matching-strategy=ant_path_matcher` to `ConfigurationFromBeans` + `NewConfiguration` succeeds with `err == nil`. `rt/security/README.md:470-474` leaves these checks to "build-time checks" in the generator rather than enforcing them in `rt/security` itself, even though `ConfigurationFromBeans` already receives `env Env` and ignores it.
2. **`CookieCsrfTokenRepository.SetCookieMaxAge(3600)` accepted at startup, fails only at request time:** Calling `SetCookieMaxAge(3600)` succeeds during configuration and chain build ([`csrf.go:152-157`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/csrf.go#L152-L157)); `refuse("a cookie with a positive Max-Age ...")` only fires later inside `servletCookie()` during a request ([`csrf.go:218`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/csrf.go#L218)). That violates the README's contract that refusals stop the build of the chain at startup.
3. **`LogoutConfigurer.PermitAll()` silently accepted as a no-op ([`httpsecurity.go:931`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/httpsecurity.go#L931)):** Causes Over-Denial O1 above.
4. **CSP `{nonce}` on Security 7.0:** Not refused on 7.0 (only checked under `if line().cspNonceFilter` for 7.2). On 7.0 Spring itself treats `{nonce}` as literal text, so this is acceptable, though worth noting.
5. **`HttpSecurity` with no `authorizeHttpRequests`:** Builds cleanly without an `AuthorizationFilter` (matches Spring's actual behaviour, though surprising if unintentional).

---

## 6. Model File (`packs/models/spring-security.yaml`) & Translator Verification

- **Maker's probe (measured):** `rt/security/testdata/probe/src` (`DslProbe.java`, `PilotProbe.java`) translates with **0 translate diagnostics** and builds with **0 `go build` diagnostics**.
- **Reviewer's custom DSL probe ([`AdvDslProbe.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/probe/src/advprobe/AdvDslProbe.java) + [`MissingModelsProbe.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/probe-missing/src/missingprobe/MissingModelsProbe.java), measured against Spring Security 7.0.2 with `internal/translate` + `translate.CheckBuild`):**
  1. **Broken template syntax (`packs/models/spring-security.yaml:316`):**
     - Entry: `"gensalt(I)Ljava/lang/String;": {go: "security.BCryptGensalt(\"$2a\", $0)"}`
     - **Measured translator diagnostic:** `pack-template: template "security.BCryptGensalt(\"$2a\", $0)" uses argument 2, which the call does not have`! The translator interprets `$2` inside `"$2a"` as argument placeholder `$2`. (`gensalt()` on line 317 has the identical `$2` bug!)
  2. **Type mismatch causing `go build` failure (`rt/security/cors.go:71` vs `packs/models/spring-security.yaml:727`):**
     - Calling `cfg.setAllowedOriginPatterns(List.of(...))` translates cleanly, then **fails `go build`**:
       `java.NN(r__3, "...").SetAllowedOriginPatterns(security.StringList(a__4)) (no value) used as value`
     - Root cause: In Java (`org.springframework.web.cors.CorsConfiguration`), `setAllowedOriginPatterns` returns `CorsConfiguration` (not `void`), whereas `rt/security/cors.go:71` declares `func (c *CorsConfiguration) SetAllowedOriginPatterns(patterns []string)` with no return value.
  3. **Broken header-enum modelling (`packs/models/spring-security.yaml:717-718`):**
     - `ReferrerPolicyHeaderWriter$ReferrerPolicy` and `XXssProtectionHeaderWriter$HeaderValue` are modelled with `{all_members: true, go: "string"}`. `all_members: true` only works for annotations, not enum field accesses.
     - **Measured translator diagnostics:** `unmodelled-member` for both `XXssProtectionHeaderWriter$HeaderValue.ENABLED_MODE_BLOCK` and `ReferrerPolicyHeaderWriter$ReferrerPolicy.NO_REFERRER`.
  4. **`HttpMethod` enum constants unmodelled:**
     - `requestMatchers(HttpMethod.GET, ...)` and `requestMatchers(HttpMethod.OPTIONS)` fail translation with `unmodelled-member: field org.springframework.http.HttpMethod.GET has no pack model entry` (neither `spring-security.yaml` nor `spring-web.yaml` models `HttpMethod`'s static fields).
  5. **Documented-as-implemented features missing from `packs/models/spring-security.yaml` (measured via `MissingModelsProbe.java`):**
     - `HttpSecurity.requestCache(Customizer)` (and `RequestCacheConfigurer`) — `unmodelled-member` (yet `README.md:173` lists "`requestCache` disabled" as implemented and `httpsecurity.go:1006` implements `RequestCacheDisable()`).
     - `HeadersConfigurer`'s three cross-origin policy configurer classes (`CrossOriginOpenerPolicyConfig`, `CrossOriginEmbedderPolicyConfig`, `CrossOriginResourcePolicyConfig`) and their enums — `unmodelled-type` + `unmodelled-member` (lines 689-691 model the outer methods on `HeadersConfigurer`, making them unusable).
     - `HeadersConfigurer.addHeaderWriter(HeaderWriter)` / `StaticHeadersWriter` — `unmodelled-member` (yet `README.md:172` lists "static headers" as implemented and `dsl_headers.go:288` implements `AddStaticHeader`).
  6. **All other 20+ newly probed modelled DSL members** (`securityMatchers`, `cors(configurationSource)`, `HttpSessionCsrfTokenRepository`, `XorCsrfTokenRequestAttributeHandler`, `requireExplicitAuthenticationStrategy`, `anonymous(key/principal/authorities)`, `logout(invalidateHttpSession/clearAuthentication/permitAll)`, `exceptionHandling(HttpStatusEntryPoint/AccessDeniedHandlerImpl/defaultAuthenticationEntryPointFor)`, `headers(defaultsDisabled/contentTypeOptions/cacheControl/frameOptions.deny/csp.reportOnly/permissionsPolicyHeader/hsts.preload)`, `fullyAuthenticated`, `anonymous`, `rememberMe`, `not().hasRole`, `WebExpressionAuthorizationManager`, `authenticationManager`, `httpBasic(authenticationEntryPoint)`, `Or/And/Negated/AnyRequestMatcher`, `JdbcUserDetailsManager`, `Pbkdf2`/`SCrypt`/`Argon2`/`NoOp`, `User.withUserDetails`, `AuthorityUtils.commaSeparatedStringToAuthorityList`, `AnonymousAuthenticationToken`, `SecurityContextImpl`, `SecurityContextHolder.createEmptyContext`, `DaoAuthenticationProvider.setHideUserNotFoundExceptions`, `ProviderManager.setEraseCredentialsAfterAuthentication`) translated with 0 diagnostics and built cleanly with `go build`.

---

## 7. The Seam with `rt/web` (`TestSecuritySeam`)

- **Measured:** `GOWORK=off go test -v ./rt/web/webjava -run TestSecuritySeam` passes in `3.07s`.
- **What it covers (sourced & measured):** Only **2** configurations (`basic`: 155 exchanges, 3 refused by Go's HTTP server; `extra`: 86 exchanges, 4 `@ webbody` negotiated error bodies) on **Boot 3.5 only** (`security.UseVersion("6.5.11")`, `web.ConfigFromProperties("3.5", ...)`).
- **What it does NOT cover — and real seam bugs visible in `rt/web` today (sourced from [`rt/web/app.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) & [`rt/web/servlet.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/servlet.go)):**
  1. None of the Boot 4.0 or Boot 4.2 recordings, none of the pilot configurations (`pilot`, `pilot-plain`), and none of the other 18 configurations (`cors`, `csrf-*`, `sessions`, `headers`, `method`, `chains*`, etc.).
  2. **Broken context-path & HTTPS session cookies ([`rt/web/servlet.go:272`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/servlet.go#L272)):** `sessionCookie()` hardcodes `JSESSIONID=<id>; Path=/; HttpOnly`, ignoring `ContextPath` (breaks `pilot` under `/petclinic`) and omitting `; Secure` on HTTPS requests.
  3. **Missing Tomcat 11 `GET` error dispatch ([`rt/web/app.go:639-644`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go#L639-L644)):** On error dispatch under `a.boot4`, `rt/web` does not rewrite the request method to `GET`, so firewall-refused methods (`FOO`, `TRACE`) will be rejected again by the firewall on error dispatch instead of serving Boot 4's error response.
  4. **Dropped wrapped `HttpServletRequest` ([`rt/web/app.go:668-673`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go#L668-L673)):** `a.cfg.Filter(c.Thread, c.req, c.res, func(request, response any) { ... })` saves a wrapped `response` into `c.out` but **discards the wrapped `request`** (`firewalledRequest` from `FilterChainProxy`). Any controller reading headers or parameters via `webjava.Request(c)` therefore bypasses `StrictHttpFirewall`'s header/parameter value checks (`assignedNotControl`).

---

## 8. Fitness for the Pilot (`dedicatedcode/reitti`)

Audited `dedicatedcode/reitti` at its pinned revision `c34a69913b2e7567ae0e74980b986c40a59503a1` (from [`corpus/corpus.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/corpus/corpus.yaml) and [`corpus/pilot-operations.md`](/Users/marcelo/work/github.com/marcelocantos/jago/corpus/pilot-operations.md), cloned read-only under scratch): Spring Boot `4.1.2` (**Spring Security `7.1.2`**), Java 25, with `SecurityConfig.java`, `SetupFilter.java`, `CsrfCookieFilter.java`, `HtmxAuthenticationEntryPoint.java`, `CustomAuthenticationSuccessHandler.java`, `LoginThrottleFilter.java`, `LoginAttemptService.java`, `BaseTokenAuthenticationFilter.java`, `TokenAuthenticationFilter.java`, `UrlTokenAuthenticationFilter.java`, `MagicLinkAuthenticationFilter.java`, `MagicLinkSessionValidationFilter.java`, `MagicLinkAuthenticationToken.java`, `UserDeviceAuthenticationToken.java`, `SsoSafeTokenBasedRememberMeServices.java`, `OidcSecurityConfiguration.java`, `UserDetailsServiceImpl.java`, `User.java`, `AppConfig.java` (`BCryptPasswordEncoder`), and `application.properties`.

**Summary judgement (grounded in sourced & measured evidence below):** `rt/security` is **NOT fit for `reitti` today** — and for most missing features it rightly fails loud (version refusal, `formLogin`, `deleteCookies`, unmodelled types/members), **except for five behaviours that would silently differ** (including `application.properties` settings ignored by `ConfigurationFromBeans`, `logout().permitAll()`, missing `SameSite=Lax` on `JSESSIONID`, and `AuthenticationFailureBadCredentialsEvent`/`AuthenticationSuccessEvent` never firing).

### 8.1 Complete Audit of `reitti`'s Security Surface (Sourced from `reitti` + `rt/security` + `packs/models/`)

| `reitti` feature / DSL member / option | Where used in `reitti` | Current pack status | Detail |
|---|---|---|---|
| **Spring Security `7.1.2` (Boot `4.1.2`)** | `pom.xml:8` (`4.1.2`) | **Refused by name** (startup) | `security.UseVersion("7.1.2")` returns error: only `6.5`, `7.0`, `7.2` accepted ([`configuration.go:65-69`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/configuration.go#L65-L69)). |
| `@EnableWebSecurity`, `SecurityFilterChain`, `HttpSecurity.build()` | `SecurityConfig.java:28,135,227` | **Implemented** | Modelled and implemented. |
| `authorizeHttpRequests`, `requestMatchers(String...)`, `permitAll`, `hasRole`, `hasAnyRole`, `authenticated`, `anyRequest` | `SecurityConfig.java:137-188` | **Implemented** | Implemented; note C1 (`?` UTF-8 bug) does not hit `reitti`'s patterns (`*`, `**`, `{id}` only). |
| `requestMatchers(HttpMethod.GET/POST/DELETE, String...)` | `SecurityConfig.java:143,147,153-156,174-175` | **Refused by name** (translate time) | `rt/security` implements `RequestMatchersMethod`, but `org.springframework.http.HttpMethod` constants (`GET`, `POST`, `DELETE`) are **unmodelled** in both `spring-security.yaml` and `spring-web.yaml` (Section 6.4). |
| `addFilterBefore` (chained relative to custom filters) & `addFilterAfter(..., CsrfFilter.class)` | `SecurityConfig.java:189-195` | **Implemented** (order); **Refused** (servlet APIs) | `httpsecurity.go:229-241` + `sort.SliceStable` reproduces Spring's exact chained order (`UrlToken -> Token -> Magic -> Setup -> SessionVal -> AuthorizationFilter`, measured via `adv-reitti.chains.txt`). However, `jakarta.servlet.Filter`, `FilterChain`, `ServletRequest`, `ServletResponse`, `HttpServletResponse`, `HttpSession`, and `Cookie` are unmodelled in `spring-web.yaml`/`spring-security.yaml`, so the filter classes themselves fail translation today. |
| `OncePerRequestFilter` (`doFilterInternal`, `shouldNotFilter`, `shouldNotFilterAsyncDispatch`, `shouldNotFilterErrorDispatch`) | `BaseToken*`, `Token*`, `UrlToken*`, `MagicLink*`, `LoginThrottle*`, `CsrfCookieFilter` | **Implemented** | Implemented in [`chain.go:231-290`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/chain.go#L231-L290) and modelled in `spring-security.yaml:393-401`. |
| `SetupFilter implements jakarta.servlet.Filter` (`@Component` bean, no `FilterRegistrationBean`) | `SetupFilter.java:14-70` | **Silently differs** (container wiring) | In Spring Boot, a `@Component` `Filter` is registered both inside `SecurityFilterChain` (via `addFilterBefore`) and as a top-level servlet filter unless suppressed with `FilterRegistrationBean`. Also runs on `ERROR` dispatches (measured in `adv-reitti.txt:22`: CSRF 403 -> `/error` -> `SetupFilter` redirects to `302 /setup`). |
| `csrf().csrfTokenRepository(CookieCsrfTokenRepository.withHttpOnlyFalse())` | `SecurityConfig.java:130-132,197` | **Implemented** | Implemented and modelled. |
| `csrf().csrfTokenRequestHandler(new CsrfTokenRequestAttributeHandler())` | `SecurityConfig.java:198` | **Implemented** | Implemented and modelled (plain non-XOR token in `_csrf` form param or `X-XSRF-TOKEN` header). |
| `csrf().ignoringRequestMatchers(RequestMatcher...)` with lambda `RequestMatcher` | `SecurityConfig.java:108-127,199` | **Implemented** | `RequestMatcherFunc` and `IgnoringRequestMatchersOf` implemented and modelled. |
| `PathPatternRequestMatcher.withDefaults().matcher("/api/v1/reitti-integration/notify/**")` | `SecurityConfig.java:199` | **Refused by name** (translate time) | `PathPatternRequestMatcher` is **not in `packs/models/spring-security.yaml`**. |
| `CsrfCookieFilter`: `csrfTokenRepository.saveToken(...)` + `request.getCookies()` | `CsrfCookieFilter.java:34,41` | **Refused by name** (translate time) | `CsrfTokenRepository` has **0 modelled members** in `spring-security.yaml:581-582` (`saveToken` unmodelled); `HttpServletRequest.getCookies()` and `jakarta.servlet.http.Cookie` are absent from both `rt/security/servlet.go` and `spring-web.yaml`. |
| `formLogin(f -> f.loginPage("/login").successHandler(customAuthenticationSuccessHandler))` | `SecurityConfig.java:200-203`, `CustomAuthenticationSuccessHandler.java` | **Refused by name** (translate & startup) | `HttpSecurity.FormLogin` panics `NotImplementedError: formLogin()`; `FormLoginConfigurer` has 0 modelled members; `AuthenticationSuccessHandler` is unmodelled. |
| `rememberMe(r -> r.key(...).rememberMeServices(...))` + `TokenBasedRememberMeServices` / `InvalidCookieException` | `SecurityConfig.java:100-106,204-207`, `SsoSafeTokenBasedRememberMeServices.java` | **Refused by name** (translate time) | `HttpSecurity.rememberMe`, `TokenBasedRememberMeServices`, and `InvalidCookieException` are completely unmodelled. |
| `exceptionHandling(e -> e.authenticationEntryPoint(authenticationEntryPoint))` (`HtmxAuthenticationEntryPoint`) | `SecurityConfig.java:208`, `HtmxAuthenticationEntryPoint.java` | **Implemented** (pack); **Refused** (`HttpServletResponse` model) | `AuthenticationEntryPoint` is implemented and modelled; note `HtmxAuthenticationEntryPoint` calls 1-arg `response.sendError(401)` while `rt/security/servlet.go:80` takes `(sc, msg)` (needs 1-arg model adapter once `HttpServletResponse` is modelled). |
| `logout().deleteCookies("JSESSIONID", "remember-me", "XSRF-TOKEN")` | `SecurityConfig.java:213` | **Refused by name** (startup) | Mapped to `$recv.Refuse("deleteCookies")` ([`spring-security.yaml:671`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-security.yaml#L671)), panics at `Build()`. |
| `logout().logoutSuccessHandler(oidcLogoutSuccessHandler)` | `SecurityConfig.java:210-212` | **Implemented** | `LogoutSuccessHandler` is implemented and modelled. |
| `logout().permitAll()` | `SecurityConfig.java:214` | **Silently differs** (Bug O1) | No-op in [`httpsecurity.go:931`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/httpsecurity.go#L931) — does not add `permitAll` for `/login?logout` (masked in `reitti` only because `/login` is already explicitly `permitAll()` on line 138). |
| `oauth2Login`, `oauth2Client`, `oidcLogout` (guarded by `if (oidcLogoutSuccessHandler != null)`) | `SecurityConfig.java:218-225`, `OidcSecurityConfiguration.java`, `CustomOidcUserService.java` | **Refused by name** (translate time) | Completely unmodelled. Even with `reitti.security.oidc.enabled=false`, the Java source references these methods unconditionally inside `securityFilterChain`, so translation fails unless OIDC is stubbed/excluded by decision. |
| `UserDetailsService`, `UserDetails`, `UsernameNotFoundException`, `SimpleGrantedAuthority`, `GrantedAuthority` | `UserDetailsServiceImpl.java`, `User.java` | **Implemented** | Implemented and modelled (including Java default `UserDetails` boolean methods via `UserIsEnabled` etc.). |
| `BCryptPasswordEncoder` (`new BCryptPasswordEncoder()`) | `AppConfig.java` | **Implemented** (except Bug C2) | Implemented and modelled; **silently differs on empty password under Security 7.x** (Bug C2). |
| `AbstractAuthenticationToken` subclass (`UserDeviceAuthenticationToken`), `UsernamePasswordAuthenticationToken` subclass (`MagicLinkAuthenticationToken`) | `UserDeviceAuthenticationToken.java`, `MagicLinkAuthenticationToken.java` | **Implemented** | `AbstractAuthenticationToken` and `UsernamePasswordAuthenticationToken` modelled with `InitAuthorities`/constructors (`SecurityContextHolder` methods modelled). Note `AbstractAuthenticationToken` lacks `embed:` in `spring-security.yaml:95-96` (check translator subclassing!). |
| `HttpSessionSecurityContextRepository.SPRING_SECURITY_CONTEXT_KEY` | `MagicLinkAuthenticationFilter.java:100` | **Refused by name** (translate time) | `HttpSessionSecurityContextRepository` is **not in `packs/models/spring-security.yaml`** (even though `rt/security/filters.go` uses `"SPRING_SECURITY_CONTEXT"` internally). |
| `@AuthenticationPrincipal User user` (221 controller methods) | 221 occurrences across controllers | **Implemented** (helper) | Annotation modelled (`spring-security.yaml:69`), `security.AuthenticationPrincipal(th)` implemented; depends on generator/web adapter casting to `User`. |
| `AuthenticationFailureBadCredentialsEvent` & `AuthenticationSuccessEvent` (`@EventListener`) | `LoginAttemptService.java:55,76` | **Refused / Silently differs** | Event classes are unmodelled (translate-time refusal). Even if modelled, `ProviderManager` in `rt/security/provider.go` publishes **no authentication events**, so `LoginAttemptService` brute-force lockout would silently stop counting failed logins! |
| `spring.security.filter.dispatcher-types=request,error,forward,include` | `application.properties:198` | **Silently differs** | `ConfigurationFromBeans` ignores `env` (Section 5.1); `rt/security` neither implements configurable dispatcher-type filtering nor refuses non-default `dispatcher-types` (excluding `ASYNC` is explicitly needed in `reitti` for SSE streaming endpoints). |
| `server.servlet.session.cookie.same-site=lax` & `http-only=true` | `application.properties:7-8` | **Silently differs** (`rt/web`) | `rt/web/servlet.go:272` hardcodes `JSESSIONID=<id>; Path=/; HttpOnly` and **never emits `SameSite=Lax`** (weakening CSRF protection for `reitti`'s HTMX endpoints). |
| `server.forward-headers-strategy=framework` | `application.properties:5` | **Silently differs** (`rt/web`) | `rt/security` relies on the servlet container for `X-Forwarded-*` / `IsSecure()`; `rt/web` must implement `framework` strategy so redirects and `Secure` cookies match. |

### 8.2 Measured Comparison: Spring Security 7.1.2 (Boot 4.1.2) vs 7.0.2 (Boot 4.0.2) vs 7.2.0 (Boot 4.2.0)

Recorded real Spring Boot `4.1.2` (`spring-security-web`/`config`/`crypto` `7.1.2`, `spring-webmvc` `7.0.10`, `tomcat-embed-core` `11.0.27`) using:
1. The pack's own recorder (`rt/security/testdata/recorder` with `-PbootVersion=4.1.2`) across all 20 non-JDBC configurations (**963 exchanges** + filter chains), diffed against the committed `boot-4.0` (`4.0.2` / Security `7.0.2`) and `boot-4.2` (`4.2.0` / Security `7.2.0`) fixtures.
2. A new `reitti`-shaped configuration [`AdvReittiConfig.java`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/java/src/main/java/adv/config/AdvReittiConfig.java) ([`adv-reitti.txt`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/requests/adv-reitti.txt), **52 exchanges**: pre-setup `SetupFilter` redirect + `ERROR`-dispatch interaction, `formLogin`, `CookieCsrfTokenRepository.withHttpOnlyFalse()` + `CsrfTokenRequestAttributeHandler` + `CsrfCookieFilter`, `_csrf` form field & `X-XSRF-TOKEN` header, `HtmxAuthenticationEntryPoint`, `hasAnyRole`/`hasRole` boundaries, `logout().deleteCookies(...)`, and API/URL token CSRF exemptions) recorded on **all three** Boot 4 lines (`4.0.2`, `4.1.2`, `4.2.0`, saved under [`docs/reviews/rt-security/recordings/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/recordings)).
3. The 848-case password-encoder oracle (`adv-encoders.jsonl`) recorded on `4.0.2`, `4.1.2`, and `4.2.0`.

**Measured findings — Spring Security 7.1.2 sits between 7.0.2 and 7.2.0 (neither existing line matches it):**

| Behaviour (measured) | Boot 4.0.2 (Security 7.0.2, WebMVC 7.0.3, Tomcat 11.0.15) | **Boot 4.1.2 (Security 7.1.2, WebMVC 7.0.10, Tomcat 11.0.27)** | Boot 4.2.0 (Security 7.2.0, WebMVC 7.1.0, Tomcat 11.0.27) |
|---|---|---|---|
| **HTTP Basic `WWW-Authenticate` header** (192 exchanges across `anonymous`, `basic`, `chains*`, `handlers`, `headers`, `method`, `options`, `sessions`, `stateless`) | `Basic realm="Realm"` | **`Basic realm="Realm", charset="UTF-8"`** (matches **7.2**) | `Basic realm="Realm", charset="UTF-8"` |
| **Redirect `Location` header** (`adv-reitti`: 12 exchanges — `SetupFilter` `/setup`, `HtmxAuthenticationEntryPoint` `/login`, `formLogin` `/login?error` & `/`, `logout` `/login?logout`; maker suite: 6 exchanges in `default` & `extra`) | **Absolute** (`http://recorder.test/login`, `http://recorder.test/`) | **Absolute** (`http://recorder.test/login`, `http://recorder.test/`) (matches **7.0**) | **Relative** (`/login`, `/`, `/setup`, `/login?logout`) |
| **`ContentSecurityPolicyNonceGeneratingFilter`** (`headers.chains.txt` chains 3 & 6) | Absent | **Absent** (matches **7.0**) | Present before `HeaderWriterFilter` |
| **`OPTIONS` `Allow` & `Accept-Query`** (`adv-reitti.txt:174` + 4 exchanges in `basic`/`headers`) | `Allow: GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS` (no `Accept-Query`) | `Allow: GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS` (no `Accept-Query`; matches **7.0**) | Adds `QUERY` + `Accept-Query: ""` |
| **`Content-Length` on `/csrf` JSON responses** (20 exchanges in `csrf-cookie` & `options`) | Omitted (chunked) | **Explicit `Content-Length`** (matches **7.2**, Tomcat 11.0.27 / WebMVC 7.0.10) | Explicit `Content-Length` |
| **Password encoders (`adv-encoders`, 848 cases)** | Rejects empty password (`0/16` true) | **Rejects empty password (`0/16` true; 0 diffs vs 7.0 & 7.2)** | Rejects empty password (`0/16` true) |
| **`adv-reitti` filter chain (`adv-reitti.chains.txt`)** | Identical (19 filters) | **Identical (19 filters)** | Identical (19 filters) |
| **`adv-reitti` 52 exchanges total diffs** | **0 diffs vs 4.1.2** (no `httpBasic` in `reitti`) | Baseline | **13 diffs vs 4.1.2** (12 relative vs absolute `Location` + 1 `OPTIONS` `QUERY`) |

**Takeaway for implementing `"7.1"` in `rt/security` (judgement from measured table):** In [`configuration.go:45-49`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/configuration.go#L45-L49), `"7.1"` has `{line: "7.1", major: 7, factorAuthority: true, preflightWithoutConfigPasses: true, basicCharset: true, cspNonceFilter: false}` — i.e., `basicCharset` moved from 7.2 down to 7.1, while `cspNonceFilter` stays 7.2-only and redirects remain absolute on 7.1 (unlike 7.2's relative redirects).

---

## 9. Required Changes (to reach ACCEPT)

### A. Required to ACCEPT the current pack scope (all findings from Sections 3–7)

1. **Fix C1 (`PathPattern` `?` UTF-8 bypass):** In [`rt/security/pathpattern.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/pathpattern.go), match `elemSingleChar` by Java UTF-16 code units (or Unicode runes, matching Spring's `SingleCharWildcardedPathElement`), not UTF-8 bytes. Add regression fixtures for both `permitAll` and restrictive-before-`permitAll` `?` patterns with multi-byte UTF-8 paths.
2. **Fix C2 (Spring Security 7.0 `AbstractValidatingPasswordEncoder` semantics):**
   - Record `encoders.jsonl` on **Boot 4.0 (Spring Security 7.0)** and **Boot 4.2 (7.2)** in addition to Boot 3.5 (6.5).
   - Under `line().major >= 7`, match Spring Security 7's `AbstractValidatingPasswordEncoder` across all encoders (`matches` returns `false` for null or empty raw/encoded password; `encode(null)` returns `java.NullString`; `upgradeEncoding(null|"")` returns `false`).
   - Add an HTTP Basic empty-password fixture case and verify Boot 4.0 denies `401`.
3. **Fix O1 (`LogoutConfigurer.PermitAll()`):** Implement `PermitAll()` in [`rt/security/httpsecurity.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/httpsecurity.go) so it registers `permitAll` rules for `logoutUrl` and `logoutSuccessUrl` in `authorizeHttpRequests` as Spring Security does.
4. **Fix H1 (`X-Frame-Options` enforcement):** Have `XFrameOptionsHeaderWriter` in [`rt/security/dsl_headers.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/dsl_headers.go) call `response.SetHeader` unconditionally (and audit the other built-in header writers against Spring's source to ensure none use `ContainsHeader` where Spring overwrites).
5. **Fix silent acceptances:**
   - Refuse positive `MaxAge` at configuration/build time in `CookieCsrfTokenRepository.SetCookieMaxAge` (not only at request time).
   - Inspect `env` in `ConfigurationFromBeans` (or `NewConfiguration`) to refuse unsupported `spring.security.*` properties (`filter.order`, `filter.dispatcher-types`, `oauth2.*`, `saml2.*`) and `spring.mvc.pathmatch.matching-strategy=ant_path_matcher` at startup instead of silently ignoring `env`.
6. **Fix `packs/models/spring-security.yaml` & `rt/security/cors.go`:**
   - Fix `BCrypt.gensalt(I)` and `BCrypt.gensalt()` templates so `"$2a"` is not parsed as argument `$2` (e.g. add `security.BCryptGensaltDefault` / `security.BCryptGensaltRounds` helpers).
   - Change `CorsConfiguration.SetAllowedOriginPatterns` in [`rt/security/cors.go`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/cors.go) to return `*CorsConfiguration` (`return c`).
   - Model the concrete enum constants of `ReferrerPolicyHeaderWriter$ReferrerPolicy` and `XXssProtectionHeaderWriter$HeaderValue` (not `all_members: true`).
   - Model `HttpSecurity.requestCache` (`RequestCacheConfigurer`), `HeadersConfigurer`'s three `CrossOrigin*PolicyConfig` types and enums, and `HeadersConfigurer.addHeaderWriter`/`StaticHeadersWriter` — or remove them from the README's "Implemented" list.
   - Coordinate with `rt/web` to model `org.springframework.http.HttpMethod` constants so `requestMatchers(HttpMethod.*, ...)` translates.
   - Extend `TestProbeTranslatesAndBuilds` to cover these members so `CheckBuild` catches template and return-type mismatches automatically.
7. **Note on `rt/web` seam (coordinate with `rt/web`):** Fix `Path`, `Secure`, and `SameSite` on `JSESSIONID` in `rt/web/servlet.go`, Tomcat 11 `GET` error dispatch in `rt/web/app.go`, and propagation of the wrapped `HttpServletRequest` through `FilterHook`, then run Boot 4 configurations through `TestSecuritySeam`.

### B. Additional work required for the `reitti` pilot (Section 8)
1. **Add Spring Security `7.1` (`Boot 4.1.2`) support:** Record fixtures on Boot `4.1.2` (including `encoders.jsonl`) and add the `"7.1"` behaviour entry (`basicCharset: true`, `cspNonceFilter: false`, absolute redirects).
2. **Implement `formLogin`:** `FormLoginConfigurer` (`loginPage`, `successHandler`, default failure URL `/login?error`, `UsernamePasswordAuthenticationFilter`, `CsrfAuthenticationStrategy` token rotation on login, session fixation, and `AuthenticationSuccessHandler` interface + model entry).
3. **Implement `logout().deleteCookies(...)`:** Emit `Max-Age=0` / `Expires=Thu, 01 Jan 1970 00:00:10 GMT` cookie-clearing `Set-Cookie` headers matching Tomcat 11 (`JSESSIONID`, `remember-me`, `XSRF-TOKEN`) and remove the refusal.
4. **Complete model entries needed by `reitti`:**
   - `PathPatternRequestMatcher` (`withDefaults().matcher(...)`), `CsrfTokenRepository` methods (`saveToken`, `loadToken`, `generateToken`), `HttpSessionSecurityContextRepository.SPRING_SECURITY_CONTEXT_KEY`, `AbstractAuthenticationToken` `embed:`.
   - Coordinate with `rt/web` for `HttpMethod` constants and servlet API types (`Filter`, `FilterChain`, `ServletRequest`, `ServletResponse`, `HttpServletResponse`, `HttpSession`, `Cookie`, `HttpServletRequest.getCookies()`).
5. **Address `reitti`'s remaining security features (implement or explicit decision):**
   - `AuthenticationFailureBadCredentialsEvent` / `AuthenticationSuccessEvent` publishing in `ProviderManager` (required for `LoginAttemptService` brute-force lockout).
   - `rememberMe` (`TokenBasedRememberMeServices` / `SsoSafeTokenBasedRememberMeServices`) and optional `oauth2Login`/`oauth2Client`/`oidcLogout` branch in `SecurityConfig.java:218-225`.
   - `spring.security.filter.dispatcher-types` support (excluding `ASYNC` for SSE endpoints) and `server.servlet.session.cookie.same-site=lax` in `rt/web`.
