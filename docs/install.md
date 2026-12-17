# Install Jago

```sh
brew install marcelocantos/tap/jago
jago --version
```

`--version` prints `jago 0.2.0` and the git revision.

## First command for a work jar

The input is a Spring Boot executable jar: the archive that contains
`BOOT-INF/`. A source checkout or a thin jar is refused, with the
Maven or Gradle command that builds the executable jar. jago does not
run that build unless you pass `--build`. Leave `--build` off. It
executes the project's build and may use the network. The default
does neither.

Reports stay on this Mac, in a directory that is not synced. Do not
use Desktop, Documents, Dropbox, or an iCloud folder.

```sh
mkdir -p "$HOME/Library/Application Support/jago/reports"
jago try \
  -o "$HOME/Library/Application Support/jago/reports/work.json" \
  /path/to/the-app.jar \
  > "$HOME/Library/Application Support/jago/reports/work.txt"
```

The text is the readable report. The JSON is the stable contract
(`version` 1). Both files stay in that directory. jago does not send
them anywhere.

Read the text from the top: each operation, whether its static
closure would convert, and the first blocker in plain words. A
blocker is a reason that operation stays on Java. Unknowns are
operations jago will not claim: they depend on configuration, they
are scheduled, or they are registered in code. Closure claims are
static. jago did not boot the application.

## Known issues

Fixes are in progress for the next release.

- A handler whose class file has no Code attribute can still be reported "would convert".
- Component scanning set by a composed annotation, `@EnableAutoConfiguration` without a scan, scan exclusions or imported configuration can report the wrong application's routes.
- Missing framework classes can give a complete report with zero operations.
- With `--build`, an unreadable file in the build output can defeat the choice of the newly built jar.
- In incomplete reports the JSON field `closes` can still be true; read `verdict`.
- `jago ops` and `jago closure` still accept malformed classes. Use `jago try`.

## A copied binary

Copy `jago`, `jago.sha256`, `jago.rev`, and the reference reports
`docs/try/petclinic.txt` and `docs/try/fact.txt` into the same folder.
Check the checksum before the copy is executed, then check that
`--version` prints the revision in `jago.rev`. A failed checksum does
not run the binary:

```sh
shasum -a 256 -c jago.sha256 && chmod +x jago && ./jago --version | grep -F "$(cat jago.rev)"
```

## Check it against the reference reports

`docs/try/petclinic.txt` and `docs/try/fact.txt` (and the JSON beside
them) are the reports for the Spring PetClinic jar and the HMCTS FACT
jar. The `input` line is the path you passed, and `revision` is the
commit you built. The operation lines, the blocker lines, and the
totals match the reference:

```sh
jago try /path/to/spring-petclinic.jar > /tmp/petclinic.txt
diff -u <(grep -v -e '^input:' -e '^revision:' -e '^tool:' docs/try/petclinic.txt) \
        <(grep -v -e '^input:' -e '^revision:' -e '^tool:' /tmp/petclinic.txt)
```

Repeat with `docs/try/fact.txt` and the FACT jar. PetClinic lists 17
routes and FACT lists 98 operations. None of them would convert.
