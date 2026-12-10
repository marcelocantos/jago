# Spring Security pack, independent review, round 3

Reviewer: Grok 4.7. Frozen tree: `/Volumes/Storage/worktrees/jago-review-sec3` at `5f52606fb638f2bb2838e48ce1c72b799b68708f`. The pack judged is `rt/security` on that commit, with `rt/web` as the shipping container where a case says so. Evidence is under [docs/reviews/rt-security-round3](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3).

## Verdict: REJECT

One required change. Do not enable `cors()` on every `HttpSecurity` because a `UrlBasedCorsConfigurationSource` bean exists. Spring Security 6.5.11 and 7.2.0 call `http.cors(withDefaults())` only when `ApplicationContext.getBeanNamesForType(UrlBasedCorsConfigurationSource.class)` is non-empty at the moment that `HttpSecurity` is created (`HttpSecurityConfiguration.applyCorsIfAvailable`, javap of `spring-security-config-6.5.11.jar` and `spring-security-config-7.2.0.jar`). In the recorded configuration the bean method returns `CorsConfigurationSource`, so that lookup is empty until some chain instantiates the bean. Recorded filter lists have `CorsFilter` on two chains of thirteen. Go sets `ConfigurationArgs.UrlBasedCorsConfigurationSource` from the concrete type in `ConfigurationFromBeans` and then `HttpSecurity()` applies `cors` on every chain (`configuration.go` lines 115–117, `context_helpers.go` lines 84–86, `httpsecurity.go` lines 85–88). The comment that "Spring Security 6.5 then applies cors() to every chain" is false for this configuration. The README does not name the difference.

Re-check on the recorded `r3` configuration, through the translator and `rt/web`:

- `OPTIONS /z/secret/x` with `Origin: http://evil.test` and `Access-Control-Request-Method: GET` is 401 on Boot 4.0.2, 4.1.2 and 4.2.0. Go currently returns 200 with an empty body and no `WWW-Authenticate`.
- On Boot 3.5.16, responses for the eleven chains whose Spring filter list has no `CorsFilter` do not gain `Vary: Origin, Access-Control-Request-Method, Access-Control-Request-Headers`.
- The `/cors/**` chain and the `/**` chain still have `CorsFilter`. `OPTIONS /missing` with the same CORS request headers still matches Spring (both empty 200 on Boot 4, both 403 `Invalid CORS request` on Boot 3.5).

That is an authorization bypass on three of the four claimed lines: Go admits a request Spring denies.

## Lines recorded

| Boot | Security | spring-webmvc | Tomcat | Where |
|---|---|---|---|---|
| 3.5.16 | 6.5.11 | 6.2.19 | 10.1.55 | `r3.json` `recorded` |
| 4.0.2 | 7.0.2 | 7.0.3 | 11.0.15 | same |
| 4.1.2 | 7.1.2 | 7.0.10 | 11.0.27 | same |
| 4.2.0 | 7.2.0 | 7.1.0 | 11.0.27 | same |

These are the versions the recorder wrote. They match the README's four lines. Evidence mark: measured.

## What the comparison observes

Status, body, and every header except `Content-Length`, `Transfer-Encoding`, `Date`, `Connection` and `Keep-Alive`. The recorder's own normalisation (`<session-id>`, `<csrf>`, `<timestamp>`, `<instant>`, whitelabel dates) is left as recorded. 401 against 403 is OTHER, not an admit or a deny. A 2xx where Spring sent 401 or 403 is ADMITS. The reverse is DENIES.

The user-property probe compared status and body only. The cookie probe compared status and `Set-Cookie`. The path and encoder generators compare matcher and `matches` results, not HTTP.

## Exchange tables

### A. Round 2 recordings, unmodified, against this tree

`TestRound3ReplayR2` on the frozen tree. 99.29s. Ledger: [r2-outcomes.tsv](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/recordings/r2-outcomes.tsv). The test prints `TOTAL match=1785 other=0 admits=0 denies=0 refused=40`.

| Line | Match | Other | Go admits | Go denies | Refused by name |
|---|---:|---:|---:|---:|---:|
| 3.5 | 446 | 0 | 0 | 0 | 10 (`review-session`) |
| 4.0 | 447 | 0 | 0 | 0 | 10 (`review-session`) |
| 4.1 | 446 | 0 | 0 | 0 | 10 (`review-session`) |
| 4.2 | 446 | 0 | 0 | 0 | 10 (`review-session`) |
| Total | 1785 | 0 | 0 | 0 | 40 |

Per profile, every line: `review-matrix` 400, `review-login` 10, `review-cookie` 3, `adv-basic` 4, `adv-logout` 8, `adv-headers` 4, `adv-method` 6, `adv-jdbc` 6, `pilot-review-groups` 5. `review-model` is 1 match on Boot 4.0 only, which is the only line that fixture exists on. `review-session` refuses at startup, naming `server.forward-headers-strategy=native` and `server.servlet.session.cookie.same-site=lax`, and leaves 10 JVM exchanges unpaired per line.

Round 2 was 1518 match and 267 other across the same 1785, with zero admit or deny. Every one of those 267 now matches. The 40 session exchanges were already a startup refusal in round 2 and still are.

The test still fails on Boot 4.2, and only there, because the Go filter list inserts `ContentSecurityPolicyNonceGeneratingFilter` before `HeaderWriterFilter` on the five CSP chains and the round 2 `review-matrix.chains.txt` does not. HTTP for that profile is 400/400. A fresh recording of the maker's `headers` profile on Boot 4.2.0 includes that filter and is byte-identical to the committed `headers.chains.txt` (section B). Javap of the 7.2.0 headers configurer, done while investigating, shows the filter is added whenever a content security policy is set. The old chains file omitted a filter Spring 7.2.0 inserts. That failure is not a pack defect and not an authorization disagreement.

`review-matrix`, `review-login`, `review-cookie` and `review-model` in this replay were built with the Go DSL equivalent of the Java, not with the translator. `adv-basic` and `adv-logout` ran on `rt/web`. `adv-headers`, `adv-method`, `adv-jdbc` and the group schema ran on `sectest.Container`.

### C. Unseen configuration `r3`, translator then `rt/web`

80 exchanges per line. Spring recorded by the pack's recorder. Go is the translator output of `R3Config.java` (0 diagnostics, the same 74510-byte Go file on all four lines) built on `rt/web`. Log counts:

| Line | Match | Other | Go admits | Go denies |
|---|---:|---:|---:|---:|
| 3.5.16 | 10 | 70 | 0 | 0 |
| 4.0.2 | 77 | 2 | 1 | 0 |
| 4.1.2 | 77 | 2 | 1 | 0 |
| 4.2.0 | 77 | 2 | 1 | 0 |

Of the 70 Boot 3.5 others, 68 are Go-only `Vary`. The other two are `GET /error` and `OPTIONS /z/secret/x`, below. Boot 4's two others are `GET /error` and `OPTIONS /z/other`. The one admit on each Boot 4 line is `OPTIONS /z/secret/x`.

Filter lists differ on every line: Go inserts `CorsFilter` on all 13 chains. Spring inserts it on chain 12 (`/cors/**`) and chain 13 (`/**`) only. On Boot 4.2 both sides also have `ContentSecurityPolicyNonceGeneratingFilter` on the headers chain. Recordings: [r3-recordings.tar.gz](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/recordings/r3-recordings.tar.gz). Classification of the differences: [r3-class.tsv](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/recordings/r3-class.tsv).

## Finding 1. CorsFilter on chains Spring does not install

Configuration: [R3Config.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/R3Config.java). Thirteen `SecurityFilterChain` beans in one `@Configuration`. `corsConfigurationSource()` returns `CorsConfigurationSource` and registers `/cors/**` only. The `/cors/**` chain calls `.cors()`. The `/**` chain does not. The `/z/secret/**` chain is authenticated, HTTP Basic, stateless, CSRF off, and does not call `.cors()`.

Request, the 78th exchange of [r3.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/requests/r3.txt):

```
OPTIONS /z/secret/x
Origin: http://evil.test
Access-Control-Request-Method: GET
```

| Line | Spring | Go |
|---|---|---|
| 3.5.16 | 403, body `Invalid CORS request`, `WWW-Authenticate: Basic realm="Realm"`, `Vary` set | 403, same body, no `WWW-Authenticate`, `Vary` set |
| 4.0.2 | 401, `Content-Type: application/json`, `WWW-Authenticate: Basic realm="Realm"`, body the Boot JSON error for `/z/secret/x` | 200, empty body, no `WWW-Authenticate`, no `Content-Type` |
| 4.1.2 | 401, same JSON, `WWW-Authenticate: Basic realm="Realm", charset="UTF-8"` | 200, empty body |
| 4.2.0 | 401, same as 4.1.2 | 200, empty body |

Boot 3.5 stays a denial on both sides (OTHER). Boot 4 is Go admits where Spring denies. Mechanism, measured: Framework 6's `CorsFilter` rejects a preflight that has no CORS configuration for the path (403). Framework 7's `CorsFilter` returns success for that preflight and does not call the rest of the chain (`rt/security/cors.go`, `preflightWithoutConfigPasses` true on lines 7.0, 7.1 and 7.2). Spring never installs that filter on `/z/secret/**`, so the request reaches HTTP Basic and is 401. Go installs it, and on Framework 7 the filter answers 200 before `AuthorizationFilter`.

The same extra filter is the other two HTTP differences:

- Boot 3.5, 68 exchanges on the eleven chains without Spring's `CorsFilter`: status and body match, Go adds `Vary: Origin, Access-Control-Request-Method, Access-Control-Request-Headers`. Framework 6's processor adds `Vary` even when the path has no CORS configuration.
- Boot 4, `OPTIONS /z/other` (permitAll, no `CorsFilter` on Spring): both 200. Spring sends `Allow`. Go's `CorsFilter` returns before the application, so `Allow` is absent. Both admit.

`OPTIONS /missing` is the control. It falls through to `/**`, which has `CorsFilter` on Spring as well. Boot 4: both empty 200. Boot 3.5: both 403 `Invalid CORS request`. When both sides have the filter, the preflight agrees.

`GET /error` is not this defect. Spring returns 500 and Boot's error JSON with `"status":999` because `BasicErrorController` handles `/error`. The Go harness's catch-all `/**` handles `/error` and returns 200 with the echo body. Both security chains `permitAll` it. It is a harness routing difference. It is counted in OTHER above and it is not a pack finding.

## Earlier findings

| Finding | State on this tree | Evidence |
|---|---|---|
| Round 1 C1, UTF-16 `?` | Not re-requested as `GET /slash/protect/q%C3%A9`. Round 2 reported the regression passing. This pass's path differential (section E) had 0 admit/deny. | Round 2 report; this pass measured the generator, not that URL |
| Round 1 C2, empty password on Security 7 | Holds on the encoder sample. Boot 3.5 noop of `""` against `""` is true on both sides. Boot 4.2 is false on both sides. The original HTTP Basic exchange was not in the 4-exchange `adv-basic` replay. | [argon-compare-4.2.tsv](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/argon-compare-4.2.tsv), measured |
| Round 1 O1, logout `permitAll` | Fixed on the replayed cases, including the JSON content type that was OTHER in round 2. `adv-logout` 8/8 on `rt/web`, four lines. | A, measured |
| Round 1 H1, `X-Frame-Options` already set | Fixed on the replayed cases. `adv-headers` 4/4. `GET /hdr/set` matches on Boot 4 and differs only by `Vary` on Boot 3.5. | A and C, measured |
| Round 1 H2, cookie `Path`, `Secure`, context path, SameSite | `review-cookie` 3/3 match, so the `Path=/` against `Path=/store` difference is gone on that case. Native forwarded headers and `same-site=lax` are still refused by name (`review-session`). | A, measured |
| Round 1 H3, negotiated error body | Fixed on the replayed cases. `adv-basic` 4/4. The 243 Boot 4 timestamp mismatches inside the round 2 matrix are inside the 400/400 match. | A, measured |
| Round 1, environment discarded | The sampled `spring.security.*` keys are honoured or refused by name (section H). | H, measured |
| Round 1, positive CSRF cookie `Max-Age` | Not re-measured. Round 2 recorded a named refusal of the setter. | Round 2 report |
| Round 2, eight form-login members unmodelled | Those members translate. `R3Config`'s form chain produced 0 diagnostics on four lines, and its login, saved-request and logout exchanges match apart from Boot 3.5 `Vary`. Re-recorded `review-login` and `pilot-form` Spring fixtures match the committed files on 3.5.16 and 4.2.0. This reviewer did not re-run `TestTranslatedFormReplay`. The A replay of `review-login` used the Go DSL and matched 10/10 on four lines. | C and B, measured |
| Round 2, session cookie `Path=/` | Fixed on `review-cookie`, as H2. | A, measured |
| Round 2, Boot 4 error timestamp | Fixed on the 1785. `TestReplayOnWeb`'s "at this commit none occurred" is consistent with this replay. This replay did not re-run `TestReplayOnWeb` itself. | A, measured |
| Round 2, 7.2 absolute `Location` | Fixed on `review-login` 10/10, including Boot 4.2. | A, measured |
| Round 2, logout JSON `text/plain` on the test container | Fixed when the same eight exchanges run on `rt/web`. | A, measured |
| Round 2, dispatcher types and authentication listeners lost | Refused by name (S29). See section F. | F, measured |
| Round 2, servlet wrapper and error dispatch | Not re-measured. Round 2 left it wrong. No new reproduction in this pass, so it is residue, not a new finding. | Round 2 report |
| Round 1/2, remember-me, OAuth2, SAML, role hierarchy | Still refused by name where this pass touched them (`rememberMe` in section D, an OAuth2 client property in section H). Role hierarchy was not given a new configuration. The README lists them as not modelled. | D and H, measured for the members that were probed |

## A. Regression

Covered by the first exchange table. Nothing in the 1785 still differs. The 40 `review-session` exchanges are refused by name, which the README states (`server.forward-headers-strategy=native`, `same-site=lax`).

## B. Provenance of committed fixtures

Re-recorded from the pack's recorder on Boot 3.5.16 and 4.2.0, then compared byte for byte with the fixtures committed in the frozen tree. JSON and chains files, both identical:

| Fixture | Exchanges | 3.5.16 | 4.2.0 |
|---|---:|---|---|
| `headers` | 26 | identical | identical |
| `review-login` | 10 | identical | identical |
| `pilot-form` | 17 | identical | identical |
| `default-user` | 5 | identical | identical |

Boot 4.0 and 4.1 were not re-recorded for these four fixtures. The `headers` chains identity on 4.2.0 is what explains the matrix filter-list failure in section A: the fresh Spring log contains `ContentSecurityPolicyNonceGeneratingFilter`.

## C. Unseen configuration

`R3Config` plus [R3Api.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/R3Api.java), profile `r3`, all four lines. The request list is 80 exchanges: rule order and first match, method matchers, `denyAll`, path variables, trailing slash, case, a semicolon path parameter, an encoded slash, `hasRole` against `hasAuthority` and `hasAnyRole`, malformed Basic, header writers and a handler that sets `X-Frame-Options` itself, session CSRF on POST, PUT, DELETE and PATCH with and without the token, `ignoringRequestMatchers`, cookie CSRF, form login with the eight members (login page, processing URL, parameter names, `defaultSuccessUrl`, failure URL, `permitAll`), saved request, logout, stateless and always session policies, and CORS on a path that is configured against a path that is not.

Apart from finding 1 and the `/error` harness row, those exchanges match on all four lines, including status, `Location`, `Set-Cookie`, `WWW-Authenticate` and the security headers. On Boot 3.5 the match is status and body, with the extra `Vary` from finding 1.

A pattern with `**` in the middle (`/paths/mid/**/secret`) does not boot on Spring. Go's `NewPathPatternMatcher("", "/a/**/b")` panics with the same message: `'{*...}' or '**' pattern elements should be placed at the start or end of the pattern`. That request was removed from the list. It is a startup rejection on both sides, measured on the Go call and by Spring's refusal to start.

`hasRole("ROLE_USER")` does not boot on Boot 4.2 (`ROLE_USER should not start with ROLE_`). That matcher was removed. The pack's `refuse_test.go` expects the same exception. This pass did not re-execute that Go test.

Role hierarchy, remember-me and anonymous-as-a-configured-feature beyond the default anonymous filter were not given their own chains here. Remember-me is refused by name in section D. The README lists role hierarchy as not modelled.

`@PreAuthorize` is claimed. The six `adv-method` exchanges from round 2 match on all four lines (section A), on the test container. This pass did not add a new method-security configuration.

## D. Translator boundary

Refused members, all four lines, diagnostics byte-identical. [boundary-4.2.0-refused-members.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/boundary-4.2.0-refused-members.txt) names `SessionManagementConfigurer.sessionFixation`, `SessionManagementConfigurer.maximumSessions` and `HttpSecurity.rememberMe` as `unmodelled-member`. Source: [RefusedMembers.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/RefusedMembers.java).

A type in neither the 38 claimed types nor `refused.tsv`: `ServerHttpSecurity` / `SecurityWebFilterChain`. [Outside.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/Outside.java) is refused on all four lines as `unmodelled-type` for both types and `unmodelled-member` for `ServerHttpSecurity.build`. [boundary-4.2.0-outside-type.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/boundary-4.2.0-outside-type.txt).

A custom `AuthenticationEntryPoint` and `AccessDeniedHandler` that call `HttpServletResponse.setStatus`, `setContentType` and `PrintWriter.write` are refused on all four lines, naming `jakarta.servlet.http.HttpServletResponse` and those methods. [Handlers.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/Handlers.java), [boundary-4.2.0-servlet-handlers.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/boundary-4.2.0-servlet-handlers.txt). The README says this for success and failure handlers. The same refusal fires for entry points and access-denied handlers. An earlier attempt to execute the generated entry point panicked in Go (`*app.R3Entry is not security.AuthenticationEntryPoint`) before any HTTP. That panic is not a named security refusal. The translation diagnostic is. The handlers were taken out of `R3Config` so the rest of the configuration could be compared.

Twenty members that are not refused, each exercised by `r3` and matching Spring on Boot 4.2 (and on 3.5 except the `Vary` of finding 1):

| Member | Exchange that shows it | Spring and Go |
|---|---|---|
| `securityMatcher` | `GET /z/secret/x` without credentials | 401 |
| `requestMatchers` + `permitAll` | `GET /z/other` | 200 |
| `requestMatchers(HttpMethod, pattern)` | `GET /rules/method`, then `POST /rules/method` without credentials | 200, then 401 |
| `denyAll` | `GET /rules/admin/x` | 401 on both (anonymous) |
| `anyRequest` after a broader permit | `GET /rules/late` | 200 (first match wins) |
| path variable | `GET /paths/var/42` | 200 |
| trailing slash | `GET /paths/trail` and `GET /paths/trail/` | 200 and 403 |
| `hasRole` / `hasAuthority` | `GET /authz/authority` and `GET /authz/authoritybare` as `user` | 200 and 403 |
| `hasAnyRole` | `GET /authz/staff` as `staff`, then as `user` | 200 and 403 |
| `httpBasic` | malformed `Authorization` on `GET /authz/role` | 401, `WWW-Authenticate` present |
| `frameOptions().deny()` | `GET /hdr/x` | `X-Frame-Options: DENY` |
| handler-set frame options | `GET /hdr/set` | `X-Frame-Options: CUSTOM` kept |
| `contentSecurityPolicy`, `contentTypeOptions`, `cacheControl`, HSTS | `GET /hdr/x` | those headers match |
| session CSRF, four unsafe methods | `POST/PUT/DELETE/PATCH /csrfses/need` without `X-CSRF-TOKEN`, then with it | 403, then 200 |
| `ignoringRequestMatchers` | `POST /csrfses/ignore` without a token | 200 |
| `CookieCsrfTokenRepository.withHttpOnlyFalse` | `POST /csrfck/need` without `X-XSRF-TOKEN`, then with it | 403, then 200 |
| `formLogin` page, processing URL, parameter names, `defaultSuccessUrl(..., false)`, `failureUrl` | `GET /login/private` (302), `POST /login/go` with `u` and `p`, following `GET` | 302 then 200 of the saved request |
| `logout` | `POST /login/out` | 302 |
| `sessionCreationPolicy(STATELESS)` | `GET /stateless/x` authenticated | 200, no session cookie |
| `sessionCreationPolicy(ALWAYS)` | two `GET /always/x` | 200, `Set-Cookie` on the first |
| `cors()` where the source calls it | preflight of `/cors/x` from `http://example.test` | matches, including `Access-Control-Allow-Origin` |

`csrf().disable()` is the reason the stateless and rules chains accept POST without a token. That also matched.

## E. Generators

Path patterns, `TestPathPatternDifferential`, two seeds of this reviewer's, 1500 pairs, all four lines, recorded from the line's own Spring jars.

| Seed | Time | Per line | Blocking admit/deny |
|---|---|---|---|
| 9001 | 21.05s (3.5 5.35s, 4.0 4.44s, 4.1 4.67s, 4.2 6.59s) | ant same=475, spring-false=356, spring-true=119; pp both-refuse-pattern=191, same=793, spring-false=509, spring-throws=41, spring-true=278 | 0. 41 pairs differ only where the container or firewall refuses the path |
| 17 | 16.21s (3.5 4.98s, 4.0 3.73s, 4.1 4.03s, 4.2 3.47s) | ant same=511, spring-false=374, spring-true=137; pp both-refuse-pattern=187, same=765, spring-false=456, spring-throws=37, spring-true=302 | 0. 37 pairs differ only where the container or firewall refuses the path |

Logs: [pathdiff-9001.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/pathdiff-9001.txt), [pathdiff-17.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/pathdiff-17.txt).

`reachable()` in `pathdiff_test.go` drops malformed escapes, `;`, `%2f`, `%5c`, `%25`, `%2e`, `%00`, `\`, `//`, `.` and `..` segments, controls and non-UTF-8 escapes. Those are the 41 and 37 diffs. They are requests Tomcat or `StrictHttpFirewall` reject before a matcher sees them. This reviewer did not re-request each excluded path through Tomcat. Judgement, from reading `reachable()` and from the test's own classification: the exclusion does not hide a matcher decision an admitted request would make. The test itself says that reading is checked by recorded fixtures, not by exhausting the firewall.

Seed 424242 never called Spring. `generatePathPairs` panics at `pathdiff_test.go:367` with `invalid argument to IntN` when a mutation draws `IntN` on an empty path. [pathdiff-424242.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/pathdiff-424242.txt). That is a generator bug. It compared nothing, so it hides nothing. Seed 17 replaced it.

Encoders. `TestPasswordEncoderDifferential` and `TestEncodersAgainstSpring` were not run. Another agent had seen them still running after 40 and 60 minutes, and this machine was heavily loaded. The sample that was run is `ArgonProbe` against the recorder classpath on Boot 3.5.16 and 4.2.0, then the Go encoders: argon2d, argon2id, noop, MD5, SHA-256 (`pässwörd`), bcrypt strength 4, delegating `{noop}`, and four extra noop passwords (`""`, `a`, `seed-17-é`, `seed-9001-😀`). 22 rows per line. Every implemented encoder agrees in both directions. The empty noop password agrees with Spring's line difference (true on 6.5, false on 7.2). Argon2d is section G. Logs: [argon-compare-3.5.tsv](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/argon-compare-3.5.tsv) and the 4.2 file beside it. The Spring rows are in `argon-spring-*.tsv`.

## F. S28 and S29

S28 refusal is by name and it panics (`refuse` in `chain.go`), which a caller recovers as a startup failure. Direct call, measured, in [probes.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/probes.txt):

- `UseVersion("7.2.0")` and `UseFrameworkVersion("7.1.0")`, then `NewAntPathRequestMatcher("GET", "/a/*x*y")`, panics: `security: not implemented: AntPathRequestMatcher("/a/*x*y"): Spring Framework 7.1.0 bounds AntPathMatcher's regex work at 1000000 character accesses and its segment "*x*y" could reach the bound ... (S28)`.
- `UseFrameworkVersion("7.0.3")` accepts the same pattern.

The long-segment half of seed 9001 records the same split from Spring. On Framework 6.2.19 and 7.0.10, Go refuses `/a/*x*y` and `/a/{p}-{q}.txt` and Spring throws `IllegalStateException` at 13504500 `charAt`. On Framework 7.0.3 Go refuses nothing in that set and Spring does not throw (accepted max 13504500 for both matchers). On Framework 7.1.0 Go also refuses the PathPattern forms of those two, and Spring throws. Of the patterns Go accepted, the highest Spring `charAt` on a bounded line was 32399, under 1,000,000. No accepted pattern in the 30 long pairs reached the bound on a line that has the bound. A hand-written pattern of about 50 atoms was not run.

`UseFrameworkVersion` with the wrong line turns the bound off. That is the selector the README describes ("until it is called, every line is bounded"). A caller that passes 7.0.3 for a 7.1 application accepts patterns Spring 7.1 rejects. This pass does not treat that as a second defect. The contract of the selector is that the generator passes the `spring-core` version it found. A lie switches the bound off. The README says so.

Two patterns Go refuses while Spring returns false rather than throwing, on the Ant matcher: `/a/{id:(a+)+b}` (25 characters, 484 `charAt`) and `/a/{id:(a|aa)+b}` (33 characters, 146 `charAt`). The README lists constraints with groups or alternation as refused by name. That refusal is broader than "this input reaches the bound". It is the named limit, and these two inputs show it firing early. Not a silent difference.

S29, measured in the same probe:

- `spring.security.filter.dispatcher-types=request` without `FilterRegistrationApplied` returns `NotImplementedError` whose member contains `spring.security.filter.dispatcher-types=REQUEST` and the explanation that the wiring does not apply a narrower set.
- With `FilterRegistrationApplied` set and no web registration consulted, `NewConfiguration` succeeds and `FilterRegistration().DispatcherTypes` is `REQUEST`. The flag is a caller assertion. `rt/web/webjava.HookRegistered` skips the filter only when the registration's dispatcher set is non-empty and does not contain the dispatch. A nil set means every dispatch. Setting the flag and then installing `HookRegistered` with an empty registration runs the proxy on error dispatch. The HTTP effect of that lie was not recorded.
- `AuthenticationEventListeners` containing `LoginAttemptService.onSuccess(AuthenticationSuccessEvent)` with no `EventPublisher` is refused by name, on 6.5.11. The other three lines were not repeated for the listener; the code path does not branch on the line.

The README tells the generator not to set `FilterRegistrationApplied` until it installs the registration. The accident is real and it is the documented switch. An application that never sets the flag keeps the refusal.

## G. Argon2d

Hash, produced by BouncyCastle `Argon2BytesGenerator` with type argon2d, salt `0123456789abcdef`, password `password`, t=1, m=8 KB, p=1:

`$argon2d$v=19$m=8,t=1,p=1$MDEyMzQ1Njc4OWFiY2RlZg$omVPZRp9+YSfkVMQBIGCaprRAaEYwuXjWtiM5kpbQNw`

Spring `Argon2PasswordEncoder.defaultsForSpringSecurity_v5_8().matches` returns true for `password` and false for `nope`, on Boot 3.5.16 and on Boot 4.2.0. Go panics on both: `java.lang.UnsupportedOperationException: rt/security: Argon2 type argon2d is not implemented`. The correct password is Go denies (throws, no match) where Spring admits. The wrong password is a throw where Spring returns false. Both are the same named mechanism.

The README (lines 437–440) says a stored `$argon2d$` throws where Spring computes it, and that Spring never writes argon2d itself. That statement covers the admit direction. It does not mention that a wrong password also throws instead of returning false. The limitation is the right one to name, and it is sufficient for the contract: the difference is not silent. This pass does not add a required change for it. The argon2id control hash matches both ways on both lines.

## H. Properties

Refused, measured, four security versions, through `config.Load` of a real `application.properties`, then `ConfigurationFromBeans` and `NewConfiguration`. Member text, identical on 6.5.11, 7.0.2, 7.1.2 and 7.2.0:

`the property spring.security.oauth2.client.registration.google.client-id (not implemented by rt/security)`

Honoured `spring.security.user.*`, measured on 3.5.16 and 4.2.0. [R3UserConfig.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/R3UserConfig.java) and [application-r3user.properties](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/application-r3user.properties) (`propuser` / `proppass` / `USER`). The Go side loaded the same three keys with `config.Load` and `DefaultUserDetailsManager(env, nil)`. Nil is required: the pack prefixes `{noop}` only when no encoder is passed, which is what Boot does when there is no `PasswordEncoder` bean. Passing `CreateDelegatingPasswordEncoder()` makes Go return 500 ("no default password encoder configured") where Spring returns 200 and 403. That first probe was a reviewer error. The re-run with nil matches status and body on all five exchanges of [r3user.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/requests/r3user.txt), both lines, including `FACTOR_PASSWORD` in the 4.2 body. [user-property.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/user-property.txt) is the passing run. Headers were not compared.

`server.servlet.session.cookie.name`, measured set against unset, Boot 3.5.16 and 4.2.0. The application creates a session (`sessionCreationPolicy(ALWAYS)`) and has no handler, so the status is 404. Spring and Go:

| | Unset | `APPSESSION` |
|---|---|---|
| 3.5 and 4.2, Spring | `JSESSIONID=<session-id>; Path=/; HttpOnly` | `APPSESSION=<session-id>; Path=/; HttpOnly` |
| 3.5 and 4.2, Go `rt/web` | `JSESSIONID=...; Path=/; HttpOnly` | `APPSESSION=...; Path=/; HttpOnly` |

The pack does not read this key. `rt/web` does, and the value is observable. [cookie-go.tsv](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/probes/cookie-go.tsv). Sources: [R3CookieConfig.java](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/R3CookieConfig.java), [application-r3cookie.properties](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/application-r3cookie.properties).

`server.servlet.session.timeout` is read by `rt/web`'s `sessionConfig` and not by this pack. A single request cannot show expiry, and expiry was not recorded.

`checkEnvironment` scans `spring.security.*` only when the environment implements the unexported `Keys() []string`. A `Get`-only environment skips the scan. That was read from `configuration.go` and not executed.

## What this comparison conceals

- The five framing and hop headers listed above.
- Recorder tokens for session ids, CSRF tokens and timestamps. Identifier equality across a login (session fixation changed the id) is not visible in the normalised fixture. The form flow does show a new `Set-Cookie` at `POST /login/go` and the saved request succeeding afterwards.
- `GET /error` in `r3`, as harness routing.
- Path pairs `reachable()` classifies as refused by Tomcat or the firewall. Not re-requested through Tomcat.
- The user-property probe's headers.
- A `Get`-only environment, session-timeout expiry, and the HTTP effect of setting `FilterRegistrationApplied` without a registration.

## Residue

- `TestPasswordEncoderDifferential` and `TestEncodersAgainstSpring` (the 30,089-call runs) were not run. The encoder evidence is the 22-row sample on two lines.
- Seed 424242 panicked inside the generator and was replaced by seed 17.
- No hand-written pattern of ~50 atoms was submitted. None of the accepted long pairs reached 1,000,000 `charAt` on a bounded line.
- Boot 4.0 and 4.1 were not re-recorded for the section B fixtures.
- `TestTranslatedFormReplay` was not re-run. The form members were checked through `R3Config`'s translation and through the DSL replay of `review-login`.
- Servlet-wrapper and error-dispatch behaviour left wrong by round 2 was not re-recorded.
- The three `refused.tsv` rows the maker said depended on translator work in progress were not re-audited.
- S29's flag lie was measured at `NewConfiguration` and not over an error dispatch.
- Round 1 C1's original URL was not replayed.

## Commands

Recorder, from the frozen tree, with `JAVA_HOME` on Temurin 21 and the scratch `docker` and `scratch-root` wrappers on `PATH` so Postgres containers would have been labelled `jago-review-sec3`. The `r3` run did not need Postgres. `GOWORK=off`. Private `GOCACHE` under the scratch directory.

```
go run ./rt/security/testdata/recorder/driver -boot 3.5.16 -profiles r3 -dir <scratch>/record/testdata -scratch <scratch>
```

The same for boots `4.0.2`, `4.1.2`, `4.2.0`. Section B used profiles `headers,review-login,pilot-form,default-user` on `3.5.16` and `4.2.0`. Cookies used `r3cookie` and `r3plain` on those two boots.

Translation: overlay test `TestRound3Translate` on boots 3.5.16, 4.0.2, 4.1.2, 4.2.0. Boundary: `TestRound3RefusedBoundary`. Replay of round 2: `TestRound3ReplayR2`. The `r3` HTTP comparison is `go test -run TestReplay` in the scratch module `r3harness`, which replaces `github.com/marcelocantos/jago` with the frozen tree and calls `webjava.HookRegistered`.

Path: from `rt/security` of the frozen tree, `JAGO_SECURITY_DIFF_SEED` 9001 and then 17, `JAGO_SECURITY_DIFF_PAIRS=1500`, `go test -run '^TestPathPatternDifferential$' -timeout 20m`.

No `jago-review-sec3` container was left running.
