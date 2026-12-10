# Spring Security pack, independent review, round 2

The frozen integration revision is c0cabefcbf032cfbe032ecc329d6c6a91df5b1db. The latest change to the pack is 67ba1437c3a8c647b1f1a33bb07852fb7eb71309, following 5d2691a7. The reviewer is GPT-6.2 Astra. **Verdict: REJECT.** The claimed Java form-login configuration does not translate. Go also broadens the scope of a session cookie under an accepted context-path configuration. The [pre-run plan](rt-security-round2/pre-run.md) specifies the new comparison corpus.

## 1. Maker checks

**Measured.** Go vet passed. The full uncached security package test passed in 768.619 seconds. TestReplay compared 1,459 exchanges on Boot 3.5 and 1,486 on each Boot 4 line, with 20 additional container-level responses per line subject to a weaker refusal assertion. The encoder test replayed 5,061 observations per line. TestPilot passed for both pilot configurations on all four lines. Each line's 81 filter chains matched Spring's filter order. The all-member compiler test covered 465 declared entries, with 443/467 probes clean on 6.5 and 402/426 clean on 7.1. Both runs classified 24 probes as blocked on foreign types and reported zero failures. [Maker suite transcript](rt-security-round2/maker-suite.txt).

**Measured.** The specific test reported as failing, `TestProbeTranslatesAndBuilds`, compiled its three Java probe classes, translated them into two Go files, and built the result with zero diagnostics. It passed at [the first rework](rt-security-round2/probe-first-rework.txt), [the pack head](rt-security-round2/probe-pack-head.txt), and [the frozen integration head](rt-security-round2/probe-integration.txt). The maker’s recorded account named 4ee74f05 as a failing baseline. [That exact committed tree also passed](rt-security-round2/probe-maker-base.txt). The reported thread/list type mismatch has no reproduced first-bad commit. The larger `TestModelProbeEveryMember` is a different test.

**A different historical build failure has an identified boundary.** The rt/java package builds at 9d533e5b. The next commit, 308f6ccf, deleted list.go and viewlist.go before their replacements landed. Building the runtime at that commit fails with undefined Deque and ListIterator. At e92296f4 the same missing types prevent the security test binary from building. Commit 4ee74f05 adds the new list/deque implementation and its security probe passes. Ownership of this resolved historical break lies with runtime integration. It differs from the unreproduced generated-Go diagnostic. [Adjacent runtime builds](rt-security-round2/runtime-history.txt) and [historical security build](rt-security-round2/probe-before-list-change.txt).

## 2. Round 1 findings

| Round 1 finding | Round 2 verdict and evidence |
| --- | --- |
| C1 restrictive wildcard and O2 permissive wildcard | The committed regression passed on all four lines. Sourced repair: the new parser counts UTF-16 code units for the single-character element. The original wire inputs and JVM answers are identified in the provenance table. The requested independent whole-class verification is outstanding. |
| C2 empty password on Security 7 | The committed regressions passed on all four lines. Sourced repair: the version-selected encoder implementation rejects empty input on the 7.x lines. Each line now has its own JVM encoder recording. The independent credential-class sweep is outstanding. |
| O1 logout success URL | The original public destinations and the HEAD, plain-text and JSON variations admitted the anonymous user as Spring did. Two JSON-content negotiations per line still differed in the stand-in container's Content-Type. The authorization repair holds on these cases. |
| H1 application-supplied frame options | **FIXED on the tested component path.** The original cached response plus HEAD, a query-string request with explicit Accept, and an authenticated GET all matched the JVM, including the header value, body and status, on all four lines. |
| H2 secure session cookie, context path, SameSite | **REFUSED BY NAME** for the original native forwarded-header setting on the product startup path. SameSite=Lax is independently refused by name. Refusal is fair for deployments that retain session handling on Java. The product session-cookie writer still hardcodes the root path and HttpOnly. |
| H3 negotiated error page | The independent negotiation check uses the product web container and compares the full error page. Results are listed with the new HTTP comparisons below. |
| Configuration environment discarded | The factory now forwards the environment. New construction tests with actual application.properties files appear in section 4. End-to-end dispatcher registration remains open. |
| Positive CSRF cookie Max-Age | The setter now refuses a positive value during configuration. The maker's TestRefusedWhenConfigured checks the error names the setter. A startup refusal is fair. |
| CSP nonce on 7.0 and a chain without an authorization configurer | Round 1 described these two behaviours as matching Spring. Neither was recorded as a defect. |
| BCrypt salt templates, CORS fluent setter, header enums, HTTP method constants, request cache, the three cross-origin policies and header writers | The rework adds or corrects model entries. The compile checks and their limits appear in section 5. |
| Servlet request wrapper, error dispatch and session seam | **NOT FIXED in full.** The web filter callback still receives a wrapped request but dispatches with the original one. The servlet method accessor reads the external HTTP method on error dispatch. Two Boot 3.5 configurations passed the existing product seam check. |
| Pilot version, custom form login, cookie deletion, events and remember-me/OIDC | The pack accepts 7.1.2. Independent form-login Java and Go results differ at translation and are detailed below. Remember-me and OAuth2 login are named translation decisions. |

[Original and reworked fixture provenance](rt-security-round2/round1-provenance.tsv) compares original wire lists and recorded JVM answers. [The shipped-container seam log](rt-security-round2/web-seam.txt) names its two configurations. The original round 1 verifier compiled unchanged. Its standalone adversarial run and a new bypass-reproduction corpus were outside this review's executed checks.

## 3. New JVM comparisons

Each column below gives MATCH / MISMATCH. A match requires the status, body and every recorded header value, including all cookie attributes. The recorder normalizes random identifiers and clock values. It omits volatile connection headers. The comparator also omits Content-Length and Transfer-Encoding. SQL comparisons include connection identity, query order and parameters. No response body was waived. The matrix used the **compiled output of the translator** to build all 25 chains, with actual rt/web dispatch. The configuration's Java bean factories were called explicitly in declared order. The form runtime comparison used the public Go DSL because that Java configuration failed translation.

| Configuration and request class | Security 6.5.11 | 7.0.2 | 7.1.2 | 7.2.0 |
| --- | ---: | ---: | ---: | ---: |
| Five authorization policies × five header policies, GET/POST, public/guarded, anonymous/user/admin/staff | 400/0 | 320/80 | 320/80 | 320/80 |
| Custom form login, saved request, token acquisition, named parameters, login, default target, authenticated login page, logout and cookie clearing | 10/0 | 10/0 | 10/0 | 6/4 |
| Session creation under an application context path | 0/3 | 0/3 | 0/3 | 0/3 |
| Basic challenge and negotiated error body, four Accept headers | 4/0 | 3/1 | 3/1 | 3/1 |
| Application-set X-Frame-Options, HEAD, query and authenticated response | 4/0 | 4/0 | 4/0 | 4/0 |
| Logout success pages with HEAD and explicit media types | 6/2 | 6/2 | 6/2 | 6/2 |
| Method authorization, owner, nested property, post-authorization, Secured and bean roles | 6/0 | 6/0 | 6/0 | 6/0 |
| JDBC, two enabled principals, an authorization denial, disabled user, no authorities, repeat lookup against PostgreSQL | 6/0 | 6/0 | 6/0 | 6/0 |
| Alternate six-column JDBC account schema with a direct grant, group-only grant, disabled account and locked account, including SQL | 5/0 | 5/0 | 5/0 | 5/0 |
| Translated controller reading the stored user account and encoder state | — | 1/0 | — | — |
| Forwarded HTTPS, context path and SameSite=Lax together | Startup refusal | Startup refusal | Startup refusal | Startup refusal |

The last configuration has 10 JVM exchanges on each line. The Go web configuration refused `server.forward-headers-strategy=native` before serving requests. An isolated probe also refused `server.servlet.session.cookie.same-site=lax` on every line. These are four configuration refusals and 40 unpaired JVM exchanges. The property tests in section 4 are separate.

The frozen regression comparison included all 29 original JVM HTTP fixture files for which a re-recording exists. The *wire inputs and JVM responses* compare equal in all 29. The two changed raw request lists add a test annotation. The provenance check compares data, not execution of the old verifier.

The 25 chains have [individual results](rt-security-round2/matrix.md). The [per-request ledger](rt-security-round2/outcomes.tsv) gives the input ID, Spring and Go status and both values of each difference. [Recordings](rt-security-round2/recordings.tar.gz) contain the JVM outputs, JVM chains and compared Go responses. The matrix, form, session-cookie and negotiated-error checks used the shipping Go web runtime. Frame headers, logout media types, method security and JDBC used the pack's test servlet container. The fixtures establish no handoff to a live Java session store.

### All measured disagreement classes

| Class | Cases | Spring | Go | Kind |
| --- | ---: | --- | --- | --- |
| Session cookie scoped too broadly | 12 | Three session-creating GETs per line issue JSESSIONID with Path=/store | Path=/ on all 12. The service accepted the context path. | OTHER, security-relevant cookie attribute |
| Basic error-body timestamp | 243 | 80 denied matrix requests plus the explicit JSON error request on each Boot 4 line use the UTC instant representation | Response uses an offset date-time. The recorder distinguishes these as `<instant>` and `<timestamp>`. Status, challenge and security headers match. | OTHER |
| Form entry, success and logout redirects on 7.2 | 4 | Relative Location header for the initial challenge, successful login, logout and the final new challenge | Absolute URL to the same origin and path | OTHER |
| Logout destination content negotiation in the test container | 8 | Both public destinations with Accept application/json return application/json on each line | text/plain;charset=UTF-8, same status and body | OTHER |

For H3, the original mixed Accept value now produces the same HTML in the product container on all four lines. HTML alone and the weighted HTML preference also match. The explicit JSON variation found the timestamp difference. For O1, all 32 access decisions match. H2 has a separate product defect even in a deployment that supplies only the supported context-path property.

### Sessions and the Java service

**Sourced.** Each `web.App` constructs its own in-memory session map. It looks up JSESSIONID in that map, rotates an ID by moving the local map entry, and stores Go values for the security context, saved request and last authentication exception. The keys are `SPRING_SECURITY_CONTEXT`, `SPRING_SECURITY_SAVED_REQUEST` and `SPRING_SECURITY_LAST_EXCEPTION`. There is no Tomcat lookup, Java object deserializer, shared store or session import/export on this path. A JVM-issued cookie presented to a new Go instance supplies no authenticated Go session. A Java residual operation likewise cannot recover a Go session from the cookie alone. **Judgement.** Keep session-dependent operations with one session owner until a shared store or explicit handoff passes a two-runtime test.

**Measured.** The normal form flow obtained a CSRF token, submitted the custom account/secret parameters, received a new session cookie at login, accessed its protected destination and logged out. Normalization retains cookie issuance and attributes but hides identifier equality. This independent sequence alone cannot prove that the identifier changed. **Sourced.** The runtime calls ChangeSessionId for an existing valid session. The web request regards direct TLS as secure and, if explicitly enabled in the runtime config, recognizes forwarded HTTPS. The native forwarding property is refused by the web startup path tested here.

## 4. Startup and unsupported configurations

**Measured.** All 45 [property cases](rt-security-round2/properties.tsv) produced a typed refusal containing the supplied property name on all four lines, **180/180**. Each test loaded a real application.properties file through rt/config and passed the environment through the same ConfigurationFromBeans and NewConfiguration expression the generated factory uses. This measures the startup factory. The test did not launch 180 generated executables. The [factory transcript](rt-security-round2/startup-properties.txt) includes each name and result, and the [web startup transcript](rt-security-round2/web-startup.txt) covers forwarded headers and SameSite separately.

| Unsupported surface | Number of distinct property cases | Examples |
| --- | ---: | --- |
| Authorization server | 13 | Issuer selection, authorization, token, device, JWK, introspection, revocation and OIDC endpoints |
| Resource server | 12 | JWT issuer, keys, algorithm, audience and authority claims, opaque-token introspection and client settings |
| OAuth2 client registration and provider | 14 | Grant type, redirect URI, scope, provider, authorization, token and user-info endpoints |
| SAML relying party | 2 | Entity ID and ACS location |
| Other non-default settings | 4 | Servlet path, MVC matching strategy, filter order and URL session tracking |

**Measured separately at translation.** Remember-me, OAuth2 login, OAuth2 client, OAuth2 resource server, SAML login and logout, X.509, container preauthentication, LDAP authentication and concurrent-session limits each produced a diagnostic naming the Java member. This is a fair earlier refusal for unsupported features. Eight documented form-login calls produced the same kind of diagnostic and block the claimed feature. [Java probe](rt-security-round2/ReviewUnsupported.java) and [diagnostics](rt-security-round2/translation-refusals.txt).

**Sourced integration findings.** The security factory accepts dispatcher-type selection and returns a FilterRegistration. The generated service installs `webjava.Hook(proxy)` without using that registration. Configuration of a non-default dispatcher set is therefore accepted at the security factory, with the selection lost at this boundary. Likewise, the pack's test wiring assigns EventPublisher, but the generated security factory supplies no publisher for application event listeners. The wrapped servlet request also stops at the web callback. These require generator/web changes or named refusals before the corresponding behaviour can be claimed. No new access-decision mismatch is inferred from those source findings.

Custom authentication providers, application UserDetailsService implementations and application filters are extension points the pack attempts to support. A blanket refusal for any of those categories would misdescribe the contract. Each application implementation still needs model coverage for its methods and dependencies. Switch-user and individual custom implementations were not booted in this review.

## 5. Model translation

**Measured.** The unchanged round 1 compiler checks for the pilot, AdvDslProbe and MissingModelsProbe all translated and built with zero diagnostics. That retests the former gensalt argument error, fluent CORS return type, HttpMethod and header constants, request cache, cross-origin configurers and header writers. [Round 1 probes on this integration tree](rt-security-round2/round1-model-probes.txt).

The independent configuration and controller used **72 distinct model members** as counted by the translator's own Result.Uses. Both translated and built. The public controller request exercised 28 of those members in its straight-line handler, including user construction and copying, account flags, in-memory lookup, delegating password matching and encoder upgrade. The generated handler returned the same 200, Content-Type, Content-Length and body as the real JVM. The 25-chain matrix used the generated configuration class from this same build. [Member inventory](rt-security-round2/model-member-uses.tsv), [build](rt-security-round2/model-build.txt), [controller](rt-security-round2/ReviewController.java), [measured response](rt-security-round2/model-request.txt).

**Acceptance blocker owned by the security model.** The new form-login configuration compiles against real Spring and runs in its recorder. The real translator flags the `permitAll()` at the end of the form chain. Separate Java methods isolate each call. All eight fail with `unmodelled-member` on the frozen tree: loginPage, loginProcessingUrl, usernameParameter, passwordParameter, both defaultSuccessUrl overloads, failureUrl and permitAll. The model declares FormLoginConfigurer's Go type without the members. The all-member probe iterates over *declared* entries, so it cannot establish completeness of these README claims. The Go DSL implements the corresponding operations. [Complete Java chain](rt-security-round2/ReviewLogin.java), [full-chain diagnostic](rt-security-round2/form-model-build.txt), [independent member diagnostics](rt-security-round2/translation-refusals.txt).

## Verdict

**REJECT** the claimed pack and model at the frozen integration revision. The newly recorded corpus contains **1,518 matches and 267 OTHER mismatches across 1,785 compared HTTP exchanges**, including the separately verified controller exchange. There were **zero ADMITS-WHERE-SPRING-DENIES and zero DENIES-WHERE-SPRING-ADMITS in that corpus**. Forty additional Spring exchanges belong to a configuration refused at Go startup on each of four lines. Compiler decisions and the 180 property refusals are counted separately.

1. **Security model owner:** add and build-test the advertised form-login members, including their erased descriptors, using the actual pilot configuration shape. Re-run the generated handler and chain.
2. **Web runtime owner:** scope session cookies to the application context, reproduce Boot 4 error timestamp formatting and use the recorded Tomcat redirect convention on 7.2. Carry the wrapped servlet request into the controller and verify error dispatch. Keep native forwarded-header and SameSite configurations excluded until their complete cookie behaviour matches.
3. **Security owner:** address the declared S16 limit on Spring Framework 7.1 regex matching, or enforce a named unsupported region. The pack decision records that it omits Spring’s match-attempt bound. No resource-exhaustion reproduction was run.
4. **Generator and security owners:** apply the selected filter registration and deliver authentication events to application listeners, or refuse those dependencies by name. For mixed Go/Java applications, identify session-dependent operations and keep them under one owner or verify a shared-session implementation.
5. **Fixture owner:** keep the eight test-container media-type mismatches visible and compare response bodies on the shipping container. A test-container pass cannot substitute for a product replay.

**Coverage limits.** The independent matrix covers normal requests selected before recording. The standalone round 1 adversarial HTTP/encoder suite, exhaustive wildcard/firewall and credential variants, every relaxation setter, open-redirect attempts and CSRF misuse variations were not independently replayed. There was no standalone switch-user deployment, full pilot boot, concurrent-session implementation or cross-process session experiment. Of 44 JDBC exchanges with actual PostgreSQL traffic, 24 used the original custom schema. The other 20 used a new six-column account schema and separate direct/team authorities. Each line returned 200, 403, 401, 401 and 200 for the group member, direct-only member on the guarded resource, disabled account, locked account and direct-only member on the ordinary resource. All 64 SQL statements on the new schema matched across four lines. [Group-authority check](rt-security-round2/group-authorities.txt). The 24 method comparisons used the existing method-security proxy harness. The evidence supports the rejection above and does not certify the remaining security surface.

[Commands and reproduction setup](rt-security-round2/commands.md).
