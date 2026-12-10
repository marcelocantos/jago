# Reproduce the round-13 review

Use a clean checkout of the review revision for the product and frozen round-12 scripts. The service archives are inputs. Extraction, disassembly, annotation matching, Spring's logs, and Docker database writes go to private scratch or disposable containers. The listener and the audit tools are absent from the archives passed to the CLI.

```zsh
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
repo=$PWD
d=$repo/docs/reviews/T4-round13
w="$(scratch-root)/jago-review-t4r13"
s="$(scratch-root)/jago-review-t4r13-data"
c="$(scratch-root)/jago-census"
old="$(scratch-root)/jago-review-t4r12-bin/jago"
pet="$(scratch-root)/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
rest="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
git worktree add --lock --reason "review under scratch-root" "$w" 185c02f7
mkdir "$s"
(cd "$w" && GOWORK=off go build -o bin/jago ./cmd/jago)
GOWORK=off go version -m "$w/bin/jago"
GOWORK=off go version -m "$old"
```

The commands below show the job payloads. Long jobs ran with `timeout 590 cv -d -wait -label <label> -- <payload>` and a further `timeout 590 cv -wait <id>` after a wait timeout. Each script propagates a failed measurement. Never direct a replay into an existing service checkout.

```zsh
bash "$d/baseline.sh" "$w" "$s" "$pet" "$rest" "$old"
bash "$d/history.sh" "$w" "$s" "$old"
for service in mall lite; do
  bash "$d/services.sh" "$w" "$s" "$c" "$old" "$service"
done
bash "$d/attrs.sh" "$s" "$c"
python3 "$d/scans.py" "$s" "$rest" "$w/bin/jago"
bash "$d/positions.sh" "$s" "$w/bin/jago"
bash "$d/hierarchy.sh" "$s" "$w/bin/jago"
```

The two new services use the same disposable MySQL instance with separate databases. The listener runs inside the Boot class loader using PropertiesLauncher. The HTTP and database ports bind to loopback. These public demo SQL fixtures are the service projects' own initial data.

```zsh
docker run -d --label jago-review --name jago-review-t4r13-mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -p 127.0.0.1::3306 mysql:8.4
docker run -d --label jago-review --name jago-review-t4r13-redis -p 127.0.0.1::6379 redis:7-alpine
docker exec jago-review-t4r13-mysql mysqladmin ping
docker exec jago-review-t4r13-mysql mysql -e 'CREATE DATABASE mall; CREATE DATABASE litemall'
docker exec -i jago-review-t4r13-mysql mysql mall < "$c/mall-admin/src/document/sql/mall.sql"
docker exec -i jago-review-t4r13-mysql mysql litemall < "$c/litemall/src/litemall-db/sql/litemall_table.sql"
docker exec -i jago-review-t4r13-mysql mysql litemall < "$c/litemall/src/litemall-db/sql/litemall_data.sql"
bash "$d/scantrace.sh" "$s" "$c"
for service in mall lite; do
  bash "$d/boot.sh" "$s" "$c" "$service"
  JAVA_TOOL_OPTIONS="-javaagent:$s/scantrace/trace.jar" REUSE_WITNESS=1 BOOT_LOG=registry.log bash "$d/boot.sh" "$s" "$c" "$service"
done
JAVA_TOOL_OPTIONS="-javaagent:$s/scantrace/trace.jar=used" REUSE_WITNESS=1 BOOT_LOG=executed.log bash "$d/boot.sh" "$s" "$c" mall
python3 "$d/scanroots.py" "$s" "$d"
python3 "$d/registry.py" "$w" "$s" "$d"
python3 "$d/used.py" "$w" "$s" "$d"
python3 "$d/compare.py" "$w" "$s" "$d" baseline mall lite
python3 "$d/regress.py" "$w" "$s" "$d"
asm="$c/reitti/cache/m2/org/ow2/asm/asm/9.9/asm-9.9.jar"
j="$(/usr/libexec/java_home -v 21)/bin"
"$j/javac" -proc:none -sourcepath '' -d "$s/visitor" -cp "$asm" "$d/Extensions.java"
for service in mall lite; do
  "$j/java" -cp "$s/visitor:$asm:$s/$service/BOOT-INF/classes:$s/$service/BOOT-INF/lib/*" review.Extensions "$s/$service/modules.tsv" > "$d/$service-extensions.tsv"
done
docker rm -fv jago-review-t4r13-mysql jago-review-t4r13-redis
git worktree unlock "$w"
git worktree remove --force "$w"
```

[Attributes.java](Attributes.java) uses ASM 9.9 to walk class, field, method, annotation, parameter, code, record component, nest, permitted-subclass, descriptor, signature, constant and bootstrap metadata. A second walk records explicit annotation elements with descriptors read from the declaring class file and enum constants with their field descriptors. It includes invisible annotations. The member comparison preserves multiplicity per declaring field or method, with parameter and type-use positions aggregated to the containing declaration as in the product. The original round-12 metadata file supplies the finer source line and parameter position for REST.

The new services each have an exploded **oracle-only** class directory containing all first-party modules extracted from the outer archive. This lets jdeps and javap walk those classes even if the product drops a whole module. The modules inventory comes from archive entries before the sweep. No extracted or augmented directory is passed to the product.


## Actual runs and recovery

The input SHA-256 values were `56b09c97e1e8f8a957a052ad9979a102c70acb12911116ac2e8fa03f151131de` (PetClinic), `9b833ca58dba1f837d93133ffcfd3d35d4ba482d2b39e8caf3e52b8814186324` (REST), `b764836a7d6bc5b68bb8ca1d78bcf957b987c2968b0640e54565437aae2ca5a4` (mall-admin), and `e308797eb0da8eb725c3a16a2615fd2089d9e0e1509d08e78700388b73764445` (litemall). The latter two services were built with different major versions of Boot; the selected launchers are in [boot.sh](boot.sh).

Jobs 1507–1512 started the historical, PetClinic, application-bytecode and first boot measurements. The host load average passed 400. Several background JVMs exceeded the historical scripts' wall-clock bounds. Job 1511 did reach Ready, but the timer returned 124. Job 1517 also exposed Boot 2's rejection of empty command-line password options. The working invocation supplies those empty values as JVM properties. The completed measurements used the same stamps and archives. Individual recovered stages were bounded to 90 or 120 seconds. The extended listener writes a separate observations stream, because concurrent service logs could interleave the first listener's stdout fields. Jobs 1515, 1516 and 1518 completed the new scan, position and inheritance probes.

For the history recovery, `T4_RESUME=1 timeout 120 python3 "$s/history/pack.py" "$s/history/round11"` resumed the generated round-11 driver. `timeout 120 python3 "$d/recheck.py" "$w" "$s/history" "$pet" "$old"` completed rounds 1–9. The remaining round-10 and round-11 command lines are in [history.sh](history.sh). For REST, the already compiled listener ran in the rest scratch directory using the following two profiles, then [metadata.sh](metadata.sh) and the original round-12 packaged-fixture programs completed independently. The source/runtime/bytecode intersection was rebuilt from the original files.

```zsh
(cd "$s/rest" && for profile in false true; do
  timeout 90 "$j/java" -Xmx600m -XX:ActiveProcessorCount=3 -Ddebug -verbose:class "-Dloader.path=$PWD/listener.jar" -cp "$rest" org.springframework.boot.loader.launch.PropertiesLauncher --server.address=127.0.0.1 --server.port=0 --spring.jmx.enabled=false "--petclinic.security.enable=$profile" > "bounded-$profile.log" 2>&1 || exit 1
done)
```

The original round-12 instruction checker expected every member row to have a calling method. The fix under review emits additional class-level rows without one. [instructions.py](instructions.py) excludes declaration-only sites from instruction matching so they cannot falsely satisfy a bytecode instruction at PC 0. The final disassemblies, jdeps outputs and adapted checker completed for both archives. [Witness results](witness-results.txt).
