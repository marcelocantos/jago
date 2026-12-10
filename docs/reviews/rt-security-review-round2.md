# Spring Security pack, independent review, round 2

The frozen integration revision is c0cabefcbf032cfbe032ecc329d6c6a91df5b1db. The latest change to the pack is 67ba1437c3a8c647b1f1a33bb07852fb7eb71309, following 5d2691a7. The reviewer is GPT-6.2 Astra. The [pre-run plan](rt-security-round2/pre-run.md) specifies the new comparison corpus.

## 1. Maker checks

**Measured.** The specific test reported as failing, `TestProbeTranslatesAndBuilds`, compiled its three Java probe classes, translated them into two Go files, and built the result with zero diagnostics. It passed at [the first rework](rt-security-round2/probe-first-rework.txt), [the pack head](rt-security-round2/probe-pack-head.txt), and [the frozen integration head](rt-security-round2/probe-integration.txt). These results supply no failing endpoint for a bisect or basis to assign this particular probe failure to the translator. The larger `TestModelProbeEveryMember` is a different test.

## 2. Round 1 findings

| Round 1 finding | Round 2 verdict and evidence |
| --- | --- |
| C1 restrictive wildcard and O2 permissive wildcard | Sourced repair. The new parser counts UTF-16 code units for the single-character element. The original wire inputs and JVM answers are identified in the provenance table. The requested independent whole-class verification is outstanding. |
| C2 empty password on Security 7 | Sourced repair. The version-selected encoder implementation rejects empty input on the 7.x lines. Each line now has its own JVM encoder recording. The independent credential-class sweep is outstanding. |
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
