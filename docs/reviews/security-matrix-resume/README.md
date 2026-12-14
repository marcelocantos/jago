# Boot 4.2 CSP chain and OPTIONS replay

Measured by Astra on 15 December 2026. This is maker evidence. The pack
verdict remains with the independent reviewer.

## Matrix

The fresh 4.2.0 JVM (cv 4110, JDK 21) installed the nonce generator in
all five CSP chains, before HeaderWriterFilter, in both review-matrix
and review-cookie. Their lists of 25 chains compare byte for byte.
The two fresh HTTP recordings compare byte for byte with their respective
originals in ../rt-security-round2/recordings.tar.gz. Only the old
matrix chain file lacks the five filters. Its SHA-256 starts 8ac6261e,
the new one and both cookie lists start 12bfea1f.

In spring-security-config-7.2.0.jar on this recorder's classpath,
javap -c -p on org.springframework.security.config.annotation.web.configurers.HeadersConfigurer
shows configure adding the nonce filter when contentSecurityPolicy
is non-null (offsets 13–35). The review profiles import the same
ReviewChains. The reason the historical log differs is unknown.
The pack is correct on the fresh witness. Keep the refusal against
the historical chain, without relaxing the comparison.

To reproduce, follow the round-two commands under “JVM recordings”
with a private Gradle cache, Boot 4.2.0, ReviewChains, ReviewController,
ReviewProfile, CookieProfile and the two review-matrix and review-cookie
request lists. The driver writes fixtures/boot-4.2. Compare both JSON
files with spring/boot-4.2 in the archive. This directory retains the
new matrix chain and matcher lists separately from the original archive.

Copy the Go files (strip the .txt suffix except for translate.go.txt,
which is not used) and module file from ../rt-security-repair-check/harness
to scratch. Set the module replacement to the checkout and copy go.sum.
Use R2_ROOT pointing to a scratch directory with spring/boot-4.2
containing the fresh fixtures, R2_REQUESTS pointing to the round-two
review directory and R3_OUT to a scratch results directory. Run
`go test -count=1 -run '^(TestMatrix|TestCookie)$/^4\.2$' .` with
GOWORK=off. Read the tallies. A startup refusal alone does not fail
the harness. The matrix matched 400/400 and the cookie control 3/3.

## OPTIONS

Use the same harness with R3_REVIEW pointing to a scratch copy of
../rt-security-round3 with recordings/r3-recordings.tar.gz unpacked
under recordings. Run `go test -count=1 -run '^TestR3$' .` and inspect
the TSV rows. On each of 3.5, 4.0, 4.1 and 4.2 the recorded r3.txt:207
now matches, as does r3.txt:211. The single OTHER on each line is the
known catch-all route for GET /error (r3.txt:202, JVM 500, harness 200).
There are no other differing rows. The standing TestPreflightCommit
checks the same header values through the basic chain on all four lines.

## Method profile

Grok 4.7 recorded the missing Boot 4.2 chain in cv 4112 (8d5e2dca).
Astra then ran the original method harness. In a new scratch R2_ROOT,
put the archive's unchanged adv-method.json and the new
[chain](../security-resume/out/adv-method.chains.txt) in spring/boot-4.2.
Use the same R2_REQUESTS and R3_OUT as above. Run
`go test -count=1 -v -run '^TestAdvMethod$/^4\.2$' .` in the harness.
The [six rows](adv-method-4.2.tsv) matched, including the 403 control.
Only the chain was freshly recorded. The exchange expectations still
come from the reviewer's original JVM. Its empty chain file is untouched.
