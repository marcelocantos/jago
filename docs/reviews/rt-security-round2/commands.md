# Reproducing the measured checks

Run from the project checkout, using JDK 21, Docker, Gradle 9 and the Go toolchain in the pinned module. The initial worktree was detached at c0cabefcbf032cfbe032ecc329d6c6a91df5b1db. The Go product revision stays frozen. Only the tagged review tests and unedited translator output are added to that temporary checkout.

```sh
d="$PWD/docs/reviews/rt-security-round2"
f="$(scratch-root)/jago-review-sec-r2"
w="$(scratch-root)/jago-review-sec-r2-work"
git worktree add --detach --lock --reason "review under scratch-root" "$f" c0cabefcbf032cfbe032ecc329d6c6a91df5b1db
mkdir -p "$w/bin" "$w/tmp" "$w/gradle" "$w/go-records"
export GOWORK=off REVIEW_WORK="$w" REVIEW_DATA="$w/data" REVIEW_GO_RECORDS="$w/go-records"
export JAVA_HOME="$(/usr/libexec/java_home -v 21)" TMPDIR="$w/tmp"
export GRADLE_USER_HOME="$w/gradle" GRADLE_RO_DEP_CACHE="$HOME/.gradle/caches"
cat > "$w/bin/scratch-root" <<'SH'
#!/bin/sh
printf '%s\n' "$REVIEW_WORK"
SH
cat > "$w/bin/docker" <<'SH'
#!/bin/sh
if [ "$1" = run ]; then
    shift
    exec /opt/homebrew/bin/docker run --label jago-review "$@"
fi
exec /opt/homebrew/bin/docker "$@"
SH
chmod +x "$w/bin/scratch-root" "$w/bin/docker"
export PATH="$w/bin:$PATH"
cd "$f"
go vet ./rt/security/...
go test -v -count=1 -timeout 30m ./rt/security/...
go test -v -count=1 -run TestSecuritySeam ./rt/web/webjava
go build -o "$w/round1-verifier" ./docs/reviews/rt-security/go/verify
"$w/round1-verifier" -only-probes
```

The first two cv submissions (1636 and 1637) waited for a slot. They were cancelled while queued and replaced with foreground runs. For the two historical pilot-probe checks, git archive supplied go.mod, go.sum, rt, packs, internal, cmd, oracle and jago.go at each rework revision. The command in each archived tree was `go test -v -count=1 -run '^TestProbeTranslatesAndBuilds$' ./rt/security`. The read-only Gradle dependency cache was shared. Each Gradle project cache and writable user home lived under the review scratch directory.

## JVM recordings

```sh
mkdir -p "$w/data/requests"
cp -R rt/security/testdata/recorder rt/security/testdata/adv-jdbc "$w/data/"
mkdir -p "$w/data/recorder/src/shared/java/probe"
cp "$d"/ReviewChains.java "$d"/ReviewLogin.java "$d"/ReviewController.java "$w/data/recorder/src/shared/java/probe/"
cp "$d"/*Profile.java "$w/data/recorder/src/boot3/java/recorder/config/"
cp "$d"/application-review-*.properties "$w/data/recorder/src/main/resources/"
mkdir -p "$w/data/pilot"
cp "$d"/groups/*.sql "$w/data/pilot/"
cp "$d"/groups/GroupConfig.java "$w/data/recorder/src/boot3/java/recorder/config/"
cp "$d"/groups/*.properties "$w/data/recorder/src/main/resources/"
cp "$d"/groups/*.txt "$w/data/requests/"
cp "$d"/review-*.txt "$d"/variations/*.txt "$w/data/requests/"
for boot in 3.5.16 4.0.2 4.1.2 4.2.0; do
  profiles=review-matrix,review-cookie,review-session,review-login,adv-basic,adv-headers,adv-logout,adv-method,adv-jdbc,pilot-review-groups
  if [ "$boot" = 4.0.2 ]; then profiles="$profiles,review-model"; fi
  go run ./rt/security/testdata/recorder/driver -boot "$boot" -profiles "$profiles" -dir "$w/data" -scratch "$w/variants-build" || exit 1
done
```

The review ran these same recorder profiles in smaller batches. The recorder boots a separate Spring application for each profile, records the actual HTTP replies and runs PostgreSQL for adv-jdbc. Its default fixture normalization is visible in rt/security/sectest/fixture.go. Only expected, synthetic test users appear in these recordings.

## Translation and Go replay

```sh
mkdir -p "$w/model-good/src/probe" "$w/model-good/out" "$w/model-bad/src/probe" "$f/.review-r2-generated"
cp "$d"/ReviewChains.java "$d"/ReviewController.java "$w/model-good/src/probe/"
uv run --no-project python "$d/prepare_probe.py" "$f" "$w/model-overlay"
REVIEW_MODEL_SRC="$w/model-good/src" JAGO_SECURITY_PROBE_OUT="$w/model-good/out" go test -overlay "$w/model-overlay/overlay.json" -v -count=1 -run '^TestProbeTranslatesAndBuilds$' ./rt/security
cp "$w/model-good/out/"*.go "$d"/translated/*.go "$f/.review-r2-generated/"
cp "$d/ReviewLogin.java" "$d/ReviewUnsupported.java" "$w/model-bad/src/probe/"
REVIEW_MODEL_SRC="$w/model-bad/src" go test -overlay "$w/model-overlay/overlay.json" -v -count=1 -run '^TestProbeTranslatesAndBuilds$' ./rt/security
```

The review compiled the full form chain and the independent one-member unsupported methods in separate invocations of the same overlay. The diagnostic runs are expected to exit nonzero. The baseline build listed only ReviewChains and ReviewController. The member list comes from the translator's Result.Uses, filtered by model ownership.

```sh
go test -tags jagoreview -v -count=1 ./.review-r2-generated
cp "$d"/pack/*_test.go "$f/rt/security/"
go test -tags jagoreview -v -count=1 -run '^TestReview(Variations|Negotiation|Services|Groups)$' ./rt/security
REVIEW_PROPERTIES="$d/properties.tsv" go test -tags jagoreview -v -count=1 "$d/replay/startup_test.go"
uv run --no-project python "$d/tabulate.py" > "$w/outcomes.tsv"
cmp "$w/outcomes.tsv" "$d/outcomes.tsv"
```

The replay tests exit nonzero on the documented HTTP differences. The service tests for method authorization and PostgreSQL additionally compare the SQL transcripts. The ledger generator reads the compressed recordings in this directory and operates offline. The single translated controller exchange has its own paired recording and Go test transcript, and appears in the same outcome ledger.

For historical attribution the same pilot probe was run on 4ee74f05 and e92296f4. The runtime-only command was `go build ./rt/java` at 308f6ccf and its parent. The historical builds used a private GOCACHE after a shared-cache object disappeared during linking. The PostgreSQL group recorder on Boot 3.5 was retried after the same transient cache fault.
