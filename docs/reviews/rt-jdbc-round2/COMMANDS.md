# Commands run during Round 2 review of `rt/jdbc` and `rt/tx`

All scratch directories are created under `$(scratch-root)` (`/Volumes/Storage/worktrees/jago-review-jdbc-r2-*`) with private Gradle caches and removed on completion. All Docker containers started directly by the review are labeled `jago-review` and removed after use.

## Step 1: Maker's check & go vet

```sh
GOWORK=off go vet ./rt/jdbc/... ./rt/tx/...
# Exit 0

id=$(timeout 590 cv -d -wait -label review-jdbc-r2-test jdbc-test)
# cv job 1116: PASS in 1m17s (rt/jdbc 57.207s, rt/jdbc/internal/pgwire 0.286s, rt/tx 47.240s)

JAGO_JDBC_BOOT_LINE=4.2 GOWORK=off go test -count=1 ./rt/jdbc/... ./rt/tx/...
# Exit 0 in 36s (rt/jdbc 33.077s, rt/jdbc/internal/pgwire 0.050s, rt/tx 34.145s)
```
