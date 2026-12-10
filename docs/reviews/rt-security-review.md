# Independent Review of `rt/security`

- **Reviewer:** Gemini 4 Neon (independent of maker, Claude Fable 5.2)
- **Date:** 2026-12-10
- **Scope:** [`rt/security`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security), [`packs/models/spring-security.yaml`](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-security.yaml), and the servlet seam in [`rt/web`](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web)
- **Supporting artefacts:** [`docs/reviews/rt-security/`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security) (Java configurations, request lists, Spring Boot 3.5.16 & 4.0.2 recordings, PostgreSQL schema/data, Go recorder/verifier, translator probes, and [`commands.txt`](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security/commands.txt))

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

## 8. Required Changes (to reach ACCEPT)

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
7. **Note on `rt/web` seam (coordinate with `rt/web`):** Fix `Path` & `Secure` on `JSESSIONID` in `rt/web/servlet.go`, Tomcat 11 `GET` error dispatch in `rt/web/app.go`, and propagation of the wrapped `HttpServletRequest` through `FilterHook`, then run `pilot` (Boot 4.0) through `TestSecuritySeam`.
