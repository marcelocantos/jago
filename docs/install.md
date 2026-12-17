# Install Jago on another Mac

Private install of one binary. Nothing here is published, and a clone
of the GitHub repository is not the install: that remote is behind
this tree, so a clone builds an old revision.

## 1. Build the binary

On a machine that has this checkout, from a clean revision:

```sh
git rev-parse HEAD | tee bin/jago.rev && mkdir -p bin && GOWORK=off go build -trimpath -o bin/jago ./cmd/jago && ( cd bin && shasum -a 256 jago | tee jago.sha256 && ./jago --version | grep -F "$(cat jago.rev)" )
```

`--version` prints `jago 0.1.0-dev` and the git revision. The last
command fails if that revision is not the one in `jago.rev`. If it
also says `dirty`, the tree had uncommitted changes. Build again from
a clean revision. Copy `bin/jago`, `bin/jago.sha256`, `bin/jago.rev`,
and the reference reports `docs/try/petclinic.txt` and
`docs/try/fact.txt` to the same folder on the other Mac (AirDrop, a
USB disk, or `scp` on a network you trust). The checksum names the
file `jago`, so these files must sit side by side. Do not commit the
binary.

## 2. On the other Mac

No JDK, no Go, and no developer tools. Networking can stay off.
Check the copy:

```sh
shasum -a 256 -c jago.sha256 && chmod +x jago && ./jago --version | grep -F "$(cat jago.rev)"
```

`shasum` is in `/usr/bin`. Run this in the folder that contains
`jago`, `jago.sha256` and `jago.rev`. The `&&` stops the line when the
checksum fails, so a bad copy is not executed. The last step fails
unless `--version` prints the revision in `jago.rev`.

Reports stay on this Mac, in a directory that is not synced. Do not
use Desktop, Documents, Dropbox, or an iCloud folder.

```sh
mkdir -p "$HOME/Library/Application Support/jago/reports"
```

## 3. First command for a work jar

The input is a Spring Boot executable jar: the archive that contains
`BOOT-INF/`. A source checkout or a thin jar is refused, with the
Maven or Gradle command that builds the executable jar. jago does not
run that build unless you pass `--build`. Leave `--build` off. It
executes the project's build and may use the network. The default
does neither.

```sh
./jago try \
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

## 4. Check it against the reference reports

`docs/try/petclinic.txt` and `docs/try/fact.txt` (and the JSON beside
them) are the reports for the Spring PetClinic jar and the HMCTS FACT
jar. Copy those jars to the Mac as well if you want the check. The
`input` line is the path you passed, and `revision` is the commit you
built. The operation lines, the blocker lines, and the totals match
the reference:

```sh
./jago try /path/to/spring-petclinic.jar > /tmp/petclinic.txt && diff -u <(grep -v -e '^input:' -e '^revision:' -e '^tool:' petclinic.txt) <(grep -v -e '^input:' -e '^revision:' -e '^tool:' /tmp/petclinic.txt)
```

`petclinic.txt` is the reference copied beside the binary, not a path
inside a git checkout. `grep` and `diff` are on macOS without developer
tools. Repeat with `fact.txt` and the FACT jar. PetClinic lists 17
routes and FACT lists 98 operations. None of them would convert.
