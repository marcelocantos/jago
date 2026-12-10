# Reproduce round 15

The two products built from clean detached worktrees. Their Go build metadata recorded `vcs.modified=false` at `a62ef3b79536bd10acd2ff346b0dd426b71f5b3c` and `73e7ee4138e4671f4146f89040d3bc88008e24ec`. The disk and census inputs were read-only. The first-party module inventory, scanner trace and framework API inventory were generated independently of the sweep. All service launches used the archived application, disposable infrastructure, loopback HTTP and Temurin 21.0.13.1. Only the JVM received the listener and tracer.

From the project root on the review machine, use fresh scratch and unused container names.

```bash
export GOWORK=off PYTHONDONTWRITEBYTECODE=1 GOMAXPROCS=3 JAVA_TOOL_OPTIONS=-XX:ActiveProcessorCount=3
export PATH="$HOME/.py/bin:$PATH"
d="$PWD/docs/reviews/T4-round15"
w="$(scratch-root)/jago-review-t4r15"
old="$(scratch-root)/jago-review-t4r15-old"
s="$(scratch-root)/jago-review-t4r15-data"
c="$(scratch-root)/jago-census"
git worktree add --lock --reason 'review under scratch-root' "$w" a62ef3b7
git worktree add --lock --reason 'review under scratch-root' "$old" 73e7ee41
mkdir "$s"
(cd "$w" && GOWORK=off go build -o bin/jago ./cmd/jago && GOWORK=off go version -m bin/jago)
(cd "$old" && GOWORK=off go build -o bin/jago ./cmd/jago && GOWORK=off go version -m bin/jago)
```

These are the payloads. Long payloads ran under `timeout 590 cv -d -wait -label NAME -- COMMAND` with round 14's standalone launcher setting `CV_DAEMON_SOCKET="$s/local-launch.sock"`. Continue a timed-out wait with `timeout 590 cv -wait ID`. Commands below are in dependency order for a clean sequential replay.

```bash
for stage in baseline history prior scans portal shenyu; do bash "$d/replay.sh" "$stage"; done
rest="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
python3 "$d/scan-cases.py" "$w/docs/reviews/T4-round13/scans.py" "$s" "$rest" "$w/bin/jago"
docker run -d --label jago-review --name jago-review-t4r15-mysql -p 127.0.0.1::3306 -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -e MYSQL_DATABASE=mall mysql:8.4
docker run -d --label jago-review --name jago-review-t4r15-redis -p 127.0.0.1::6379 redis:7-alpine
docker run -d --label jago-review --name jago-review-t4r15-mongo -p 127.0.0.1::27017 mongo:7
docker run -d --label jago-review --name jago-review-t4r15-rabbit -p 127.0.0.1::5672 -e RABBITMQ_DEFAULT_VHOST=/mall -e RABBITMQ_DEFAULT_USER=review -e RABBITMQ_DEFAULT_PASS=review rabbitmq:3-management
# After the disposable MySQL instance is ready
docker exec -i jago-review-t4r15-mysql mysql mall < "$c/mall-portal/src/document/sql/mall.sql"
bash "$w/docs/reviews/T4-round13/scantrace.sh" "$s" "$c"
a="$c/reitti/cache/m2/org/ow2/asm"
cp="$a/asm/9.9/asm-9.9.jar:$a/asm-tree/9.9/asm-tree-9.9.jar:$a/asm-commons/9.9/asm-commons-9.9.jar"
mkdir -p "$s/visitor"
"$(/usr/libexec/java_home -v 21)/bin/javac" -proc:none -cp "$cp" -d "$s/visitor" "$w/docs/reviews/T4-round13/Attributes.java" "$w/docs/reviews/T4-round13/Extensions.java"
bash "$d/attributes.sh"
for n in portal shenyu; do bash "$d/boot.sh" "$n"; done
bash "$d/repair-witness.sh"
bash "$d/mvc.sh"
rg '^MVC_RESULT' "$s/mvc/run.log" > "$d/mvc.txt"
jq -r '.participants[] | select(.class|startswith("review/web/")) | [.class,.kind,(.via|join(","))]|@tsv' "$s/mvc/report.json" >> "$d/mvc.txt"
jq -r '.seam_types[] | select(.type|test("/(InitBinder|ModelAttribute|ExceptionHandler)$")) | [.type,.status,(.referenced_by|join(","))]|@tsv' "$s/mvc/report.json" >> "$d/mvc.txt"
bash "$d/catalogue.sh"
bash "$d/probes.sh"
python3 "$d/catalogue-evidence.py" "$w" "$s" "$d"
python3 "$w/docs/reviews/T4-round14/preservation.py" "$w" "$s" "$d"
cmp <(cut -f1 "$w/docs/reviews/T4-round14/preservation.tsv") <(cut -f1 "$d/preservation.tsv")
python3 "$d/parents.py" "$s" "$d"
python3 "$d/service-evidence.py" "$w" "$s" "$d"
```

The fresh application archives were mall-portal 1.0-SNAPSHOT (SHA-256 `3177ed3a280855180711a62bed1d943e4544d33d78b3ffd18e7d6270b3eb8104`) and ShenYu Admin 2.7.3-SNAPSHOT (`e36beca87aeba00c3b507b02f389dd4e646b03b2e9dd75dcb8c169df8317d0b4`). The other source paths are the round-14 inputs. The repair launchers load the original round-14 listener and JPA/WebSocket probes. For the two new services the listener generator imports the round-13 listener and round-14 method-entry tracer. It selects archived module classes and records method identities and frames. The listener observes installed factories, singleton types, advisors and handlers before closing the context. The method tracer stays active through that close. The Spring scanner agent records the receiver and base package supplied to the candidate scanner.

The catalogue reader visits framework/provider bytecode, properties-based factory declarations and the observed bean interfaces. Every discovered type gets an isolated seed class. The seed package is swept with the actual libraries as additional inputs. Descriptor-only seeds exercise type-reference reporting. An annotation seed carries the type identity and may omit values that a real invocation requires. The seeds test the static report. The MVC and scan jars separately run real dispatch and discovery with complete annotations. Platform attribution comes from `jimage list` on the actual JDK.

Jobs 1567–1573 ran the archive inventories, baseline, history, prior pairs and scan witnesses. Jobs 1575, 1577 and 1580 completed the new service boots and annotations. ShenYu's first boot (1576) required a private signing key. The replay generates an ephemeral value in the process environment. Jobs 1582, 1583 and 1589 ran the two prior service witnesses, historical comparison and evidence joins. Jobs 1579, 1581 and 1586 were preparatory catalogue inventories. Job 1594 ran the final expanded inventory and probes. The first MVC witness (1590) needed its dispatcher bound to the application context. Job 1591 verified that binding. Job 1592 used Spring's own boolean editor to isolate the three application methods. The final inputs are in this directory.

The original round-13 reverse sampler included calls from archived ShenYu modules outside kept code and stopped on an absent signature. The evidence join preserves its complete forward comparison and draws reverse checks from the top-level application classes selected from the archive before reading the product. Both samples contain 120 checked entries. All 222 unretained nested ShenYu classes and the unapplied forward differences remain in the evidence.

Cleanup removes only the containers and directories created for this review, including the databases' anonymous volumes.

```bash
docker rm -fv jago-review-t4r15-mysql jago-review-t4r15-redis jago-review-t4r15-mongo jago-review-t4r15-rabbit
git worktree unlock "$w" && git worktree remove --force "$w"
git worktree unlock "$old" && git worktree remove --force "$old"
rm -r "$s"
```
