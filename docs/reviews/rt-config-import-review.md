# Review of `rt/config`: `spring.config.import`

*Status: IN PROGRESS — Step 1 complete; Step 2 static scenarios recording on Boot 4.1.3 (`72/146` complete).*

Commits reviewed:
- `95ed5e56` (`rt/config: the spring.config.import scenario list, and recorder support for a second Boot line and a jar class path`)
- `9d1e15db` (`rt/config: a second batch of spring.config.import scenarios (group k), fixed before recording`)
- `90974ccd` (`rt/config: spring.config.import, held to 215 new fixtures recorded on Boot 4.1.3 and 4.2.0`)

## 1. Maker's check, older fixtures, and fixture genuineness (COMPLETE)

### Maker's checks (measured)
- `GOWORK=off go vet ./rt/config/...` — exit 0, 0 findings.
- `GOWORK=off go vet ./rt/config/testdata/recorder` — exit 0, 0 findings.
- `GOWORK=off go test -count=1 ./rt/config/...` — exit 0 (`rt/config` 12.865s, `rt/config/internal/snakeyaml` 3.735s).

### Older fixtures audit (measured via `git diff 95ed5e56~1 90974ccd`)
- Total fixtures in `rt/config/testdata/fixtures/`: **904** (689 pre-existing + 215 new `imp-*`).
- Exactly **18** of the 689 older fixtures were modified, and none of the other 671 were touched:
  - `r2-39-import-overridden-to-empty-by-cli`
  - `rev-01-import-yaml-list`, `rev-02-import-indexed-env`, `rev-03-import-json-array`, `rev-04-import-indexed-arg`, `rev-49-import-yaml-list-profile-file`
  - `unsupported-config-import`, `unsupported-config-import-active-on-profile-doc`, `unsupported-config-import-args`, `unsupported-config-import-defaults-indexed`, `unsupported-config-import-env`, `unsupported-config-import-env-trailing-underscore`, `unsupported-config-import-in-profile-file`, `unsupported-config-import-json`, `unsupported-config-import-json-in-arg`, `unsupported-config-import-kebab-camel-env`, `unsupported-config-import-properties-indexed`, `unsupported-config-import-relaxed-spelling`
- For each of these 18, `case.json` only removed `"unsupported": "spring.config.import"` and appended the conversion note to `"description"`. No inputs, queries, subs, or expectations of any other older fixture were altered or weakened.

### Byte-for-byte genuineness check (measured)
Re-recorded **48** committed fixtures in a scratch copy (`$(scratch-root)/jago-review-config-import-work/rerecord`, stripped of all `expected*.json` and `command*.txt` before recording) on BOTH **Spring Boot 4.2.0** (`spring-petclinic-4.0.0-SNAPSHOT.jar` `BOOT-INF/lib`) and **Spring Boot 4.1.3** (resolved in scratch via Gradle from `rt/config/testdata/recorder/boot-4.1`):
- **30 new `imp-*` fixtures** (3 per group across all 10 groups `a`–`k`):
  - Group a: `imp-a01-relative-optional`, `imp-a19-hint-properties`, `imp-a27-wildcard-file`
  - Group b: `imp-b02-mandatory-missing-file`, `imp-b04-on-not-found-ignore-arg`, `imp-b09-optional-then-mandatory-missing`
  - Group c: `imp-c06-yaml-list`, `imp-c11-application-json`, `imp-c18-root-and-config-declare`
  - Group d: `imp-d02-imported-vs-profile-file`, `imp-d08-cycle`, `imp-d22-three-levels`
  - Group e: `imp-e03-variant-vs-application-profile-file`, `imp-e08-variant-activates-profile`, `imp-e22-chain-with-variants`
  - Group f: `imp-f01-placeholder-same-file`, `imp-f05-placeholder-from-imported-file`, `imp-f13-placeholder-from-inactive-document`
  - Group g: `imp-g01-configtree-optional`, `imp-g05-vault-optional`, `imp-g17-classpath-star`
  - Group h: `imp-h03-pilot-beside-jar`, `imp-h06-pilot-all-five`, `imp-h09-pilot-profile-variant`
  - Group i: `imp-i02-env-location-yaml-hint`, `imp-i05-hint-encoding`, `imp-i09-on-cloud-platform-active`
  - Group k: `imp-k01-classpath-dotdot`, `imp-k24-three-levels-with-two-profiles`, `imp-k29-unicode-name-from-yaml`
- **All 18 converted older refusal fixtures** listed above.

Result:
- Boot 4.2.0 (`expected.json`, `command.txt`): **96/96 files matched byte for byte (`diffs=0`)**.
- Boot 4.1.3 (`expected-4.1.3.json`, `command-4.1.3.txt`): **96/96 files matched byte for byte (`diffs=0`)**.
- Audit of `rt/config/testdata/recorder/main.go` and `Recorder.java` confirms genuine Spring Boot invocations with no hand-editing or shortcuts.

## 2. Independent adversarial scenarios (78 total: 73 static + 5 dynamic)

Pre-run list fixed before execution in [scenarios.md](rt-config-import/scenarios.md).

- **Dynamic probes (measured on Boot 4.2.0 and Boot 4.1.3):**
  - `ri-22-loc-symlink-file-and-dedup`: **MATCH** (4.2.0 & 4.1.3) — both Boot and `rt/config` load both `real.properties` and symlink `link.properties` in identical order.
  - `ri-23-loc-absolute-existing-file`: **MATCH** (4.2.0 & 4.1.3) — both `file:<abs>/abs-extra.properties` and bare `<abs>/abs-bare.properties` match sources and values identically.
  - `ri-48a-unreadable-mandatory`: **MATCH** (4.2.0 & 4.1.3) — both fail with permission denied IO error.
  - `ri-48b-unreadable-optional`: **MATCH** (4.2.0 & 4.1.3) — `optional:` does not swallow permission denied; both fail with IO error.
  - `ri-61-pilot-real-java-jar`: **MATCH** (4.2.0 & 4.1.3) — real `java -jar` launch from separate working directory across all 7 placements (`nowhere=null`, `working-dir=null`, `beside-jar=null`, `inside-jar=from-jar`, `config-dir=null`, `config-wildcard-dir=null`, `all-six=from-jar`).
- **Static scenarios (`ri-01`..`ri-60`, 73 cases):** *recording on Boot 4.2.0 & 4.1.3 in scratch (72/146 done)*.

## 3. Residue audit (in progress)

- **Directory-backed classpath vs `file:` (measured):**
  - Confirmed via `javap` of `org.springframework.boot.context.config.StandardConfigDataResource.getUnderlyingFile` (Boot 4.2.0) and live measurement against Boot 4.2.0 and Boot 4.1.3 (`docs/reviews/rt-config-import/residue`): when `classpath` is a directory (`work/cp`), `application.properties` imports `classpath:/a.properties,b.properties`, and `b.properties` imports `file:cp/a.properties` (same underlying file), **Boot 4.2.0 and 4.1.3** deduplicate `file:cp/a.properties` against `classpath:/a.properties` and return `k = "from-b"`. **`rt/config`** loads `file:cp/a.properties` a second time above `b.properties` with no error and silently returns **`k = "from-a"`**.
  - Verdict on this entry: **SILENT DIFFERENCE** (not refused by name). Full residue judgement will be finalized alongside Step 2 findings.

## 4. Exported API callers (measured)

Callers outside `rt/config` found by grep:
- Production/library callers: `./cmd/jago/wiringcheck2.go` (`./cmd/jago`), `./internal/build/build.go` (`./internal/build`), `./rt/jdbc/jdbctest/suite.go` (`./rt/jdbc/jdbctest`).
- `GOWORK=off go build` exit codes: `./cmd/jago` = 0, `./internal/build` = 0, `./rt/jdbc/jdbctest` = 0. All build cleanly.
