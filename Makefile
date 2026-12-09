# Shared by several roles: add targets, do not rewrite others'.
# A go.work in the parent directory does not list this module.
export GOWORK := off

.PHONY: all build test vet gate

all: build

build:
	go build ./...

vet:
	go vet ./...

# The front end's annotation-processor test needs Lombok and MapStruct
# (see apt-libs below); tests that need Docker or a JDK fail without
# them rather than passing unrun.
test: apt-libs
	JAGO_APT_LIBS=$(APT_LIBS) go test ./...

# The standing gate: everything that can be checked without the
# corpus. Long; run it detached (cv -d -pool default -label gate gate).
gate: vet test

# --- oracle (owned by the oracle maker; see oracle/README.md) ----------
ORACLE_BIN := bin/jago-oracle
ORACLE_FIXTURE := oracle/fixture/ledger
ORACLE_SCRATCH ?= $(shell scratch-root 2>/dev/null || echo "$${TMPDIR:-/tmp}")
ORACLE_JAVA_HOME ?= $(or $(JAVA_HOME),$(shell /usr/libexec/java_home -v 21 2>/dev/null))

.PHONY: oracle-bin oracle-fixture oracle-vet oracle-test oracle-selftest oracle-selftest-full

oracle-bin:
	go build -o $(ORACLE_BIN) ./oracle/cmd/jago-oracle

oracle-fixture:
	JAVA_HOME="$(ORACLE_JAVA_HOME)" gradle -q -p $(ORACLE_FIXTURE) bootJar pgjdbc

oracle-vet:
	go vet ./oracle/...

oracle-test: oracle-fixture
	JAVA_HOME="$(ORACLE_JAVA_HOME)" go test ./oracle/...

# Acceptance items 1 and 3 of docs/design/oracle.md: record the fixture,
# derive noise, mutate every channel, replay a fresh JVM (no difference),
# replay the negative control (differences named).
oracle-selftest: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" oracle/selftest.sh "$(ORACLE_SCRATCH)"

# The self-test plus one real negative control per further channel
# (SQL, transaction, message, outbound); about twice as long.
oracle-selftest-full: oracle-fixture oracle-bin
	JAVA_HOME="$(ORACLE_JAVA_HOME)" ORACLE_BIN="$(ORACLE_BIN)" ORACLE_EXTRA_NEGATIVES=1 oracle/selftest.sh "$(ORACLE_SCRATCH)"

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

# --- rt/security (owned by the security pack maker; see rt/security/README.md) ---
# security-record re-records the fixtures from real Spring (JDK 21, gradle);
# pass SECURITY_BOOT=4.2.0 for another Boot line.
SECURITY_BOOT ?= 3.5.16
.PHONY: security-test security-record
security-test:
	go vet ./rt/security/...
	go test ./rt/security/...

security-record:
	go run ./rt/security/testdata/recorder/driver -boot $(SECURITY_BOOT)

# --- census (target T7) --------------------------------------------------
# Fetches and builds every corpus service that is not held out, under
# scratch, and writes docs/census. Long: run it detached
# (cv -d -label census census).
CENSUS_WORK := $(shell scratch-root)/jago-census
.PHONY: census
census:
	go build -o bin/jago ./cmd/jago
	bin/jago census -corpus corpus/corpus.yaml -work $(CENSUS_WORK) -o docs/census
