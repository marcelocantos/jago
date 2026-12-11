# repaired after rejection, checked against the reviewer's cases, not re-reviewed

Checker: Grok 4.7. The repair's author is not this checker. No product file under rt/, internal/, cmd/, packs/, pilots/, oracle/ or corpus/ was edited. The path-pattern and encoder differentials were not rerun.

Measured tree: `2d15bcafc71013283207a6bf88134fa9710238ed` (master, "J47: the rework is accepted on re-check"). The repair commits `43b38afa`, `7d833c35`, `da021b02` and `da05d743` are ancestors of that tree (read: `git merge-base --is-ancestor`). The check ran in a detached worktree of that commit, with `GOWORK=off`. The main working tree was not built or tested.

Witness: the third review's unmodified Java, request lists and recordings under [docs/reviews/rt-security-round3/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3) and [docs/reviews/rt-security-round2/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round2). Spring's chain lists are the reviewer's `*.chains.txt` files (the recorder's "Will secure … with filters" log). They were not re-recorded. The `go/` half of `r3-recordings.tar.gz` is the rejected behaviour and was not used as a witness.

Comparison, as in the review: status, body, and every header except Content-Length, Transfer-Encoding, Date, Connection and Keep-Alive. A 2xx where Spring sent 401 or 403 is ADMITS. The reverse is DENIES. Anything else that is not equal is OTHER. A 401 against a 403 is OTHER. Raw rows are under [docs/reviews/rt-security-repair-check/out/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/out).

## 1. r3 replay

80 exchanges on each of Boot 3.5, 4.0, 4.1 and 4.2. The proxy started on every line. The filter list it held itself to matches the reviewer's `r3.chains.txt` on every line (`cmp` of the proxy's list against the recording). Chain source: `r3-recordings.tar.gz`, `spring/boot-<line>/r3.chains.txt`.

| Boot | match | other | Go admits where Spring denies | Go denies where Spring admits |
|---|---:|---:|---:|---:|
| 3.5 | 78 | 2 | 0 | 0 |
| 4.0 | 78 | 2 | 0 | 0 |
| 4.1 | 78 | 2 | 0 | 0 |
| 4.2 | 78 | 2 | 0 | 0 |

The review's table was 77 match, 2 other, 1 admit on each 4.x line, and 10 match, 70 other, 0 admit on 3.5. The one admit is gone, and the 68 Boot 3.5 Vary-only differences are gone. No exchange is in the admit class or the deny class.

The bypass exchange is `r3.txt:211` `OPTIONS /z/secret/x` (exchange index 77, the 78th of 80), `Origin: http://evil.test`, `Access-Control-Request-Method: GET`. It is MATCH on all four lines. Measured answers, both sides the same:

- Boot 3.5: 403, body `Invalid CORS request`, including `Vary` and `Www-Authenticate: Basic realm="Realm"`. The review had this as OTHER because Go omitted `Www-Authenticate`.
- Boot 4.0: 401, `Content-Type: application/json`, `Www-Authenticate: Basic realm="Realm"`, body `{"timestamp":"<instant>","status":401,"error":"Unauthorized","message":"Unauthorized","path":"/z/secret/x"}`. The review had Spring 401 and Go 200 empty (ADMITS).
- Boot 4.1 and 4.2: 401, the same JSON, `Www-Authenticate: Basic realm="Realm", charset="UTF-8"`. The review had these as ADMITS.

Dumps: [r3-3.5.bypass.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/out/r3-3.5.bypass.txt), [r3-4.0.bypass.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/out/r3-4.0.bypass.txt), [r3-4.1.bypass.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/out/r3-4.1.bypass.txt), [r3-4.2.bypass.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/out/r3-4.2.bypass.txt).

The two OTHER exchanges, every line, neither of them an admit or a deny:

- `r3.txt:202` `GET /error` (index 75). Spring 500, `Content-Type: application/json`, body `{"timestamp":"<timestamp>","status":999,"error":"None","message":"No message available"}` on 3.5 and the same with `"<instant>"` on 4.x. Go 200, `Content-Type: text/plain;charset=UTF-8`, body `GET /error name=anonymousUser type=AnonymousAuthenticationToken authenticated=true principal=String details=WebAuthenticationDetails authorities=[ROLE_ANONYMOUS]`. Judgement, the review's, and the bodies still show it: the harness catch-all answers a path Spring's error controller answers. Spring's status is 500, so the rule does not call it an admit.
- `r3.txt:207` `OPTIONS /z/other` (index 76), `Origin: http://evil.test`, `Access-Control-Request-Method: GET`. Boot 3.5: both 403, body `Invalid CORS request`. Spring also sends Cache-Control, Expires, Pragma, X-Content-Type-Options, X-Frame-Options and X-Xss-Protection. Go sends only Vary. Boot 4.0 and 4.1: both 200, empty body. Spring `Allow` is `GET, HEAD, POST, PUT, DELETE, OPTIONS, TRACE, PATCH`. Go `Allow` is `GET, HEAD, POST, PUT, DELETE, OPTIONS, PATCH`. Boot 4.2: both 200, empty body. Spring `Allow` is `GET, HEAD, PATCH, POST, PUT, DELETE, OPTIONS, TRACE`. Go `Allow` is `GET, HEAD, POST, PUT, DELETE, OPTIONS, PATCH`. Both sides are 403 on 3.5 and both sides are 200 on 4.x, so this stays OTHER. The review's Boot 4 row had Go omit `Allow`; this run has `Allow` present and missing TRACE.

## 2. r3user, r3cookie, r3plain

The review replayed these. This run used the same request lists and the same recordings (`spring/boot-3.5` and `spring/boot-4.2` only; the review did not record 4.0 or 4.1 for them). The proxy started on every one. Comparison here is the full rule above, which is wider than the review's status-and-body (user) and status-and-Set-Cookie (cookies).

| Profile | lines | exchanges | match | other | admits | denies |
|---|---|---:|---:|---:|---:|---:|
| r3user | 3.5, 4.2 | 5 | 5 | 0 | 0 | 0 |
| r3cookie | 3.5, 4.2 | 1 | 1 | 0 | 0 | 0 |
| r3plain | 3.5, 4.2 | 1 | 1 | 0 | 0 | 0 |

r3user exchanges, both lines: `GET /api/hello` 401, `GET /api/hello` 200, `GET /api/hello` 401, `GET /admin/hello` 403, `GET /public/hello` 200. r3cookie and r3plain: `GET /x` 404, and Set-Cookie matches because the full header comparison matches.

Nothing in these three profiles is refused by name.

## 3. Round 2 corpus

The review's `TestRound3ReplayR2` was 1,785 of 1,785 HTTP exchanges matching, plus 40 left unpaired because `review-session` refuses at startup (10 requests on each of four lines). This run sent the reviewer's request lists against the reviewer's JSON, not the pack's larger fixture files.

| Boot | matrix | login | cookie | model | basic | logout | headers | method | jdbc | groups | HTTP match |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 3.5 | 400 | 10 | 3 | — | 4 | 8 | 4 | 6 | 6 | 5 | 446 |
| 4.0 | 400 | 10 | 3 | 1 | 4 | 8 | 4 | 6 | 6 | 5 | 447 |
| 4.1 | 400 | 10 | 3 | — | 4 | 8 | 4 | 6 | 6 | 5 | 446 |
| 4.2 | refused | 10 | 3 | — | 4 | 8 | 4 | refused | 6 | 5 | 40 |

446 + 447 + 446 + 40 = 1,379 HTTP exchanges matched. Every sent exchange is MATCH. Admits 0, denies 0, other 0, on every profile that started. JDBC and groups also compared the captured SQL: `sqlDiff=0` on all four lines of both.

`review-session` still refuses before any request, 10 unpaired on each line, the same 40 as the review. `ConfigFromProperties` returns the first refused property in sorted name order, so one call names only `server.forward-headers-strategy`. A second call with only the cookie property names that one. Measured text, all four lines:

- `web: not implemented: server.forward-headers-strategy=native: X-Forwarded-* headers are honoured only for the framework strategy off (the native strategy is implemented in Config.ForwardHeaders but not recorded)`
- `web: not implemented: server.servlet.session.cookie.same-site=lax: the SameSite attribute of the session cookie (recorded in the session-samesite profile) is not implemented`

Two profiles the review served now refuse by name, and the exchanges were not sent:

- `review-matrix` Boot 4.2. The reviewer's `review-matrix.chains.txt` has zero occurrences of `ContentSecurityPolicyNonceGeneratingFilter` (the cookie profile's 4.2 file has five, and that profile matched 3/3). Refusal: `security: not implemented: security filter chain 3 (/api/review/open/csp/**): the application built it with the filters [DisableEncodeUrlFilter WebAsyncManagerIntegrationFilter SecurityContextHolderFilter HeaderWriterFilter LogoutFilter BasicAuthenticationFilter RequestCacheAwareFilter SecurityContextHolderAwareRequestFilter AnonymousAuthenticationFilter SessionManagementFilter ExceptionTranslationFilter AuthorizationFilter], this configuration with [DisableEncodeUrlFilter WebAsyncManagerIntegrationFilter SecurityContextHolderFilter ContentSecurityPolicyNonceGeneratingFilter HeaderWriterFilter LogoutFilter BasicAuthenticationFilter RequestCacheAwareFilter SecurityContextHolderAwareRequestFilter AnonymousAuthenticationFilter SessionManagementFilter ExceptionTranslationFilter AuthorizationFilter]`. The review already measured that Go inserts that filter and that this chains file omits it, and the HTTP replay was still 400/400 because the proxy did not yet hold the chain to the file. S32 now refuses startup. The 400 requests were not sent. The same translated chains on Boot 3.5, 4.0 and 4.1 match the reviewer's files and the HTTP is 400/400.
- `adv-method` Boot 4.2. The reviewer's `adv-method.chains.txt` is 0 bytes, mtime 1970-01-01. The other three lines' files are 283 bytes and those lines match 6/6 (`preArgOwner?owner=reader` 200, `preArgOwner?owner=user` 403, `postOwner?owner=reader` 200, `preNestedProp?owner=reader&level=8` 200, `securedPrefixed` 200, `preBeanRoleUser` 200). Refusal: `security: not implemented: the security filter chains: the application built 0, this configuration builds 1`. The empty file is not a Spring filter list. The proxy refuses because S32 requires the witness and this witness is empty. The pack's own chains file was not substituted. The 6 requests were not sent. The review had matched them.

## 4. Translation

`R3Config.java` through the translator at this tree, Boot 3.5.16, 4.0.2, 4.1.2 and 4.2.0: the four emitted files are byte-identical to each other and to [sources/recorder_config__R3Config.go](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3/sources/recorder_config__R3Config.go) (74,510 bytes, `cmp`). The driver prints a diagnostic count and exits 3 when it is non-zero; the run that wrote these files printed `diagnostics 0`. The r3 replay used that file with no adaptation.

`ReviewChains.java` and `ReviewController.java` were translated once, on Boot 4.2.0: 2 files, 28,030 bytes, `diagnostics 0`. That output drove the matrix, cookie and model HTTP replay on all four lines. Boots 3.5, 4.0 and 4.1 of those two classes were not translated. Login stayed the hand-written DSL the review's `login_test.go` used.

## 5. Refusals by name that the review answered

On the r3, r3user, r3cookie and r3plain cases: none. The proxy started, and the bypass exchange is now the Spring status.

On the round 2 cases the review served as HTTP:

- `review-matrix` Boot 4.2, the text in section 3. 400 exchanges not sent.
- `adv-method` Boot 4.2, the text in section 3. 6 exchanges not sent.

`review-session` refuses with the same two property names as the review. That is not new.

## What was written in the harness

The reviewer's `r3harness` was not committed. The replacement is a module `r3harness` whose `go.mod` replaces `github.com/marcelocantos/jago` with the detached worktree. Copies, with a `.txt` suffix so the repository does not compile them, are under [docs/reviews/rt-security-repair-check/harness/](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/harness).

Written, because the reviewer's harness was not in the tree:

- `translate.go`. It lives inside the worktree so it can import `internal/translate`. An outside module cannot. It follows `rt/security/translated_test.go`: recorder classpath, javac export, `translate.Translate`, and it does not set `RuntimeDir`.
- `replay_test.go`. r3, r3user, r3cookie, r3plain.
- `r2_test.go`. matrix, cookie, model, login, session refusal.
- `adv_test.go`. adv-basic, adv-logout, adv-headers, adv-method, adv-jdbc, pilot-review-groups.
- `go.mod`. The worktree's require list, plus the replace above, so the module builds from the existing module cache.

Forced by the repaired API, and by the current translation:

- `NewFilterChainProxy` is called with `FilterChainProxyArgs.SpringChains` taken from the reviewer's `*.chains.txt` (`sectest.ReadChains`). No call sets `Unwitnessed`. An empty file is passed through as an empty list, which is what refused `adv-method` on Boot 4.2.
- `summary` in the generated `ReviewController` takes `*java.Thread`. The model route passes `c.Thread.(*java.Thread)`. The committed r3 translation did not need a call-site change.
- r3 and the rt/web adv profiles (`adv-basic`, `adv-logout`) install the proxy with `webjava.HookRegistered`, and set `FilterRegistrationApplied`. That is how the review's own r3 harness called the frozen tree, and how `rt/security/webreplay_test.go` serves those two profiles.
- Matrix, cookie, model and login install the proxy with `webjava.Hook` and do not set `FilterRegistrationApplied`, matching the reviewer's `matrix_test.go`, `cookies_test.go` and `login_test.go`.
- Those round 2 tests call `UseVersion` and `UseFrameworkVersion`. The reviewer's matrix, cookie, model and login tests call `UseVersion` only. The Boot 4.2 matrix refusal is the filter the review already measured Go inserting; the framework version is what selects it.
- r3user copies `application-r3user.properties` to a temporary `application.properties` before `config.Load`. `config.Load` does not apply a Spring profile filename, and the property user is `propuser`.
- r3cookie feeds `application-r3cookie.properties` to the web property getter so `server.servlet.session.cookie.name=APPSESSION` is visible. r3plain has no properties.
- adv-headers, adv-method, adv-jdbc and groups run on `sectest.Container`, as the review did. adv-headers sets `ForwardHeaders` because that profile's property is `server.forward-headers-strategy=native`, which `rt/web` refuses.
- adv-jdbc loads `rt/security/testdata/adv-jdbc` (`schema.sql` and `data.sql`). The reviewer did not commit a separate copy; `sectest.DatabaseSet` calls that directory the reviewer's. Groups does not load `testdata/pilot`: that schema is the petclinic `users`/`roles` tables, and `GroupConfig.java` queries `accounts`, `direct_grants`, `teams` and `team_members`. The harness loads the reviewer's [groups/schema.sql](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round2/groups/schema.sql) and [groups/data.sql](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round2/groups/data.sql).

The Java sources, the request files and the recordings were not modified.
