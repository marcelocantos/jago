# Security pack, resume review

Reviewer: Grok 4.7. Not the author of the repair (J43) or of the OPTIONS and response-wrapper change (55afa63c). No file under rt/, internal/, cmd/, packs/, pilots/, oracle/ or corpus/ was edited. No new request, recording, or probe was added.

**Verdict: ACCEPT WITH NAMED LIMITS** for the compatibility questions this run decided. On the four Boot lines the pack documents, the repaired `rt/security` agrees with the frozen Spring recordings for the round-three profiles, and with the fresh Boot 4.2 matrix and cookie witnesses. A chain list that is not the application's is still refused before any request, including the historical Boot 4.2 matrix chains. This does not accept the pack's whole surface. Path patterns, encoders, and adv-method were not run.

Measured tree: `9ae3d646e4d9cb868b3ab6df615ac00e22fc11c8`. `55afa63c` (the wrapper and OPTIONS change) is an ancestor. During the run, `rt/security`, `rt/web` and `rt/java` were clean and their Go-source rollups did not change. cv job 4119 (`jago-security-resume-review`), exit 0. The recipe waited for `cpu=2 mem=3G`, then ran with `GOMAXPROCS=2` and `GOMEMLIMIT=3GiB`. The tests themselves ran from 2026-12-14T23:38:34Z to 2026-12-14T23:39:00Z. `GOWORK=off`. JDK was not started. Spring was not re-recorded.

Comparison, as in the third review and the repair check: status, body, and every header except Content-Length, Transfer-Encoding, Date, Connection and Keep-Alive. A 2xx where Spring sent 401 or 403 is ADMITS. The reverse is DENIES. Anything else that is not equal is OTHER. A 401 against a 403 is OTHER. The harness logs a mismatch and still exits 0, so the tallies below are counts of the TSV rows, not the test's exit status. The diff files for the fresh matrix and cookie runs have a header and no data rows.

## What was run

The harness is the committed copy under [docs/reviews/rt-security-repair-check/harness](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-repair-check/harness), with the `.txt` suffix removed, `translate.go.txt` left out, and the module replace pointed at this checkout. Request lists were the reviewer's files, unread as inputs to a new generator.

| Check | Fixture | Lines |
|---|---|---|
| `TestMatrix`, `TestCookie` | fresh Boot 4.2 chains from [docs/reviews/security-matrix-resume/review-matrix.chains.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/security-matrix-resume/review-matrix.chains.txt), HTTP JSON from `rt-security-round2/recordings.tar.gz` `spring/boot-4.2` | 4.2 |
| `TestMatrix` | the same archive's historical `review-matrix.chains.txt`, not overlaid | 4.2 |
| `TestR3`, `TestR3User`, `TestR3Cookie` | scratch copy of [docs/reviews/rt-security-round3](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/rt-security-round3) with `r3-recordings.tar.gz` unpacked under `recordings`. The `go/` half of that archive was not used as a witness | the lines those recordings contain |
| `TestProxyIsHeldToTheApplicationsChains` | the pack's own `co-iface-after` chains | 7.2.0, as that test sets it |
| `TestPreflightCommit`, `TestCorsErrorDispatch` | the pack's `basic` chains and the existing webjava cases | 3.5, 4.0, 4.1, 4.2 |

`TestCorsErrorDispatch` is the existing test beside the new preflight test. It is the error-dispatch path the wrapper change sits on. It is not a new case.

## 1. Fresh Boot 4.2 matrix witness

The retained chains file, the archive's `review-cookie.chains.txt`, and the copy the harness read are the same bytes. SHA-256 `12bfea1f21c87329a413091accf11daa131ea01259bb2966b8a59fe9cc7c237b`. The historical `review-matrix.chains.txt` is different: `8ac6261eee110d6384edebc2019f57606ac134557eb9c1927794b31b0c56d268`. The HTTP JSON was not replaced. Matrix `8ce905f5810afd5ecca589ba9751fef9561a520016efcaa83b6ce49b484b4ad2`. Cookie `9e536e78e9d86ef26b26f1fb4472fb95cf9df0581f83344cc1289ee61cc551b2`.

| Profile | match | other | admits | denies |
|---|---:|---:|---:|---:|
| review-matrix | 400 | 0 | 0 | 0 |
| review-cookie | 3 | 0 | 0 | 0 |

`TestMatrix/4.2` 16.60s. `TestCookie/4.2` passed and wrote three MATCH rows. No request was an admit or a deny.

The same matrix test against the historical chains refused at startup and sent nothing:

`security: not implemented: security filter chain 3 (/api/review/open/csp/**): the application built it with the filters [DisableEncodeUrlFilter WebAsyncManagerIntegrationFilter SecurityContextHolderFilter HeaderWriterFilter LogoutFilter BasicAuthenticationFilter RequestCacheAwareFilter SecurityContextHolderAwareRequestFilter AnonymousAuthenticationFilter SessionManagementFilter ExceptionTranslationFilter AuthorizationFilter], this configuration with [DisableEncodeUrlFilter WebAsyncManagerIntegrationFilter SecurityContextHolderFilter ContentSecurityPolicyNonceGeneratingFilter HeaderWriterFilter LogoutFilter BasicAuthenticationFilter RequestCacheAwareFilter SecurityContextHolderAwareRequestFilter AnonymousAuthenticationFilter SessionManagementFilter ExceptionTranslationFilter AuthorizationFilter]`

That is the refusal J49 recorded. It still fires. The fresh witness is the one that contains `ContentSecurityPolicyNonceGeneratingFilter` on the five CSP chains, and on that witness the 400 exchanges match. This run did not repeat the maker's `javap` of `HeadersConfigurer`, and it did not boot Spring. The compatibility claim for that filter rests on the chains file above.

## 2. Round-three profiles

`TestR3` 3.67s. Eighty exchanges on each line.

| Boot | match | other | admits | denies |
|---|---:|---:|---:|---:|
| 3.5 | 79 | 1 | 0 | 0 |
| 4.0 | 79 | 1 | 0 | 0 |
| 4.1 | 79 | 1 | 0 | 0 |
| 4.2 | 79 | 1 | 0 | 0 |

The single OTHER on every line is `r3.txt:202` `GET /error`. Spring 500, Go 200, body and Content-Type differ. That is the harness catch-all against Boot's error controller, the same row the repair check left. Spring's status is 500, so the rule does not call it an admit.

The two rows that differed or admitted in earlier rounds are MATCH on every line:

| Id | Request | 3.5 | 4.0 | 4.1 | 4.2 |
|---|---|---|---|---|---|
| `r3.txt:207` | `OPTIONS /z/other` | 403 / 403 | 200 / 200 | 200 / 200 | 200 / 200 |
| `r3.txt:211` | `OPTIONS /z/secret/x` | 403 / 403 | 401 / 401 | 401 / 401 | 401 / 401 |

MATCH here includes the headers the repair check had still differing on `r3.txt:207` (the security headers on the 3.5 403, and `Allow`, including `TRACE`, on 4.x). No other row differs. There is no admit and no deny.

The other round-three profiles, on the lines the frozen recordings contain (not 4.0 or 4.1):

| Profile | lines | exchanges | match | other | admits | denies |
|---|---|---:|---:|---:|---:|---:|
| r3user | 3.5, 4.2 | 5 | 5 | 0 | 0 | 0 |
| r3cookie | 3.5, 4.2 | 1 | 1 | 0 | 0 | 0 |
| r3plain | 3.5, 4.2 | 1 | 1 | 0 | 0 | 0 |

The full header rule and the narrower status-and-body (user) and status-and-Set-Cookie (cookie, plain) counts agree. None of these three refused at startup.

## 3. Startup still refuses a mismatched chain

`TestProxyIsHeldToTheApplicationsChains` passed, including every subtest: missing `SpringChains`, a filter the application built that this configuration does not, a different chain count, ignoring-matchers the application does not have, a CORS filter present on one side only, an undecided chain read before the proxy settles it, an unwitnessed build, and setting both the chains and `Unwitnessed`. The historical matrix run in section 1 is the same refusal on the reviewer's old chains file, not only on the pack's fixture.

## 4. Response wrapper and OPTIONS

The change under test is in `rt/web`, commit `55afa63c`, present in the measured tree. `rejectCors` writes `Invalid CORS request` through `Java.WriteAndFlush` when a servlet response is in place, so a header writer's before-commit callback sees the flush. An unanswered OPTIONS request gets the servlet `Allow` list. On a wrapped request that list includes `TRACE`. Boot 4.2 uses the reordered list `GET, HEAD, PATCH, POST, PUT, DELETE, OPTIONS` plus `TRACE` when the request is wrapped.

`TestPreflightCommit` passed on 3.5, 4.0, 4.1 and 4.2. It holds status, body, `Allow`, and the default header-writer fields (`Cache-Control`, `Expires`, `Pragma`, `X-Content-Type-Options`, `X-Frame-Options`, `X-XSS-Protection`) for `OPTIONS /z/other` through the basic chain. `TestCorsErrorDispatch` passed on the same four lines. The r3 rows in section 2 are the same header values through the reviewer's thirteen-chain configuration.

## Source hashes

Rollups are SHA-256 over the sorted `shasum -a 256` lines of every `*.go` file outside `testdata/`. Start and end of the run match.

| Tree | SHA-256 |
|---|---|
| `rt/security` | `7bb542ebcdf12d0eac655fea1706ed633dee399089a15859c3b0a7a8ad9b919f` |
| `rt/web` | `aeb2b38c1dbeebf54ea038ad7951f6ecc99982f8b202f0b4728e78a7df2abb3e` |
| `rt/java` | `b96d7e78c376d04434657a8a93e6eef79b24f8facd8f11c87ef5b0cb2f01a86b` |

Individual files the wrapper and the startup test sit in:

| File | SHA-256 |
|---|---|
| `rt/web/app.go` | `5d94a92d0af7e64a2219214c9b9ab7759b1620cc8f692811f0208514b517a077` |
| `rt/web/cors.go` | `22f8d76d0d9b85edccb50e85f61ada1ee0799b72ccb08abd1049c424b165b050` |
| `rt/web/webjava/webjava.go` | `a8d61ebe70a818fbec2a135a32417a438f06687997760888d759115093180d03` |
| `rt/web/webjava/corserr_test.go` | `dc61805d4feca350817ca2e2237ee55b65a45af9fd25d6fecd2334f2e8616954` |
| `rt/security/springchains_test.go` | `cb82e0fefa8827beb161a439153cfbb0122da18c61ffd6710c99172ef0231a23` |
| `rt/security/README.md` | `8a4df1579cc7d312c04cb082c63a12d0a412b5a48f79c7fe27dfaf6844894941` |

`rt/java` is in the table because the harness builds this module, so the replay linked that tree. The fourth-round translator repair is in the measured HEAD. This review does not judge it. The documented security lines are Boot 3.5.16 / Security 6.5.11, Boot 4.0.2 / 7.0.2, Boot 4.1.2 / 7.1.2, and Boot 4.2.0 / 7.2.0, which is what the tests selected.

## Limits

- Spring was not booted. The HTTP bodies are the archived recordings. The fresh chains file is the one retained under `docs/reviews/security-matrix-resume/`. Its agreement with a live Boot 4.2 process is the maker's recording, not this run.
- The historical matrix chains still refuse. Their 400 exchanges were not sent, and they are not evidence that the nonce filter is absent from Spring 7.2.
- `GET /error` (`r3.txt:202`) still differs, on every line, by the harness route. It is not an authorization difference.
- Round-two profiles other than matrix and cookie were not replayed. Matrix and cookie were not replayed on 3.5, 4.0 or 4.1.
- r3user, r3cookie and r3plain have no frozen 4.0 or 4.1 recording, so those lines were not claimed.
- Path-pattern differentials, encoder differentials, and adv-method were left to the other worker. They are not accepted or rejected here.
- The pack's own suite, the model probe, and the differential generators were not run.
- No oracle replay and no held-out service. Sessions, remember-me, OAuth, and `SameSite` were not re-measured. The README's statements of those limits are unchanged.
- The matcher list beside the fresh chains (`review-matrix.matchers.txt`, SHA-256 `70c6963e4003f9e5f0ed0a9e3504cc04054eb095611b7429928ec189dcfc64a7`) is not an input of this harness. It was hashed and not interpreted.
