# J49 resume: path-pattern and encoder differentials, and a fresh Boot 4.2 adv-method chain witness

Checker: Grok 4.7. The repair's author is not this checker. No file under rt/, internal/, cmd/, packs/, pilots/, oracle/, corpus/, or the repository cvfile was edited. The frozen review recordings were read and not rewritten. No new request list was sent. The adv-method process was started and stopped before any HTTP exchange, so no credential or session was used.

Measured tree: `a5aaf61009112c7b260b2ca0b10200fb2388634f` (master, "Record Java 21 identity, dispatch and interrupted join controls"). The shared checkout had unrelated uncommitted edits, so the run used a locked detached worktree of that commit under the directory `scratch-root` printed. `GOWORK=off`. JDK 21 Temurin `21.0.13.1+2` (`/usr/libexec/java_home -v 21`). Go `go1.27.4 darwin/arm64`. Gradle 9.9.3, workers capped at 2 by the private Gradle home, `GOMAXPROCS=2`. Private `GOCACHE` and `GRADLE_USER_HOME` lived under the task directory. `GRADLE_RO_DEP_CACHE` pointed at the existing `~/.gradle/caches`. The module cache stayed the shared one. No deliberate load.

One cv workflow, rule `security-resume` with `[needs: cpu=2 mem=4G]`. Job **4112**, exit 0, label `security-resume`, started 2026-12-14T23:14:07Z, witness finished 2026-12-14T23:17:44Z. The client wait returned 0. Versions and the raw tallies are under [out/](out/).

## 1. Path-pattern differential

`TestPathPatternDifferential` from the worktree, compiled once (`go test -c`, exit 0) and run twice. Each run is 4,000 generated pairs plus the long-segment pairs in the test, on PathPattern and Ant, against real Spring of Boot 3.5.16, 4.0.2, 4.1.2 and 4.2.0. `testdata/diff/paths.tsv` is absent at this tree. `readKeptPairs` treats that as an empty list, so both runs report 0 kept pairs.

Seed 424242 is the run J43 reported. Seed 20261211 is the test's own default. Both passed. Blocking differences: 0 on every line. Pairs where Spring throws are the ones the test classifies as refused by the container or the firewall before a matcher runs, and they do not fail the test.

| Seed | Boot | Framework | pairs | blocking | unreachable throws | S28 patterns refused | max charAt, accepted, PathPattern | max charAt, accepted, Ant |
|---|---|---|---:|---:|---:|---:|---:|---:|
| 424242 | 3.5 | 6.2.19 | 4000 | 0 | 90 | 4 | 13504500 | 32399 |
| 424242 | 4.0 | 7.0.3 | 4000 | 0 | 90 | 0 | 13504500 | 13504500 |
| 424242 | 4.1 | 7.0.10 | 4000 | 0 | 90 | 4 | 13504500 | 32399 |
| 424242 | 4.2 | 7.1.0 | 4000 | 0 | 90 | 8 | 32399 | 32399 |
| 20261211 | 3.5 | 6.2.19 | 4000 | 0 | 99 | 4 | 13504500 | 32399 |
| 20261211 | 4.0 | 7.0.3 | 4000 | 0 | 99 | 0 | 13504500 | 13504500 |
| 20261211 | 4.1 | 7.0.10 | 4000 | 0 | 99 | 4 | 13504500 | 32399 |
| 20261211 | 4.2 | 7.1.0 | 4000 | 0 | 99 | 8 | 32399 | 32399 |

Seed 424242 class counts, the same on every line: Ant same 1330 (Spring false 980, true 350); PathPattern both-refuse-pattern 500, same 2080 (Spring false 1330, true 737), Spring throws 90. Seed 20261211, every line: Ant same 1323 (false 963, true 360); PathPattern both-refuse-pattern 497, same 2081 (false 1316, true 747), Spring throws 99. The bound the test names is 1,000,000 charAt calls. On Framework 7.0.3 (Boot 4.0) the pack refuses none of the long patterns and Spring's count on an accepted pattern reaches 13,504,500 without throwing, which is why that cell is 0 refused. Logs: [out/path-424242.log](out/path-424242.log), [out/path-20261211.log](out/path-20261211.log).

## 2. Encoder differential

`TestPasswordEncoderDifferential`, seed 20261211 (the default; the pair count does not depend on the random passwords' contents). Real Spring on each line. Exit 0. The test prints no row for the two same-exception pairs, so their encoder, password and stored value are not in this record.

| Boot | Spring Security | pairs | same | same exception class, other message | admits where Spring denies | denies where Spring admits | other |
|---|---|---:|---:|---:|---:|---:|---:|
| 3.5 | 6.5.11 | 30089 | 30087 | 2 | 0 | 0 | 0 |
| 4.0 | 7.0.2 | 30089 | 30087 | 2 | 0 | 0 | 0 |
| 4.1 | 7.1.2 | 30089 | 30087 | 2 | 0 | 0 | 0 |
| 4.2 | 7.2.0 | 30089 | 30087 | 2 | 0 | 0 | 0 |

Each line: 1,308 prefixes of delegating values over 14 ids, and 43 hashes this pack made. Wall time 178.22s (46.40, 44.40, 43.64, 43.78). This is the tally J43 reported. Log: [out/encoder-20261211.log](out/encoder-20261211.log).

## 3. Fresh Boot 4.2 adv-method chain witness

The review fixture is `adv.AdvApp` with profile `adv-method`. The recorder's `AdvConfigs.java` and `AdvApp.java` differ from [docs/reviews/rt-security/java](../rt-security/java) only by the copyright header. The witness is the recorder built for Boot 4.2.0, which resolved `spring-boot-4.2.0`, `spring-security-config-7.2.0`, `spring-security-web-7.2.0`, `tomcat-embed-core-11.0.27`. Those are the versions named in the frozen `spring/boot-4.2/adv-method.json` recording.

The process listened on 127.0.0.1 only long enough to log its chain, then that pid was stopped. The log has one `Will secure` line and `Started AdvApp`. It has no request line.

Fresh chain, one line, matcher `any request`:

```
DisableEncodeUrlFilter WebAsyncManagerIntegrationFilter SecurityContextHolderFilter HeaderWriterFilter LogoutFilter BasicAuthenticationFilter RequestCacheAwareFilter SecurityContextHolderAwareRequestFilter AnonymousAuthenticationFilter ExceptionTranslationFilter AuthorizationFilter
```

SHA-256 `1b75f3b0e63c6c37b1442d0efddfefd93d983a96655181826dd58e223c408bce`, 283 bytes. Byte-identical to the pack's `rt/security/testdata/fixtures/boot-4.2/adv-method.chains.txt`, and that file is byte-identical to the pack's boot-3.5, boot-4.0 and boot-4.1 copies. The frozen review recording `spring/boot-4.2/adv-method.chains.txt` inside `docs/reviews/rt-security-round2/recordings.tar.gz` is 0 bytes. The other three lines in that archive are 283 bytes. The empty file is why a witness-checked proxy refuses this profile on Boot 4.2. This run did not send the six exchanges.

## 4. What the review-matrix fixture configures for the nonce filter

Source: [docs/reviews/rt-security-round2/ReviewChains.java](../rt-security-round2/ReviewChains.java). Every chain calls `http.headers`. The header switch is:

- `frame`: `frameOptions` same origin
- `csp`: `contentSecurityPolicy(c -> c.policyDirectives("default-src 'self'"))`
- `referrer`: `referrerPolicy` same origin
- `permissions`: `permissionsPolicyHeader("camera=()")`
- `defaults`: the lambda is empty

The five `csp` beans are `openCsp`, `signedCsp`, `userCsp`, `staffCsp` and `readCsp`, on `/api/review/open/csp/**`, `/api/review/signed/csp/**`, `/api/review/user/csp/**`, `/api/review/staff/csp/**` and `/api/review/read/csp/**`. The class does not mention `ContentSecurityPolicyNonceGeneratingFilter`, `{nonce}`, or `nonceAttributeName`. The policy text it sets is `default-src 'self'`.

`spring-security-config-7.2.0.jar` from the same Boot 4.2.0 build, disassembled with javap (excerpt in [out/headers-csp-7.2.0.javap.txt](out/headers-csp-7.2.0.javap.txt)):

- `HeadersConfigurer$ContentSecurityPolicyConfig`'s constructor always allocates a `ContentSecurityPolicyNonceGeneratingFilter` and stores it.
- `policyDirectives` only calls `ContentSecurityPolicyHeaderWriter.setPolicyDirectives`. It does not look at the policy text.
- `HeadersConfigurer.configure` adds that filter with `addFilterBefore(..., HeaderWriterFilter.class)` when the `contentSecurityPolicy` field is non-null, and skips it when the field is null.

So a chain that calls `contentSecurityPolicy` gets the nonce filter in this jar, including a policy of `default-src 'self'` with no `{nonce}`. A chain that only calls `headers` and does not call `contentSecurityPolicy` does not. That is five of the twenty-five chains in this fixture.

The frozen `spring/boot-4.2/review-matrix.chains.txt` in the same archive, whose JSON records Spring Security 7.2.0 and Boot 4.2.0, has 25 lines, one distinct line, and 0 occurrences of `ContentSecurityPolicyNonceGeneratingFilter`. This run did not boot `review-matrix`.

After this worktree was pinned, `7fbd421c` (cv job 4110, not this job) committed a fresh Boot 4.2 chains file at [docs/reviews/security-matrix-resume/review-matrix.chains.txt](../security-matrix-resume/review-matrix.chains.txt). Read after job 4112, that file and its matchers put `ContentSecurityPolicyNonceGeneratingFilter` immediately before `HeaderWriterFilter` on the five `/csp/**` chains and on no other chain. That is the placement the 7.2.0 `configure` method above performs. This run did not produce that file and did not replay its HTTP.

## What this run does not decide

- The two encoder pairs that share an exception class and differ in the message. The test counts them and does not print them.
- Why the frozen Boot 4.2 matrix chains file omits a filter the same library version's bytecode adds, and that a later fresh log includes. Not investigated here.
- The six `adv-method` HTTP exchanges. Not sent. The chain witness matches the pack; the reviewer's Boot 4.2 chains file is still empty.
