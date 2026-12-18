# Install Jago

```sh
brew install marcelocantos/tap/jago
jago --version
```

`--version` prints the installed Jago version and its Git revision.

## First command for a work jar

The input is a Spring Boot executable jar: the archive that contains
`BOOT-INF/`. The manifest names the application in its Start-Class entry.
A source checkout or a thin jar is refused, with the Maven or Gradle
command that builds the executable jar. jago does not
run that build unless you pass `--build`. Leave `--build` off. It
executes the project's build and may use the network. The default
does neither.

Reports stay on this Mac, in a directory that is not synced. Do not
use Desktop, Documents, Dropbox, or an iCloud folder.

```sh
mkdir -p "$HOME/Library/Application Support/jago/reports"
jago try \
  -o "$HOME/Library/Application Support/jago/reports/work.json" \
  --config-dir /path/to/the/directory/the-app/starts/in \
  --config-arg --spring.profiles.active=prod \
  --config-env SPRING_APPLICATION_JSON='{"server":{"servlet":{"context-path":"/api"}}}' \
  --config-sysprop spring.temporal.namespace=prod \
  /path/to/the-app.jar \
  > "$HOME/Library/Application Support/jago/reports/work.txt"
```

The `--config-*` flags give jago the configuration the application
starts with: its working directory, its command-line arguments, its
environment variables and the `-D` system properties on its `java`
command line. Use the ones the real deployment uses. `--config-dir` is
required whenever another `--config-*` flag is given. jago cannot see
the `java` command line, so the report states its assumption: the
only `-D` options are those given with `--config-sysprop` and those in
`JAVA_TOOL_OPTIONS`, `JDK_JAVA_OPTIONS` or `_JAVA_OPTIONS` given with
`--config-env`. A Spring property such as the context path or a
Temporal namespace can be replaced from any of them, so jago decides
such a property only against that configuration. Without them, the
report says once how many operations wait on which properties and
leaves them unconfirmed. `--config-dir` with an empty directory means
"no other files". jago never reads its own environment.

The text is the readable report. The JSON is the stable contract
(`version` 1). Both files stay in that directory. jago does not send
them anywhere.

Read the text from the top: each operation, whether its static
closure would convert, and the first blocker in plain words. A
blocker is a reason that operation stays on Java. Unknowns are
operations jago will not claim: they depend on configuration, they
are scheduled, or they are registered in code. Closure claims are
static. jago did not boot the application.

An incomplete report identifies missing evidence. An unconfirmed
operation has no conversion verdict. The assessment assumes Spring
Boot's standard launcher and the framework providers it models.
Anything registered or configured beyond that (a custom launcher,
unmodelled auto-configuration, runtime configuration) comes out
unconfirmed rather than converting. JPA read support is not in this
release.

## Build a private copy

Run this from a clean checkout with Go installed. Copy **jago**,
**jago.sha256** and **jago.rev** together from the bin directory.
Bring the reference reports as well if you want to compare them on
the receiving Mac.

```sh
mkdir -p bin &&
git rev-parse HEAD > bin/jago.rev &&
GOWORK=off go build -trimpath -o bin/jago ./cmd/jago &&
(cd bin && shasum -a 256 jago > jago.sha256)
```

## A copied binary

Run this beside the three copied files. The command checks the revision
file and checksum before executing Jago, then matches the full revision
printed by the binary.

```sh
expected=$(cat jago.rev) &&
printf '%s\n' "$expected" | grep -Ex '[0-9a-f]{40}|[0-9a-f]{64}' >/dev/null &&
shasum -a 256 -c jago.sha256 &&
chmod +x jago &&
actual=$(./jago --version) &&
case "$actual" in
  "jago "*" $expected") printf '%s\n' "$actual" ;;
  *) printf 'Unexpected version: %s\n' "$actual" >&2; exit 1 ;;
esac
```

## Check it against the reference reports

`docs/try/petclinic.txt` and `docs/try/fact.txt` (and the JSON beside
them) are the reports for the Spring PetClinic jar and the HMCTS FACT
jar, run with an empty `--config-dir`. The `input` line is the path you
passed, `revision` is the commit you built, and the `reference
configuration` line names your temporary directory; the recipe drops
all three. The operation lines, the blocker lines, and the
totals match the reference:

```sh
(
  set -e
  reports=$(mktemp -d)
  trap 'rm -r "$reports"' EXIT
  ./jago try --config-dir "$(mktemp -d)" /path/to/spring-petclinic.jar > "$reports/actual"
  sed '/^input:/d; /^revision:/d; /^tool:/d; /^reference configuration:/d' petclinic.txt > "$reports/reference"
  sed '/^input:/d; /^revision:/d; /^tool:/d; /^reference configuration:/d' "$reports/actual" > "$reports/normalized"
  diff -u "$reports/reference" "$reports/normalized"
)
```

Run the comparison beside the copied binary and PetClinic report.
Repeat with the copied FACT report and the FACT jar. PetClinic lists 17
routes and FACT lists 98 operations. None of them would convert.
