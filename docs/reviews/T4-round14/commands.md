# Reproducing the round-14 review

Both products built in clean detached checkouts. The service inputs were read-only. The JVM witnesses ran in private scratch and used sidecar listener/agent jars. None of these jars was supplied to the sweep. Use a fresh destination for a replay.

```zsh
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
export PATH="$HOME/.py/bin:$PATH" JAVA_TOOL_OPTIONS="-XX:ActiveProcessorCount=3" GOMAXPROCS=3
main=$PWD
d="$main/docs/reviews/T4-round14"
w="$(scratch-root)/jago-review-t4r14"
git worktree add --lock --reason "review under scratch-root" "$w" 73e7ee41
prior="$(scratch-root)/jago-review-t4r14-old"
git worktree add --lock --reason "review under scratch-root" "$prior" 185c02f7
s="$(scratch-root)/jago-review-t4r14-data"
mkdir "$s"
(cd "$w" && GOWORK=off go build -o bin/jago ./cmd/jago)
(cd "$prior" && GOWORK=off go build -o bin/jago ./cmd/jago)
old="$prior/bin/jago"
for b in "$w/bin/jago" "$old"; do GOWORK=off go version -m "$b"; done
r="$w/docs/reviews/T4-round13"
c="$(scratch-root)/jago-census"
pet="$(scratch-root)/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
rest="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
el="$c/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar"
j="$(/usr/libexec/java_home -v 21)/bin"
```

| Archive | SHA-256 |
|---|---|
| PetClinic | 56b09c97e1e8f8a957a052ad9979a102c70acb12911116ac2e8fa03f151131de |
| PetClinic REST | 9b833ca58dba1f837d93133ffcfd3d35d4ba482d2b39e8caf3e52b8814186324 |
| mall-admin | b764836a7d6bc5b68bb8ca1d78bcf957b987c2968b0640e54565437aae2ca5a4 |
| litemall | e308797eb0da8eb725c3a16a2615fd2089d9e0e1509d08e78700388b73764445 |
| eladmin | 255230acfe63a76873fa6492ff2759a971c1dd9c81f0d808f07efa7648d5c163 |

The following are the payloads for a clean replay. Long-running payloads used `timeout 590 cv -d -wait -label <label> -- <payload>` and `timeout 590 cv -wait <id>` after a wait timeout. The two service oracles use the frozen round-13 scripts. The eladmin disassembly includes nested first-party classes from the original application before either sweep report is consulted.

```zsh
bash "$r/baseline.sh" "$w" "$s" "$pet" "$rest" "$old"
bash "$r/history.sh" "$w" "$s" "$old"
for n in mall lite; do bash "$r/services.sh" "$w" "$s" "$c" "$old" "$n"; done
python3 "$r/prepare.py" "$s/eladmin" "$w" "$el" "$old" eladmin-
python3 "$r/instructions.py" "$w" "$s/eladmin" "$s/eladmin/new.json" > "$s/eladmin/bytecode.log"
bash "$r/attrs.sh" "$s" "$c"
a="$c/reitti/cache/m2/org/ow2/asm"
asm="$a/asm/9.9/asm-9.9.jar:$a/asm-commons/9.9/asm-commons-9.9.jar:$a/asm-tree/9.9/asm-tree-9.9.jar"
"$j/javac" -proc:none -cp "$asm" -d "$s/visitor" "$r/Attributes.java" "$r/Extensions.java"
(cd "$s/eladmin" && "$j/java" -cp "$s/visitor:$asm:BOOT-INF/classes:BOOT-INF/lib/*" review.Attributes BOOT-INF/classes > attrs.tsv)
(cd "$s/eladmin" && "$j/java" -cp "$s/visitor:$asm:BOOT-INF/classes:BOOT-INF/lib/*" review.Extensions modules.tsv > "$d/eladmin-extensions.tsv")
python3 "$r/scans.py" "$s" "$rest" "$w/bin/jago"
python3 "$d/properties.py" "$r/scans.py" "$s" "$rest" "$w/bin/jago"
bash "$r/positions.sh" "$s" "$w/bin/jago"
bash "$r/hierarchy.sh" "$s" "$w/bin/jago"
for p in "$s"/scan-*/report.json; do "$old" sweep -o "${p:h}/old.json" "${p:h}/app.jar"; done
spec="$s/pet/BOOT-INF/lib/jspecify-1.0.1.jar"
"$old" sweep -o "$s/modular/old.json" "$s/modular.jar" "$spec"
"$old" sweep -o "$s/pos/old.json" "$s/pos.jar" "$spec" "$s"/seed-libs/*.jar
"$old" sweep -o "$s/hierarchy/old.json" "$s/hierarchy.jar" "$s"/seed-libs/*.jar
```

The scan program compiles the same factory for each case and asserts the real Spring context returned `PineApple` before reading the product report. Its additional cases remove the JVM system property. The property variant uses an application resource and `@PropertySource`. The literal variant has neither a property nor a default. Each side of the comparison receives the same archive.

```zsh
docker run -d --label jago-review --name jago-review-t4r14-mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -p 127.0.0.1::3306 mysql:8.4
docker run -d --label jago-review --name jago-review-t4r14-redis -p 127.0.0.1::6379 redis:7-alpine
docker exec jago-review-t4r14-mysql mysqladmin ping
docker exec jago-review-t4r14-mysql mysql -e 'CREATE DATABASE mall; CREATE DATABASE litemall; CREATE DATABASE eladmin'
docker exec -i jago-review-t4r14-mysql mysql mall < "$c/mall-admin/src/document/sql/mall.sql"
docker exec -i jago-review-t4r14-mysql mysql litemall < "$c/litemall/src/litemall-db/sql/litemall_table.sql"
docker exec -i jago-review-t4r14-mysql mysql litemall < "$c/litemall/src/litemall-db/sql/litemall_data.sql"
docker exec -i jago-review-t4r14-mysql mysql eladmin < "$c/eladmin/src/sql/eladmin.sql"
bash "$r/scantrace.sh" "$s" "$c"
(cd "$s/scantrace" && "$j/javac" --release 8 -proc:none -cp asm.jar -d classes "$d/LibraryTrace.java" && printf 'Premain-Class: review.LibraryTrace\nClass-Path: asm.jar\n' > library-manifest && "$j/jar" cfm library.jar library-manifest -C classes .)
for n in mall lite eladmin; do bash "$d/boot.sh" "$s" "$c" "$r" "$n"; done
python3 "$r/compare.py" "$w" "$s" "$s" baseline mall lite > "$d/reference-checks.txt"
cp "$s/mall-sample.tsv" "$s/lite-sample.tsv" "$d/"
python3 "$r/compare.py" "$w" "$s" "$d" eladmin > "$d/eladmin-checks.txt"
python3 "$d/libraries.py" "$w" "$s" "$d" mall lite
python3 "$d/boundaries.py" "$w" "$s" "$d"
python3 "$d/preservation.py" "$w" "$s" "$d"
python3 "$d/evidence.py" "$w" "$s" "$d"
```

The library tracer keys each entry by code-source jar, class, method name and descriptor. The analysis keeps only actual packaged class names, excluding generated proxies and anonymous classloader products. The “constructed” column counts distinct classes whose constructor was entered. The nearest-boundary table retains one concrete stack example per jar and nearest kept/framework caller, and the origins table retains examples by outer method. The annotation inventories and bytecode comparisons use independent ASM, javap and jdeps output. Servlet and JPA witnesses read installed method maps after refresh. The method-entry witness records stack frames and never inspects method arguments.

**Actual job history.** Initial jobs 1533–1538 began the inventories and historic replays. The host load average exceeded 400. I cancelled the unfinished low-priority attempts 1533–1536, 1538 and 1544, then used cv's standalone launch path with `CV_DAEMON_SOCKET="$s/local-launch.sock"`. The jobs remained detached and visible in the same ledger. Jobs 1546–1550 ran [resume.py](resume.py) on the extracted data, reusing the original PetClinic report and jdeps inventory, and finished with exit 0. Jobs 1537 and 1541 completed the original scans and the three new placeholder cases. Job 1545 checked the alternate launcher and prior CLI. Jobs 1551–1553 reached Ready for eladmin, litemall and mall-admin. Job 1557 observed the connector customization, job 1559 checked the new literal scan, and job 1560 read Hibernate's installed callback registry. The supplied final eladmin sidecar combines these probes. Raw service logs, working databases, generated classes and per-input JSON stayed in private scratch.
