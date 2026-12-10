# Results: reviewer's cases on commit 6f62023e

Raw outputs are in raw/, procedure in commands.md. MATCH means the test or trial passed (for config trials: the Java
and Go values in the TSV are equal). DIFFERS means it failed or the two values differ. No conclusions are drawn here.
Nothing was NOT RUN among the requested steps. No adaptation was made. Parent test TestRoundThree is reported FAIL by
go test on both lines only because of its subtest audit-point-projection (raw/step3-round3-<line>.json).

## The eleven named cases

| case | Boot 3.5 | Boot 4.2 |
|---|---|---|
| jdbc/audit-key-reuse | MATCH (raw/step3-round3-3.5.json:22) | MATCH (raw/step3-round3-4.2.json:22) |
| jdbc/r3-binary-matrix-audit-hstore | MATCH (raw/step2-matrix-3.5.json:23) | MATCH (raw/step2-matrix-4.2.json:23) |
| config trial minimum-idle | MATCH (raw/step4-config-3.5.tsv:1) | MATCH (raw/step4-config-4.2.tsv:1) |
| config trial relaxed | MATCH (raw/step4-config-3.5.tsv:16) | MATCH (raw/step4-config-4.2.tsv:17) |
| config trial environment | MATCH (raw/step4-config-3.5.tsv:18) | MATCH (raw/step4-config-4.2.tsv:18) |
| config trial idle-timeout | MATCH (raw/step4-config-3.5.tsv:28) | MATCH (raw/step4-config-4.2.tsv:15) |
| config trial max-lifetime | MATCH (raw/step4-config-3.5.tsv:3) | MATCH (raw/step4-config-4.2.tsv:3) |
| config trial datasource-name-timeout | MATCH (raw/step4-config-3.5.tsv:6) | MATCH (raw/step4-config-4.2.tsv:7) |
| jdbc/audit-keepalive-broken | MATCH (raw/step3-round3-3.5.json:7) | MATCH (raw/step3-round3-4.2.json:7) |
| jdbc/audit-point-projection | DIFFERS (raw/step3-round3-3.5.json:18) | DIFFERS (raw/step3-round3-4.2.json:18) |
| config trial env-driver | DIFFERS (raw/step4-config-3.5.tsv:9) | DIFFERS (raw/step4-config-4.2.tsv:9) |

## Step 1: stock suites (go test -json -count=1 ./rt/jdbc/... ./rt/tx/...)

### Boot line 3.5 (raw/step1-3.5.json, summary status raw/step1-3.5.status)

| package | passed tests | failed tests | skipped tests | package result |
|---|---|---|---|---|
| rt/jdbc | 184 | 0 | 0 | pass |
| rt/jdbc/internal/pgwire | 3 | 0 | 0 | pass |
| rt/jdbc/jdbctest | 0 | 0 | 0 | skip |
| rt/jdbc/jdbctest/harness | 0 | 0 | 0 | skip |
| rt/tx | 129 | 0 | 0 | pass |
| rt/tx/dao | 0 | 0 | 0 | skip |

Total test events: pass=316 fail=0 skip=0.

Fixture subtests (the subtest names carry no jdbc/, tx/ or txjpa/ prefix; the grouping is by parent test):

- rt/jdbc TestFixtures/*: pass = 175
- rt/tx TestFixtures/*: pass = 62
- rt/tx TestJPAFixtures/*: pass = 64

### Boot line 4.2 (raw/step1-4.2.json, summary status raw/step1-4.2.status)

| package | passed tests | failed tests | skipped tests | package result |
|---|---|---|---|---|
| rt/jdbc | 184 | 0 | 0 | pass |
| rt/jdbc/internal/pgwire | 3 | 0 | 0 | pass |
| rt/jdbc/jdbctest | 0 | 0 | 0 | skip |
| rt/jdbc/jdbctest/harness | 0 | 0 | 0 | skip |
| rt/tx | 129 | 0 | 0 | pass |
| rt/tx/dao | 0 | 0 | 0 | skip |

Total test events: pass=316 fail=0 skip=0.

Fixture subtests (the subtest names carry no jdbc/, tx/ or txjpa/ prefix; the grouping is by parent test):

- rt/jdbc TestFixtures/*: pass = 175
- rt/tx TestFixtures/*: pass = 62
- rt/tx TestJPAFixtures/*: pass = 64

## Steps 2 and 3 and 4: case table

Evidence column: `file:line` is the line of the final pass/fail event in the go test -json file (steps 2, 3) or the line in the config trial TSV (step 4). The same events as plain text are in the .txt file beside each .json.

| case | line | result | evidence |
|---|---|---|---|
| TestJpaOpenInViewBoundary | 3.5 | MATCH | raw/step3-round3-3.5.json:52 |
| jdbc/audit-keepalive-broken | 3.5 | MATCH | raw/step3-round3-3.5.json:7 |
| jdbc/audit-key-reuse | 3.5 | MATCH | raw/step3-round3-3.5.json:22 |
| jdbc/audit-point-projection | 3.5 | DIFFERS | raw/step3-round3-3.5.json:18 |
| tx/audit-deadline | 3.5 | MATCH | raw/step3-round3-3.5.json:26 |
| txjpa/audit-checked | 3.5 | MATCH | raw/step3-round3-3.5.json:46 |
| txjpa/audit-deadline | 3.5 | MATCH | raw/step3-round3-3.5.json:30 |
| txjpa/audit-mixed-0 | 3.5 | MATCH | raw/step3-round3-3.5.json:34 |
| txjpa/audit-mixed-3 | 3.5 | MATCH | raw/step3-round3-3.5.json:38 |
| txjpa/audit-mixed-4 | 3.5 | MATCH | raw/step3-round3-3.5.json:42 |
| txjpa/audit-sync-checked-rule | 3.5 | MATCH | raw/step3-round3-3.5.json:11 |
| jdbc/r3-binary-matrix-audit-array2 | 3.5 | MATCH | raw/step2-matrix-3.5.json:7 |
| jdbc/r3-binary-matrix-audit-bit | 3.5 | MATCH | raw/step2-matrix-3.5.json:11 |
| jdbc/r3-binary-matrix-audit-domain | 3.5 | MATCH | raw/step2-matrix-3.5.json:15 |
| jdbc/r3-binary-matrix-audit-enum | 3.5 | MATCH | raw/step2-matrix-3.5.json:19 |
| jdbc/r3-binary-matrix-audit-hstore | 3.5 | MATCH | raw/step2-matrix-3.5.json:23 |
| jdbc/r3-binary-matrix-audit-interval | 3.5 | MATCH | raw/step2-matrix-3.5.json:27 |
| jdbc/r3-binary-matrix-audit-json | 3.5 | MATCH | raw/step2-matrix-3.5.json:31 |
| jdbc/r3-binary-matrix-audit-jsonb | 3.5 | MATCH | raw/step2-matrix-3.5.json:35 |
| jdbc/r3-binary-matrix-audit-money | 3.5 | MATCH | raw/step2-matrix-3.5.json:39 |
| jdbc/r3-binary-matrix-audit-numeric | 3.5 | MATCH | raw/step2-matrix-3.5.json:43 |
| jdbc/r3-binary-matrix-audit-range | 3.5 | MATCH | raw/step2-matrix-3.5.json:47 |
| config trial baseline | 3.5 | MATCH | raw/step4-config-3.5.tsv:4 |
| config trial control-count | 3.5 | MATCH | raw/step4-config-3.5.tsv:7 |
| config trial control-idle | 3.5 | MATCH | raw/step4-config-3.5.tsv:29 |
| config trial control-lifetime | 3.5 | MATCH | raw/step4-config-3.5.tsv:8 |
| config trial control-pool-name | 3.5 | MATCH | raw/step4-config-3.5.tsv:5 |
| config trial datasource-name-timeout | 3.5 | MATCH | raw/step4-config-3.5.tsv:6 |
| config trial env-driver | 3.5 | DIFFERS | raw/step4-config-3.5.tsv:9 |
| config trial environment | 3.5 | MATCH | raw/step4-config-3.5.tsv:18 |
| config trial idle-timeout | 3.5 | MATCH | raw/step4-config-3.5.tsv:28 |
| config trial keepalive-time | 3.5 | MATCH | raw/step4-config-3.5.tsv:2 |
| config trial max-lifetime | 3.5 | MATCH | raw/step4-config-3.5.tsv:3 |
| config trial minimum-idle | 3.5 | MATCH | raw/step4-config-3.5.tsv:1 |
| config trial relaxed | 3.5 | MATCH | raw/step4-config-3.5.tsv:16 |
| config trial spring.datasource.dbcp2.max-total | 3.5 | MATCH | raw/step4-config-3.5.tsv:26 |
| config trial spring.datasource.generate-unique-name | 3.5 | MATCH | raw/step4-config-3.5.tsv:15 |
| config trial spring.datasource.hikari.leak-detection-threshold | 3.5 | MATCH | raw/step4-config-3.5.tsv:17 |
| config trial spring.datasource.hikari.login-timeout | 3.5 | MATCH | raw/step4-config-3.5.tsv:19 |
| config trial spring.datasource.name | 3.5 | MATCH | raw/step4-config-3.5.tsv:14 |
| config trial spring.datasource.tomcat.max-active | 3.5 | MATCH | raw/step4-config-3.5.tsv:25 |
| config trial spring.jpa.show-sql | 3.5 | MATCH | raw/step4-config-3.5.tsv:27 |
| config trial spring.sql.init.continue-on-error | 3.5 | MATCH | raw/step4-config-3.5.tsv:23 |
| config trial spring.sql.init.data-locations | 3.5 | MATCH | raw/step4-config-3.5.tsv:21 |
| config trial spring.sql.init.encoding | 3.5 | MATCH | raw/step4-config-3.5.tsv:22 |
| config trial spring.sql.init.schema-locations | 3.5 | MATCH | raw/step4-config-3.5.tsv:20 |
| config trial spring.sql.init.separator | 3.5 | MATCH | raw/step4-config-3.5.tsv:24 |
| TestJpaOpenInViewBoundary | 4.2 | MATCH | raw/step3-round3-4.2.json:52 |
| jdbc/audit-keepalive-broken | 4.2 | MATCH | raw/step3-round3-4.2.json:7 |
| jdbc/audit-key-reuse | 4.2 | MATCH | raw/step3-round3-4.2.json:22 |
| jdbc/audit-point-projection | 4.2 | DIFFERS | raw/step3-round3-4.2.json:18 |
| tx/audit-deadline | 4.2 | MATCH | raw/step3-round3-4.2.json:26 |
| txjpa/audit-checked | 4.2 | MATCH | raw/step3-round3-4.2.json:46 |
| txjpa/audit-deadline | 4.2 | MATCH | raw/step3-round3-4.2.json:30 |
| txjpa/audit-mixed-0 | 4.2 | MATCH | raw/step3-round3-4.2.json:34 |
| txjpa/audit-mixed-3 | 4.2 | MATCH | raw/step3-round3-4.2.json:38 |
| txjpa/audit-mixed-4 | 4.2 | MATCH | raw/step3-round3-4.2.json:42 |
| txjpa/audit-sync-checked-rule | 4.2 | MATCH | raw/step3-round3-4.2.json:11 |
| jdbc/r3-binary-matrix-audit-array2 | 4.2 | MATCH | raw/step2-matrix-4.2.json:7 |
| jdbc/r3-binary-matrix-audit-bit | 4.2 | MATCH | raw/step2-matrix-4.2.json:11 |
| jdbc/r3-binary-matrix-audit-domain | 4.2 | MATCH | raw/step2-matrix-4.2.json:15 |
| jdbc/r3-binary-matrix-audit-enum | 4.2 | MATCH | raw/step2-matrix-4.2.json:19 |
| jdbc/r3-binary-matrix-audit-hstore | 4.2 | MATCH | raw/step2-matrix-4.2.json:23 |
| jdbc/r3-binary-matrix-audit-interval | 4.2 | MATCH | raw/step2-matrix-4.2.json:27 |
| jdbc/r3-binary-matrix-audit-json | 4.2 | MATCH | raw/step2-matrix-4.2.json:31 |
| jdbc/r3-binary-matrix-audit-jsonb | 4.2 | MATCH | raw/step2-matrix-4.2.json:35 |
| jdbc/r3-binary-matrix-audit-money | 4.2 | MATCH | raw/step2-matrix-4.2.json:39 |
| jdbc/r3-binary-matrix-audit-numeric | 4.2 | MATCH | raw/step2-matrix-4.2.json:43 |
| jdbc/r3-binary-matrix-audit-range | 4.2 | MATCH | raw/step2-matrix-4.2.json:47 |
| config trial baseline | 4.2 | MATCH | raw/step4-config-4.2.tsv:4 |
| config trial control-count | 4.2 | MATCH | raw/step4-config-4.2.tsv:6 |
| config trial control-idle | 4.2 | MATCH | raw/step4-config-4.2.tsv:16 |
| config trial control-lifetime | 4.2 | MATCH | raw/step4-config-4.2.tsv:5 |
| config trial control-pool-name | 4.2 | MATCH | raw/step4-config-4.2.tsv:8 |
| config trial datasource-name-timeout | 4.2 | MATCH | raw/step4-config-4.2.tsv:7 |
| config trial env-driver | 4.2 | DIFFERS | raw/step4-config-4.2.tsv:9 |
| config trial environment | 4.2 | MATCH | raw/step4-config-4.2.tsv:18 |
| config trial idle-timeout | 4.2 | MATCH | raw/step4-config-4.2.tsv:15 |
| config trial keepalive-time | 4.2 | MATCH | raw/step4-config-4.2.tsv:2 |
| config trial max-lifetime | 4.2 | MATCH | raw/step4-config-4.2.tsv:3 |
| config trial minimum-idle | 4.2 | MATCH | raw/step4-config-4.2.tsv:1 |
| config trial relaxed | 4.2 | MATCH | raw/step4-config-4.2.tsv:17 |
| config trial spring.datasource.dbcp2.max-total | 4.2 | MATCH | raw/step4-config-4.2.tsv:28 |
| config trial spring.datasource.generate-unique-name | 4.2 | MATCH | raw/step4-config-4.2.tsv:19 |
| config trial spring.datasource.hikari.leak-detection-threshold | 4.2 | MATCH | raw/step4-config-4.2.tsv:20 |
| config trial spring.datasource.hikari.login-timeout | 4.2 | MATCH | raw/step4-config-4.2.tsv:21 |
| config trial spring.datasource.name | 4.2 | MATCH | raw/step4-config-4.2.tsv:14 |
| config trial spring.datasource.tomcat.max-active | 4.2 | MATCH | raw/step4-config-4.2.tsv:27 |
| config trial spring.jpa.show-sql | 4.2 | MATCH | raw/step4-config-4.2.tsv:29 |
| config trial spring.sql.init.continue-on-error | 4.2 | MATCH | raw/step4-config-4.2.tsv:26 |
| config trial spring.sql.init.data-locations | 4.2 | MATCH | raw/step4-config-4.2.tsv:23 |
| config trial spring.sql.init.encoding | 4.2 | MATCH | raw/step4-config-4.2.tsv:24 |
| config trial spring.sql.init.schema-locations | 4.2 | MATCH | raw/step4-config-4.2.tsv:22 |
| config trial spring.sql.init.separator | 4.2 | MATCH | raw/step4-config-4.2.tsv:25 |

## DIFFERS rows as printed

### jdbc/audit-point-projection, line 3.5 (raw/step3-round3-3.5.json:18)

```
=== RUN   TestRoundThree/jdbc/audit-point-projection
    cases_test.go:45: step 1 "point":
            spring: {"name":"point","value":{"type":"java.lang.String","value":"(1,2)"}}
            go:     {"name":"point","exception":{"class":"java.lang.UnsupportedOperationException","message":"rt/jdbc: reading a column of the geometric type point is not implemented"}}
--- FAIL: TestRoundThree/jdbc/audit-point-projection (0.06s)
```

### config trial env-driver, line 3.5 (raw/step4-config-3.5.tsv:9)

```
env-driver	PostgreSQL JDBC Driver	ERROR === RUN   TestConfigProbe
    config_test.go:37: rt/jdbc: data source URL property "applicationname" is not supported
--- FAIL: TestConfigProbe (0.00s)
FAIL
(lines 9-13 of raw/step4-config-3.5.tsv; the first field is the Java value, the second the Go value)
```

### jdbc/audit-point-projection, line 4.2 (raw/step3-round3-4.2.json:18)

```
=== RUN   TestRoundThree/jdbc/audit-point-projection
    cases_test.go:45: step 1 "point":
            spring: {"name":"point","value":{"type":"java.lang.String","value":"(1,2)"}}
            go:     {"name":"point","exception":{"class":"java.lang.UnsupportedOperationException","message":"rt/jdbc: reading a column of the geometric type point is not implemented"}}
--- FAIL: TestRoundThree/jdbc/audit-point-projection (0.24s)
```

### config trial env-driver, line 4.2 (raw/step4-config-4.2.tsv:9)

```
env-driver	PostgreSQL JDBC Driver	ERROR === RUN   TestConfigProbe
    config_test.go:37: rt/jdbc: data source URL property "applicationname" is not supported
--- FAIL: TestConfigProbe (0.00s)
FAIL
(lines 9-13 of raw/step4-config-4.2.tsv; the first field is the Java value, the second the Go value)
```

