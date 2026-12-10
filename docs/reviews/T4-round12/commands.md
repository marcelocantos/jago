# Repeating the round-12 measurements

Run from the main jago checkout with zsh, Python 3 with PyYAML, and the two Temurin installations. The service files are inputs. All binaries, class files, full reports and logs belong in fresh scratch. The witnesses run Spring locally with in-memory H2 and a random loopback port. No service build or edit is required.

| Archive | SHA-256 |
|---|---|
| PetClinic | `56b09c97e1e8f8a957a052ad9979a102c70acb12911116ac2e8fa03f151131de` |
| PetClinic REST | `9b833ca58dba1f837d93133ffcfd3d35d4ba482d2b39e8caf3e52b8814186324` |
| Reitti | `b8b2bbc8b2b6d504d52636035a5cd7cef99255410216414e6fe85aaba1a24c8f` |

```zsh
set -eu
repo=$PWD
scripts=$repo/docs/reviews/T4-round12
root=$(scratch-root)
build=$root/jago-review-t4r12a
real=$root/jago-review-t4r12a-real
rei=$root/jago-review-t4r12a-reitti
petdir=$root/jago-review-t4r12a-pet
history=$root/jago-review-t4r12a-replay
ten=$root/jago-review-t4r12a-round10
old=$root/jago-review-t4r12-parent-bin/jago
jdk=$(/usr/libexec/java_home -v 21)/bin
jdk25=/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home/bin
restsrc=/Volumes/Storage/worktrees/jago-census/spring-petclinic-rest/src
rest=$restsrc/target/spring-petclinic-rest-4.0.2.jar
pet=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
reitti=/Volumes/Storage/worktrees/jago-census/reitti/src/target/reitti-app.jar
export GOWORK=off PYTHONDONTWRITEBYTECODE=1

git worktree add --lock --reason "review under scratch-root" "$build" 99a2b6fb
(cd "$build" && GOWORK=off go build -o bin/jago ./cmd/jago)
GOWORK=off go version -m "$build/bin/jago"
GOWORK=off go version -m "$old"
mkdir "$real" "$rei" "$petdir"
(cd "$real" && unzip -q "$rest" 'BOOT-INF/*')
(cd "$petdir" && unzip -q "$pet" 'BOOT-INF/classes/*' 'BOOT-INF/lib/*')
(cd "$rei" && unzip -q "$reitti" 'BOOT-INF/classes/*')

binary=$build/bin/jago
(cd "$real" && "$binary" sweep -o pet.json "$pet" && "$binary" sweep -o rest.json "$rest")
(cd "$build" && bin/jago sweep -o "$real/pet2.json" "$pet")
cmp "$real/pet.json" "$real/pet2.json"
"$binary" sweep -o "$rei/reitti.json" "$reitti"
(cd "$petdir" && "$jdk/jdeps" --multi-release 21 -verbose:class -filter:none --ignore-missing-deps --class-path 'BOOT-INF/lib/*' BOOT-INF/classes > jdeps.txt)
(cd "$real" && "$jdk/jdeps" --multi-release 21 -verbose:class -filter:none --ignore-missing-deps --class-path 'BOOT-INF/lib/*' BOOT-INF/classes > jdeps.txt)
(cd "$real" && "$jdk/javap" -v -c -l -p -s BOOT-INF/classes/**/*.class > javap.txt)
(cd "$rei" && "$jdk25/javap" -v -c -l -p -s BOOT-INF/classes/**/*.class > javap.txt)
python3 "$scripts/bytecode.py" "$build" "$real" "$real/rest.json"
python3 "$scripts/bytecode.py" "$build" "$rei" "$rei/reitti.json"
python3 "$scripts/sample.py" "$real" "$rei" > "$real/status-sample.tsv"
cmp "$scripts/status-sample.tsv" "$real/status-sample.tsv"
```

For PetClinic, split indented `jdeps` lines on whitespace. The second token is the arrow and the third is the target. Exclude edges whose last token is `classes`, then compare the resulting set to the union of the two frozen PetClinic files in [round 1](../T4). Compare their framework set to slash-normalized `seam_types[].type`. For REST, [bytecode.py](bytecode.py) uses the J7 catalog to define framework families, excluding the actual application classes and system-module packages. It compares each instruction and bootstrap handle against its calling method and PC, including fields and overloaded method descriptors. [sample.py](sample.py) selects evenly spaced distinct signatures in lexical order.

## Real Spring and annotation metadata

```zsh
python3 "$scripts/startup.py" "$real" "$rest"
"$jdk/javac" -cp "$real/BOOT-INF/lib/*" -d "$real/witness" "$scripts/RoleInventory.java"
"$jdk/java" -cp "$real/witness:$real/BOOT-INF/classes:$real/BOOT-INF/lib/*" review.RoleInventory "$real/BOOT-INF/classes"
rg '^(BEAN|REPOSITORY|ADVICE|ROLE|ROUTE|ADVISOR|QUERY|WITNESS_READY) ' "$real"/startup-{true,false}.log
rg '^FACTORY (basicAuthenticationConfig|disableSecurityConfig|swaggerConfig) ' "$real"/startup-{true,false}.log
"$jdk/javac" -d "$real/witness" "$scripts/AnnotationSites.java"
"$jdk/java" -cp "$real/witness:$real/BOOT-INF/classes:$real/BOOT-INF/lib/*" review.AnnotationSites \
  "$restsrc/src/main/java" "$restsrc/target/generated-sources/openapi/src/main/java" \
  "$restsrc/target/generated-sources/annotations" > "$real/annotation-sites.tsv"
"$jdk/javac" -cp "$real/BOOT-INF/lib/*" -d "$real/witness" "$scripts/StoredValues.java"
"$jdk/java" -cp "$real/witness:$real/BOOT-INF/lib/*" review.StoredValues \
  "$real/BOOT-INF/classes" > "$real/stored.tsv"
python3 "$scripts/metadata.py" "$real" "$build" > "$real/metadata-sites.tsv"
cmp "$scripts/metadata-sites.tsv" "$real/metadata-sites.tsv"
```

The annotation reader loads compiled classes from the unpacked, unchanged archive. Javac only supplies attribution and source positions, with annotation processors disabled. The independent class-file pass uses Spring's distribution of ASM and requires a runtime-visible, explicitly encoded reference at that declaration. The table excludes JDK annotation targets. Repeated rows on the same source line can be distinct nested annotation values.

## Independent packaged fixtures

```zsh
python3 "$scripts/scan.py" "$real" "$binary" "$rest"
rg '^RECIPE|^SCOPE|cookbook.Cookbook source:' "$real/recipe.log"
python3 "$scripts/resources.py" "$real" "$binary" > "$real/resource-results.tsv"
cmp "$scripts/resource-results.tsv" "$real/resource-results.tsv"
python3 "$scripts/textlabels.py" "$real" "$binary"
"$jdk/javac" -g -d "$real/compiled-scan" -cp "$real/BOOT-INF/lib/*" "$scripts/TypeUse.java"
"$jdk/jar" cf "$real/typeuse.jar" -C "$real/compiled-scan" recipe/TypeUse.class
"$jdk/java" -verbose:class -cp "$real/typeuse.jar:$real/BOOT-INF/lib/*" recipe.TypeUse > "$real/typeuse.log"
"$binary" sweep -o "$real/typeuse.json" "$real/typeuse.jar" "$real/BOOT-INF/lib/jspecify-1.0.1.jar"
python3 "$scripts/boot_witness.py" "$real" "$binary" "$rest"
```

## Historical jars

The old binary came from the previous review's clean, stamped build at `5c2a9a0d`. If that binary is unavailable, build that exact revision in another locked scratch worktree. The first detached replay, cv job 1493, spent about a minute starting each javac. A fresh copy of the same replay completed within a 150-second foreground bound. Job 1493 was then cancelled. Only the completed replay supplies results.

```zsh
python3 "$scripts/historical.py" "$build" "$history" "$old"
python3 "$scripts/round10.py" "$build" "$ten" "$old" "$history"
eleven=$history/round11
python3 "$scripts/historical_witness.py" "$eleven" "$binary"
"$jdk/java" -cp "$eleven/jars/app.jar:$eleven/jars/lib.jar" "$scripts/ProviderCause.java"
"$jdk/java" -verbose:class -cp "$ten/jars/svc.jar:$ten/jars/ver-reg.jar" rev.r10.SvcUse
"$old" sweep -o "$eleven/reports/parent-app.json" "$eleven/jars/app.jar" "$eleven/jars/lib.jar"
for name in boot-extra-idx boot-extra-noidx boot-sub-idx boot-sub-noidx boot-deep boot-dup boot-ver war-ver; do
  "$old" sweep -o "$eleven/reports/parent-$name.json" "$eleven/jars/$name.jar"
done
python3 "$scripts/rows.py" "$history/historical/reports" "$ten" "$eleven/reports" \
  > "$real/historical-counts.tsv" 2> "$real/historical-losses.tsv"
cmp "$scripts/historical-counts.tsv" "$real/historical-counts.tsv"
cat "$real/historical-losses.tsv"
```

The adapter uses the frozen round-11 sources. It supplies commons-logging to the original witness and includes directory entries when packaging the Boot seeds, preserving duplicate bodies and stored nested jars. Each binary sweeps the same rebuilt archive. The historical checker still has two obsolete assertions, documented in the report. The independent seven-site check reads the actual JSON and JVM class-load trace. [Historical row comparison](rows.py).
