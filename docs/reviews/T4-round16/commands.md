# Round 16 replay

The subject and comparator were clean detached builds at `ae03637747b065818c7498efba276c09d9d50973` and `a62ef3b79536bd10acd2ff346b0dd426b71f5b3c`. No fallback, source overlay or corpus rebuild was needed. Both the real witness boots and the closure comparisons used the archived services. The report reads 🎯T15 from the main ledger where it was subsequently filed. The frozen J32 describes that target.

```bash
export GOWORK=off PYTHONDONTWRITEBYTECODE=1 GOMAXPROCS=3 JAVA_TOOL_OPTIONS=-XX:ActiveProcessorCount=3
export PATH="$HOME/.py/bin:$PATH"
root="$(scratch-root)"
w="$root/jago-review-t4r16"
s="$root/jago-review-t4r16-data"
old="$root/jago-review-t4r16-old"
c="$root/jago-census"
d="$PWD/docs/reviews/T4-round16"
git worktree add --lock --reason 'review under scratch-root' "$w" ae036377
git worktree add --lock --reason 'round 16 comparison' "$old" a62ef3b7
mkdir "$s"
(cd "$w" && GOWORK=off go build -o bin/jago ./cmd/jago && GOWORK=off go version -m bin/jago)
(cd "$old" && GOWORK=off go build -o bin/jago ./cmd/jago)
(cd "$w" && GOWORK=off go test ./internal/sweep ./internal/classfile ./internal/appjar)
cd "$s"
r="$w/docs/reviews/T4-round15"
r13="$w/docs/reviews/T4-round13"
rest="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
reitti="$c/reitti/src/target/reitti-app.jar"
j="$(/usr/libexec/java_home -v 21)/bin"
mkdir adapted
for f in replay.sh mvc.sh; do sed 's/jago-review-t4r15/jago-review-t4r16/g' "$r/$f" > "adapted/$f"; done
ln -s "$r/CallbackApp.java" adapted/CallbackApp.java
export CV_DAEMON_SOCKET="$s/local-launch.sock"
```

For long payloads use `timeout 590 cv -d -wait -label NAME -- COMMAND`, then `timeout 590 cv -wait ID` following a wait timeout. The payloads below show their input dependencies. Jobs 1603–1605, 1607–1610 and 1612 used the shared launcher and were cancelled while still running. The successful standalone launches were 1617 (baseline), 1618 (history), 1619 (prior services), 1621 (mall-portal), 1622 (ShenYu), 1623 (scans), 1624 (frozen annotation probes), 1625 (archive audit) and 1630 (all ordinary-annotation probes). The scan-stage comparator glob included the additional five pattern/property cases and four round-15 cases on this run. The 113 historical inputs are asserted independently from round 15's published manifest.

```bash
for stage in baseline history prior portal shenyu; do bash "$s/adapted/replay.sh" "$stage"; done
python3 "$r/scan-cases.py" "$r13/scans.py" "$s" "$rest" "$w/bin/jago"
python3 "$d/scan-extra.py" "$r13/scans.py" "$s" "$rest" "$w/bin/jago"
bash "$s/adapted/replay.sh" scans
python3 "$d/scan-bound.py" "$r13/scans.py" "$s" "$rest" "$w/bin/jago"
bash "$s/adapted/mvc.sh"
python3 "$w/docs/reviews/T4-round13/compare.py" "$w" "$s" "$d" baseline > "$s/ref.txt"
python3 "$d/history.py" "$w" "$s" "$d"
bash "$d/audit.sh"
python3 "$d/probes.py" "$w" "$s" "$c" "$d"
python3 "$d/ordinary-probes.py" "$w" "$s" "$c" "$d"
asm="$c/reitti/cache/m2/org/ow2/asm"
cp="$asm/asm/9.9/asm-9.9.jar:$asm/asm-tree/9.9/asm-tree-9.9.jar"
"$j/javac" -cp "$cp" -d "$s/audit" "$d/Meta.java"
for n in portal shenyu eladmin mall lite rest; do
    p="$s/all-probes/$n"
    cut -f2 "$p/names" > "$p/annotations"
    "$j/java" -cp "$s/audit:$cp:$p/lib/*" Meta "$p/annotations" >"$p/meta.tsv"
done
python3 "$d/ordinary-index.py" "$w" "$s" "$c" "$d"
```

The JVM catalogue visitor records archived annotation declarations, class/method/field/parameter carriers, class literals, exact class-name strings and annotation-interface method operands. Its first-party carrier column includes application classes and same-project modules. Compiler definitions and third-party declarations are kept distinct from first-party carriers. The classpath-wide carrier flag includes dependency classes. Repeatable containers and declaration metadata are interpreted using the archived definitions. Multi-release overlays on these six classpaths supplied no additional class name under an ordinary prefix. An isolated annotation probe exercises the CLI and can omit attribute values needed for a live use.

```bash
docker run -d --label jago-review --name jago-review-t4r16-pg -p 127.0.0.1::5432 -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=reitti imresamu/postgis:17-3.5-alpine
docker run -d --label jago-review --name jago-review-t4r16-redis -p 127.0.0.1::6379 redis:7-alpine
pg=$(docker port jago-review-t4r16-pg 5432)
rd=$(docker port jago-review-t4r16-redis 6379)
JAGO_JAVA_HOME="$root/jago-jdk25/jdk/Contents/Home" "$w/bin/jago" witness -config r16-default -work "$s/reitti-w" -o "$s/reitti-facts.json" "$reitti" "--spring.datasource.url=jdbc:postgresql://$pg/reitti" --spring.datasource.username=postgres --spring.datasource.password= --spring.data.redis.host=127.0.0.1 "--spring.data.redis.port=${rd##*:}" --server.address=127.0.0.1 --server.port=0
export JAGO_JAVA_HOME="$(/usr/libexec/java_home -v 21)"
"$w/bin/jago" witness -config r16-default -work "$s/rest-w" -o "$s/rest-facts.json" "$rest" --server.address=127.0.0.1 --server.port=0
"$w/bin/jago" sweep -facts "$s/reitti-facts.json" -o "$s/reitti-reconciled.json" "$reitti"
"$w/bin/jago" sweep -facts "$w/pilots/reitti/facts/default.json" -o "$s/reitti-pilot.json" "$reitti"
"$w/bin/jago" sweep -facts "$s/rest-facts.json" -o "$s/rest-reconciled.json" "$rest"
python3 "$d/routes.py" "$w" "$s" "$rest" "$d"
python3 "$d/ordinary-seeds.py" "$w" "$s" "$c" "$d"
for n in rest shenyu; do bash "$d/life.sh" "$n"; done
python3 "$d/results.py" "$w" "$s" "$c" "$d"
python3 "$d/confirm.py" "$w" "$s" "$c" "$d"
python3 "$d/registry.py" "$w" "$s" "$c" "$d"
python3 "$d/controls.py" "$w" "$s" "$d"
"$j/javap" -p -c -cp "$s/shenyu/BOOT-INF/lib/*" org.aspectj.weaver.bcel.AtAjAttributes > "$s/aspectj.txt"
rg 'handleDeclareMixinAnnotation|AjcMemberMaker.DECLAREMIXIN_ANNOTATION' "$s/aspectj.txt" | head -3 > "$d/weaver-consumer.txt"
```

The isolated registration seed uses genuine Boot, Spring Context, a real `DefaultListableBeanFactory`, and an independently packaged dependency. Its two witness configurations differ by the `sleeping` profile. The JPA seed uses H2. The MyBatis seed uses the real Boot mapper auto-configuration and H2. The lifecycle listener records merged definitions, singleton identities, checked init/destroy annotation metadata, disposable adapters, mapper scanner selection and mapper factory product types. The agent observes dispatch in the framework, including the receiver and selected reflective method, without adding classes to the archive seen by the sweep. Its final run also observes Spring runner/listener dispatch. Ready and completed context close are required in each log. Raw facts can contain environment properties and stay in scratch.

```bash
docker rm -fv jago-review-t4r16-pg jago-review-t4r16-redis
cd "$w"
# From the main repository after leaving the detached working directory
cd "$(git worktree list --porcelain | sed -n '1s/^worktree //p')"
git worktree unlock "$old" && git worktree remove --force "$old"
git worktree unlock "$w" && git worktree remove --force "$w"
rm -r "$s"
```
