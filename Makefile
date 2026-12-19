# Shared by several roles: add targets, do not rewrite others'.
# A go.work in the parent directory does not list this module.
export GOWORK := off

.PHONY: all build test vet gate closure-check release-cross-build confidential-check test-times-selftest

# rt/security keeps Go's default 10 minute package timeout. The rest keep
# master's 30 minutes: cmd/jago compiles and boots Spring fixtures, about
# 8.6 minutes under a shared load near 100. The time check warns from half
# of each limit and fails from four fifths (scripts/check-test-times).
# Raising a timeout is not the answer to a slow package.
GATE_SECURITY_TIMEOUT := 10m
GATE_SECURITY_TIMEOUT_SECONDS := 600
GATE_TEST_TIMEOUT := 30m
GATE_TEST_TIMEOUT_SECONDS := 1800

all: build

build:
	go build ./...

vet:
	go vet ./...

# The front end's annotation-processor test needs Lombok and MapStruct
# (see apt-libs below); tests that need Docker or a JDK fail without
# them rather than passing unrun.
# External Spring jars aren't inputs of Go's result cache. Always run
# that package, then let Go cache the rest, including its subpackages.
# cmd/jago compiles and boots Spring fixtures on a JVM, the starter
# witnesses among them: about 3 minutes on an idle machine, 8.6 under a
# shared load near 100, and over Go's default 10 minutes in a full run
# at that load (18 Dec 2026). The timeout is for that, not a budget.
#
# The output is kept, and scripts/check-test-times reads it after the run:
# a package whose test time is half the timeout is a warning in the gate's
# output, four fifths fails the gate. It runs even when a test failed, so a
# timeout is reported as the share of the limit it was.
test: apt-libs starter-classpaths
	@sec=$$(mktemp); log=$$(mktemp); trap 'rm -f "$$sec" "$$sec.rc" "$$log" "$$log.rc"' EXIT; rc=0; \
		run() { logf=$$1; shift; ( "$$@"; echo $$? > "$$logf.rc" ) 2>&1 | tee -a "$$logf"; return $$(cat "$$logf.rc"); }; \
		run "$$sec" go test -count=1 -timeout $(GATE_SECURITY_TIMEOUT) ./rt/security || rc=$$?; \
		if [ $$rc = 0 ]; then \
			rest=$$(go list -f '{{if ne .ImportPath "github.com/marcelocantos/jago/rt/security"}}{{.ImportPath}}{{end}}' ./...) && \
			test -n "$$rest" && run "$$log" env JAGO_APT_LIBS=$(APT_LIBS) $(STARTER_ENV) go test -timeout $(GATE_TEST_TIMEOUT) $$rest || rc=$$?; \
		fi; \
		scripts/check-test-times $(GATE_SECURITY_TIMEOUT_SECONDS) < "$$sec" || rc=$$?; \
		scripts/check-test-times $(GATE_TEST_TIMEOUT_SECONDS) < "$$log" || rc=$$?; \
		exit $$rc

# The check's own test, in the gate ahead of the suite.
test-times-selftest:
	scripts/check-test-times.selftest

# The public starter witnesses (cmd/jago/testdata/try-starters): their
# class paths, resolved with Maven from the POMs into the scratch root
# and reused while the POM is unchanged. The test target requires them
# (JAGO_REQUIRE_STARTER_FIXTURES), so a missing one fails the gate
# instead of skipping its tests. MVN is a Maven: mvn on PATH, else the
# wrapper distributions under ~/.m2.
STARTER_CP := $(shell scratch-root)/jago-starter-classpaths
MVN ?= $(or $(shell command -v mvn 2>/dev/null),$(lastword $(sort $(wildcard $(HOME)/.m2/wrapper/dists/apache-maven-3.*/*/bin/mvn $(HOME)/.m2/wrapper/dists/apache-maven-3.*/*/*/bin/mvn))))
STARTER_ENV := JAGO_REQUIRE_STARTER_FIXTURES=1 JAGO_TEMPORAL_FIXTURE_CLASSPATH=$(STARTER_CP)/temporal.txt JAGO_OTEL_FIXTURE_CLASSPATH=$(STARTER_CP)/otel.txt

.PHONY: starter-classpaths
starter-classpaths: $(STARTER_CP)/temporal.txt $(STARTER_CP)/otel.txt

# Maven writes the file only when it resolves the whole class path.
$(STARTER_CP)/%.txt: cmd/jago/testdata/try-starters/%/pom.xml
	@test -n "$(MVN)" || { echo "starter-classpaths needs Maven to resolve $<: set MVN" >&2; exit 1; }
	mkdir -p $(STARTER_CP)
	JAVA_HOME="$(ORACLE_JAVA_HOME)" "$(MVN)" -B -q -f $< dependency:build-classpath -Dmdep.outputFile=$@

# Check callback reachability before provisioning the integration suite.
closure-check:
	go test ./internal/closure ./internal/classfile

# Binaries this release ships. darwin/amd64 is the Intel half of the
# macOS universal binary; the other three are the release
# platforms. blake2b's amd64 file imports golang.org/x/sys/cpu, which
# an arm64 tidy never records, so go.sum can miss it until one of
# these builds. -mod=readonly fails instead of filling the sum in.
# Keep this list in step with .github/workflows/release.yml.
RELEASE_PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

release-cross-build:
	@set -e; \
	for pair in $(RELEASE_PLATFORMS); do \
		os=$${pair%/*}; arch=$${pair#*/}; \
		echo "release-cross-build $$os/$$arch"; \
		GOWORK=off CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -mod=readonly -o /dev/null ./cmd/jago; \
	done

# Cheap confidentiality scan: tracked files against the local term list
# at ~/.config/confidential-terms (mode 600). The list is never
# committed. Runs first so a leak fails in seconds, before the suite.
confidential-check:
	scripts/confidential-check.sh

# The standing gate: everything that can be checked without the
# corpus. Long; run it detached (cv -d -pool default -label gate gate).
# confidential-check is first: a leak fails in seconds, before the
# suite. The cross-build is next: a missing sum fails in seconds.
# baseline-check refuses a floor, a typical time or a
# volume counter that was loosened without a logged reason
# (cvfile.baseline.json).
gate:
	@set -e; \
		head=$$(git rev-parse HEAD); tree=$$(git rev-parse "$$head^{tree}"); \
		echo "starting gate commit=$$head tree=$$tree"; \
		test -z "$$(git status --porcelain)" || { echo "gate needs a clean checkout" >&2; exit 1; }; \
		test -z "$$JAGO_SECURITY_CONFIG$$JAGO_SECURITY_BOOT$$JAGO_SECURITY_DIFF_BOOT$$JAGO_SECURITY_DIFF_PAIRS$$JAGO_SECURITY_PROBE_BOOTS$$JAGO_SECURITY_TRACK_ONLY$$JAGO_SECURITY_WRITE_REFUSALS" || \
			{ echo "remove security test selectors before gating" >&2; exit 1; }; \
		$(MAKE) confidential-check; \
		$(MAKE) test-times-selftest release-cross-build closure-check vet oracle-fixture test; \
		cv -baseline-check; \
		test "$$(git rev-parse HEAD)" = "$$head" && test -z "$$(git status --porcelain)" || \
			{ echo "gate checkout changed" >&2; exit 1; }; \
		echo "gate-tree $$tree commit=$$head"

# --- oracle (owned by the oracle maker; see oracle/README.md) ----------
ORACLE_BIN := bin/jago-oracle
ORACLE_FIXTURE := oracle/fixture/ledger
ORACLE_SCRATCH ?= $(shell scratch-root 2>/dev/null || echo "$${TMPDIR:-/tmp}")
ORACLE_JAVA_HOME ?= $(or $(JAVA_HOME),$(shell /usr/libexec/java_home -v 21 2>/dev/null))

.PHONY: oracle-bin oracle-fixture oracle-vet oracle-test oracle-race oracle-selftest oracle-selftest-full oracle-selftest-single oracle-selftest-concurrent oracle-selftest-concurrent-loaded

oracle-bin:
	go build -o $(ORACLE_BIN) ./oracle/cmd/jago-oracle

oracle-fixture:
	JAVA_HOME="$(ORACLE_JAVA_HOME)" gradle -q -p $(ORACLE_FIXTURE) bootJar pgjdbc

oracle-vet:
	go vet ./oracle/...

oracle-test: oracle-fixture
	JAVA_HOME="$(ORACLE_JAVA_HOME)" go test ./oracle/...

# The race detector over every oracle package, not only runner and
# compare. A data race fails the run, including proxy shutdown.
oracle-race:
	go test -race -count=1 ./oracle/...

# Acceptance items 1 and 3 of docs/design/oracle.md: record the fixture,
# derive noise, mutate every channel, replay a fresh JVM (no difference),
# replay the negative control (differences named).
oracle-selftest: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/selftest.sh "$(ORACLE_SCRATCH)"

# The self-test plus real negative controls (one per further channel, a
# producer that outlives the broker outage, wrong clocks, wrong id
# generators, row order), the late-event positive control, and the
# single-case checks of oracle-selftest-single; several times as long.
oracle-selftest-full: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" ORACLE_EXTRA_NEGATIVES=1 oracle/selftest.sh "$(ORACLE_SCRATCH)"
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/selftest-single.sh "$(ORACLE_SCRATCH)"

# Generated values on a reference of one case: a fresh JVM passes; a clock
# a second late, whole-second instants, a constant id and an id derived
# from the request are each reported.
oracle-selftest-single: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/selftest-single.sh "$(ORACLE_SCRATCH)"

# Two self-tests at once: runs on one machine must not disturb each other.
oracle-selftest-concurrent: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/selftest-concurrent.sh "$(ORACLE_SCRATCH)"

# The same with a deliberate CPU and disk load beside it (see
# oracle/selftest-concurrent.sh: ORACLE_LOAD_CPU spinning processes, 8 by
# default, and ORACLE_LOAD_IO loops writing, syncing and reading 512 MiB,
# 2 by default).
oracle-selftest-concurrent-loaded: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" ORACLE_LOAD=1 oracle/selftest-concurrent.sh "$(ORACLE_SCRATCH)"

# The whole gate series as one job: five concurrent self-tests (two
# beside a deliberate load) and the full self-test, one after another.
.PHONY: oracle-gate-series
oracle-gate-series: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/gate-series.sh "$(ORACLE_SCRATCH)"

# Lombok and MapStruct for the front end's annotation-processor test.
# They are fetched into a scratch directory, never into the repository.
APT_LIBS := $(shell scratch-root)/jago-apt-libs
.PHONY: apt-libs frontend-apt-test
apt-libs:
	mkdir -p $(APT_LIBS)
	test -f $(APT_LIBS)/lombok.jar || curl -fsSL -o $(APT_LIBS)/lombok.jar https://repo1.maven.org/maven2/org/projectlombok/lombok/1.18.40/lombok-1.18.40.jar
	test -f $(APT_LIBS)/mapstruct.jar || curl -fsSL -o $(APT_LIBS)/mapstruct.jar https://repo1.maven.org/maven2/org/mapstruct/mapstruct/1.6.3/mapstruct-1.6.3.jar
	test -f $(APT_LIBS)/mapstruct-processor.jar || curl -fsSL -o $(APT_LIBS)/mapstruct-processor.jar https://repo1.maven.org/maven2/org/mapstruct/mapstruct-processor/1.6.3/mapstruct-processor-1.6.3.jar

frontend-apt-test: apt-libs
	JAGO_APT_LIBS=$(APT_LIBS) go test ./internal/frontend/

# --- web and JSON packs (rt/web, rt/json) ------------------------------
# Re-recording their fixtures from real Spring is the cvfile target
# web-record (it boots a JVM per profile); see rt/web/README.md.
.PHONY: web-test
web-test:
	go vet ./rt/web/... ./rt/json/...
	go test ./rt/web/... ./rt/json/...

# --- JDBC and transaction packs (rt/jdbc, rt/tx) ------------------------
# The tests replay scenarios against fixtures recorded from real Spring
# and need Docker (a PostgreSQL container labelled jago-jdbc).
# Re-recording is the cvfile target jdbc-record; see rt/jdbc/README.md.
.PHONY: jdbc-test
jdbc-test:
	go vet ./rt/jdbc/... ./rt/tx/...
	go test -count=1 ./rt/jdbc/... ./rt/tx/...
	JAGO_JDBC_BOOT_LINE=4.2 go test -count=1 ./rt/jdbc/... ./rt/tx/...

# --- rt/security (owned by the security pack maker; see rt/security/README.md) ---
# security-record re-records the fixtures from real Spring (JDK 21, gradle)
# on every recorded Boot line; SECURITY_BOOTS=4.1.2 narrows it.
SECURITY_BOOTS ?= 3.5.16 4.0.2 4.1.2 4.2.0
.PHONY: security-test security-record
security-test:
	go vet ./rt/security/...
	go test -count=1 -timeout 180m ./rt/security/...

security-record:
	for b in $(SECURITY_BOOTS); do go run ./rt/security/testdata/recorder/driver -boot $$b || exit 1; done

# --- census (target T7) --------------------------------------------------
# Fetches and builds every corpus service that is not held out, under
# scratch, and writes docs/census. Long: run it detached
# (cv -d -label census census).
CENSUS_WORK := $(shell scratch-root)/jago-census
.PHONY: census
census:
	go build -o bin/jago ./cmd/jago
	bin/jago census -corpus corpus/corpus.yaml -work $(CENSUS_WORK) -o docs/census

# --- spring-petclinic-rest reference (see corpus/suites/spring-petclinic-rest/README.md)
# Rebuilds spring-petclinic-rest at the frozen revision under scratch,
# with a private Maven cache, then re-records the JVM reference:
# record, noise from two control runs, and three fresh-JVM replays.
# This service is not the pilot. The pilot is reitti.
# Long: cv -d -pool default -label petclinic-rest-reference petclinic-rest-reference.
PILOT_REV := 476026ae8bc519b197bc70d55f936b3c6449972d
PILOT_REPO := https://github.com/spring-petclinic/spring-petclinic-rest
PILOT_JAR_NAME := spring-petclinic-rest-4.0.2.jar

.PHONY: pilot-jar petclinic-rest-reference

pilot-jar:
	root="$$(scratch-root)/jago-clerk-pilot"; \
	mkdir -p "$$root/cache/m2"; \
	if [ ! -d "$$root/.git" ]; then \
		git clone --filter=blob:none $(PILOT_REPO) "$$root"; \
	fi; \
	git -C "$$root" fetch origin $(PILOT_REV); \
	git -C "$$root" checkout --detach $(PILOT_REV); \
	export JAVA_HOME="$$(/usr/libexec/java_home -v 21)"; \
	export JAGO_CACHE="$$root/cache"; \
	cd "$$root" && chmod +x mvnw && ./mvnw -B -DskipTests package -Dmaven.repo.local="$$JAGO_CACHE/m2" && \
	test -f "$$root/target/$(PILOT_JAR_NAME)"

petclinic-rest-reference: pilot-jar oracle-bin
	set -e; \
	root="$$(scratch-root)/jago-clerk-pilot"; \
	export JAVA_HOME="$$(/usr/libexec/java_home -v 21)"; \
	export PILOT_JAR="$$root/target/$(PILOT_JAR_NAME)"; \
	test -f "$$PILOT_JAR"; \
	$(ORACLE_BIN) record --suite corpus/suites/spring-petclinic-rest/suite.yaml --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml --out corpus/suites/spring-petclinic-rest/reference; \
	$(ORACLE_BIN) noise --suite corpus/suites/spring-petclinic-rest/suite.yaml --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml --ref corpus/suites/spring-petclinic-rest/reference --out corpus/suites/spring-petclinic-rest/reference/noise.json --controls 2; \
	rm -rf corpus/suites/spring-petclinic-rest/reference/noise.json.controls; \
	mkdir -p corpus/suites/spring-petclinic-rest/reports; \
	$(ORACLE_BIN) replay --suite corpus/suites/spring-petclinic-rest/suite.yaml --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml --ref corpus/suites/spring-petclinic-rest/reference --noise corpus/suites/spring-petclinic-rest/reference/noise.json --report corpus/suites/spring-petclinic-rest/reports/replay-1.json; \
	rm -rf corpus/suites/spring-petclinic-rest/reports/replay-1.json.recording corpus/suites/spring-petclinic-rest/reports/replay-1.json.recording.repeat; \
	$(ORACLE_BIN) replay --suite corpus/suites/spring-petclinic-rest/suite.yaml --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml --ref corpus/suites/spring-petclinic-rest/reference --noise corpus/suites/spring-petclinic-rest/reference/noise.json --report corpus/suites/spring-petclinic-rest/reports/replay-2.json; \
	rm -rf corpus/suites/spring-petclinic-rest/reports/replay-2.json.recording corpus/suites/spring-petclinic-rest/reports/replay-2.json.recording.repeat; \
	$(ORACLE_BIN) replay --suite corpus/suites/spring-petclinic-rest/suite.yaml --stand corpus/suites/spring-petclinic-rest/stand-jvm.yaml --ref corpus/suites/spring-petclinic-rest/reference --noise corpus/suites/spring-petclinic-rest/reference/noise.json --report corpus/suites/spring-petclinic-rest/reports/replay-3.json; \
	rm -rf corpus/suites/spring-petclinic-rest/reports/replay-3.json.recording corpus/suites/spring-petclinic-rest/reports/replay-3.json.recording.repeat

# The translator's differential generators (internal/translate/README.md,
# "Generators"). translate-diff replays every family's committed JVM traces
# through the translated generators and checks the JDK model's coverage
# table, without a JVM; translate-gen-record rewrites the traces from the
# committed seeds on JDK 21 (and JDK 25 with JAGO_JAVA25_HOME set);
# translate-gen-check re-runs the JVM and fails if a trace's digest moved.
.PHONY: translate-diff translate-gen-record translate-gen-check translate-test
translate-diff:
	GOWORK=off go test -count=1 -run 'TestGenerators|TestJDKCoverage' ./internal/translate/

translate-gen-record:
	GOWORK=off go run ./internal/translate/record -gen

translate-gen-check:
	GOWORK=off go run ./internal/translate/record -gen-check

translate-test:
	GOWORK=off go vet ./internal/translate/... ./rt/java/...
	GOWORK=off go test -count=1 ./internal/translate/... ./rt/java/...

# --- server-rendered pages and forms (rt/view, rt/form, T29.7) ----------
# The tests compare with responses recorded from PetClinic's jar; no JVM.
.PHONY: form-test
form-test:
	go vet ./rt/view/... ./rt/form/...
	go test -count=1 ./rt/view/... ./rt/form/...

# Seeds faults into rt/form one at a time (go test -overlay; the tree is
# not edited) and requires a test to fail for each.
.PHONY: form-mutate
form-mutate:
	go run ./rt/form/internal/mutate
