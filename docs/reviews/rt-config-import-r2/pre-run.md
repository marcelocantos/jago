# Pre-run scenarios: `spring.config.import` review, round 2

Fixed before any of these scenarios is recorded or replayed. No scenario is
added, dropped, or edited after a Spring or Go result is seen. The generator
and the harness transcribe this file; they do not invent inputs.

Reviewer: Grok 4.7. Maker of the patch: Claude Sonnet 5.5 (commits
`95ed5e56`, `9d1e15db`, `90974ccd`). Frozen tree:
`/Volumes/Storage/worktrees/jago-review-config-import-r1` at `69e017f8`.
The earlier partial review (`docs/reviews/rt-config-import/scenarios.md`)
was read and not reused: many of its rows restate an `imp-*` fixture, and
its recordings were unfinished. This list aims at combinations and
spellings the 215 `imp-*` fixtures do not contain. The closest `imp-*`
name is cited so the gap is checkable. That citation is sourced from
`rt/config/testdata/importcases/main.go`.

Each scenario is recorded with the maker's recorder on Spring Boot 4.2.0
(petclinic `BOOT-INF/lib`) and 4.1.3 (`testdata/recorder/boot-4.1`), then
replayed through `config.Load` from the frozen tree (`GOWORK=off`). A
`classpath_jar` scenario is a jar on Spring's class path and a zip
`fs.FS` on the Go side. Dynamic preparation (mode `000`, a symlink, an
absolute path) is applied by the harness before either run, from the rule
in the scenario, not from a result.

Outcomes, per scenario, per Boot line: MATCH, REFUSED BY NAME, MISMATCH, CRASH.

Queries on every scenario: `k`, `spring.config.import`, `spring.profiles.active`.
The recorder also keeps every enumerable property, the source list, and
the source keys. Those are part of the comparison. `spring.application.pid`
is `<pid>` and is not a difference.

Files below are relative to the fixture. `work/` is the working directory.
`classpath/` is the class path (a directory, or a jar when `jar: yes`).
A path written `fixture/<name>` sits beside `work/`, not inside it.

## 1. Several declaration sites at once

### r2-01-all-sites

Closest: `imp-c16` is an argument and a file; `imp-c10`, `imp-c11`, `imp-c12`
are one site each. Nothing stacks file, class path, profile file, environment,
JSON, argument and default properties together.

`jar: no`. Args: `--spring.profiles.active=dev`, `--spring.config.import=optional:from-arg.properties`, `--k=from-arg-key`.
Environ: `SPRING_CONFIG_IMPORT=optional:from-env.properties`, `SPRING_APPLICATION_JSON={"spring.config.import":"optional:from-json.properties","marker.json":"1"}`.
Defaults: `spring.config.import=optional:from-defaults.properties`, `marker.defaults=1`.

| Path | Contents |
|---|---|
| classpath/application.properties | `k=cp` / `spring.config.import=optional:from-cp.properties` / `marker.cp=1` |
| classpath/from-cp.properties | `k=from-cp` / `only.cp=1` |
| work/from-cp.properties | `k=from-cp-work` / `only.cp-work=1` |
| work/application.properties | `k=work` / `spring.config.import=optional:from-work.properties` / `marker.work=1` |
| work/from-work.properties | `k=from-work` / `only.work=1` |
| work/application-dev.properties | `k=devfile` / `spring.config.import=optional:from-dev.properties` / `marker.devfile=1` |
| work/from-dev.properties | `k=from-dev` / `only.dev=1` |
| work/from-defaults.properties | `k=from-defaults` / `only.defaults=1` |
| work/from-json.properties | `k=from-json` / `only.json=1` |
| work/from-env.properties | `k=from-env` / `only.env=1` |
| work/from-arg.properties | `k=from-arg` / `only.arg=1` |

### r2-02-relaxed-env-spellings

Closest: `imp-c10` sets `SPRING_CONFIG_IMPORT` only; `imp-c14` sets
`SPRING_CONFIG_IMPORT_0` and `_1` only. The scalar, the trailing-underscore
form, the dotted name and the index are not set together.

Environ, all four:

- `SPRING_CONFIG_IMPORT=optional:from-plain.properties`
- `SPRING_CONFIG_IMPORT_=optional:from-trail.properties`
- `SPRING.CONFIG.IMPORT=optional:from-dotted.properties`
- `SPRING_CONFIG_IMPORT_0=optional:from-index.properties`

| Path | Contents |
|---|---|
| work/from-plain.properties | `k=plain` / `only.plain=1` |
| work/from-trail.properties | `k=trail` / `only.trail=1` |
| work/from-dotted.properties | `k=dotted` / `only.dotted=1` |
| work/from-index.properties | `k=index` / `only.index=1` |
| work/application.properties | `marker.file=1` |

### r2-03-indexed-versus-scalar

Closest: `imp-c07`, `imp-c13`, `imp-c14` each use one style in one source.
A file's indexed keys, an environment scalar and an argument index are not combined.

Args: `--spring.config.import[0]=optional:from-arg0.properties`.
Environ: `SPRING_CONFIG_IMPORT=optional:from-env.properties`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import[0]=optional:from-file0.properties` / `spring.config.import[1]=optional:from-file1.properties` |
| work/from-file0.properties | `k=file0` / `only.file0=1` |
| work/from-file1.properties | `k=file1` / `only.file1=1` |
| work/from-env.properties | `k=env` / `only.env=1` |
| work/from-arg0.properties | `k=arg0` / `only.arg0=1` |

### r2-39-indexed-and-scalar-same-file

Closest: `imp-c07` is indexed only, `imp-c08` is a comma scalar only.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:from-scalar.properties` / `spring.config.import[0]=optional:from-index0.properties` / `spring.config.import[1]=optional:from-index1.properties` |
| work/from-scalar.properties | `k=scalar` / `only.scalar=1` |
| work/from-index0.properties | `k=index0` / `only.index0=1` |
| work/from-index1.properties | `k=index1` / `only.index1=1` |

## 2. Activation that depends on an imported file

### r2-04-include-activates-later-import

Closest: `imp-e09` is an include from an imported file with no later import;
`imp-e25` is `spring.profiles.active` (not include) unblocking a document in
the same YAML file. Here the include unblocks a document in another file,
and that document imports a relative subdirectory.

Profile expressions: `extra`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:a.properties` |
| work/a.properties | `k=from-a` / `spring.profiles.include=extra` |
| work/application.yml | `yml: 1` / `---` / `spring:` / `  config:` / `    activate:` / `      on-profile: extra` / `    import: optional:sub/b.properties` / `k: from-extra-doc` |
| work/sub/b.properties | `k=from-b` / `only.b=1` |
| work/application-extra.properties | `k=from-app-extra` / `only.app-extra=1` |

### r2-05-subdir-profile-then-dotdot

Closest: `imp-e25` imports `b.properties` beside the YAML, and the file that
activates the profile is not under `./config/`. `imp-d17` is `../` without
a profile document.

Profile expressions: `dev`.

| Path | Contents |
|---|---|
| work/config/application.properties | `k=from-config` / `spring.config.import=optional:a.properties` |
| work/config/a.properties | `k=from-a` / `spring.profiles.active=dev` |
| work/config/application.yml | `yml: config` / `---` / `spring:` / `  config:` / `    activate:` / `      on-profile: dev` / `    import: optional:../outside.properties` / `k: from-dev-doc` |
| work/outside.properties | `k=from-outside` / `only.outside=1` |
| work/config/application-dev.properties | `k=from-config-dev` / `only.config-dev=1` |

### r2-06-import-from-profile-doc-sets-include

Closest: `imp-e08` is a profile *variant* setting `spring.profiles.active`.
No fixture imports an ordinary file from a profile document and has that
file set `spring.profiles.include`, unblocking a further document.

Profile expressions: `dev`, `extra`.

| Path | Contents |
|---|---|
| work/application.yml | `k: base` / `spring:` / `  config:` / `    import: optional:a.properties` / `---` / `spring:` / `  config:` / `    activate:` / `      on-profile: dev` / `    import: optional:b.properties` / `k: from-dev-doc` / `---` / `spring:` / `  config:` / `    activate:` / `      on-profile: extra` / `    import: optional:c.properties` / `k: from-extra-doc` |
| work/a.properties | `k=from-a` / `spring.profiles.active=dev` |
| work/b.properties | `k=from-b` / `spring.profiles.include=extra` |
| work/c.properties | `k=from-c` / `only.c=1` |
| work/application-extra.properties | `k=from-app-extra` / `only.app-extra=1` |
| work/b-extra.properties | `k=from-b-extra` / `only.b-extra=1` |

### r2-07-group-in-imported

Closest: `imp-e14` defines the group in the declaring file.

Args: `--spring.profiles.active=prod`. Profile expressions: `prod`, `db`, `cache`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:imp.properties` |
| work/imp.properties | `k=imp` / `spring.profiles.group.prod=db,cache` |
| work/imp-prod.properties | `k=imp-prod` / `only.imp-prod=1` |
| work/imp-db.properties | `k=imp-db` / `only.imp-db=1` |
| work/imp-cache.properties | `k=imp-cache` / `only.imp-cache=1` |
| work/application-prod.properties | `k=app-prod` / `only.app-prod=1` |
| work/application-db.properties | `k=app-db` / `only.app-db=1` |
| work/application-cache.properties | `k=app-cache` / `only.app-cache=1` |

## 3. optional, missing, unreadable, empty

### r2-08-unreadable-mandatory

Closest: none. `imp-b02` is a missing file, not an unreadable one.
Harness: write `work/secret.properties` as `k=secret`, then `chmod 000` it
before Spring and before Go. Import is mandatory.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=secret.properties` |
| work/secret.properties | `k=secret` |

### r2-09-unreadable-optional

Same file and mode as r2-08. The import is `optional:secret.properties`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:secret.properties` |
| work/secret.properties | `k=secret` |

### r2-11-path-is-directory

Closest: `inv-loc-required-file-is-directory` is a `spring.config.location`,
not an import. `imp-a30` is a directory location without a slash, and the
directory holds `application.properties`. Here the path looks like a file
and is a directory.

Harness: `work/extra.properties/` is a directory containing `inside.txt`
(`not config`). There is no file named `extra.properties`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=extra.properties` |

### r2-11b-slash-on-file

The location looks like a directory. The path is a file.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:extras/` |
| work/extras | `k=from-file` / `only.file=1` |

### r2-12a-group-second-missing

Closest: `imp-a26` is a `;` group of two files that exist. `imp-b07` is a
comma list, not a group.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=present.properties;missing.properties` |
| work/present.properties | `k=present` / `only.present=1` |

### r2-12b-jar-mandatory-missing

Closest: `imp-b03` is a `classpath:` location written in a working-directory
file. This one is relative to a resource inside the jar.

`jar: yes`.

| Path | Contents |
|---|---|
| classpath/application.properties | `k=base` / `spring.config.import=no-such.properties` |

### r2-12c-on-not-found-json

Closest: `imp-b04` is the argument, `imp-b12` the environment, `imp-b05` the
file. JSON is not tested. `imp-b13` shows ignore-from-an-argument keeps the
next import; this asks the same of JSON.

Environ: `SPRING_APPLICATION_JSON={"spring.config.on-not-found":"ignore"}`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=missing.properties,present.properties` |
| work/present.properties | `k=present` / `only.present=1` |

### r2-12d-on-not-found-defaults

Same files as r2-12c. No JSON. Defaults: `spring.config.on-not-found=ignore`.

### r2-13a-optional-group-first-missing

`optional:` is written on the first part only. Closest: `imp-a26` has no
missing part. `r2-55` in the older set is a location, not an import.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:missing.properties;present.properties` |
| work/present.properties | `k=present` / `only.present=1` |

### r2-13b-group-mandatory-then-optional-missing

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=present.properties;optional:missing.properties` |
| work/present.properties | `k=present` / `only.present=1` |

### r2-13c-optional-group-second-missing

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:present.properties;missing.properties` |
| work/present.properties | `k=present` / `only.present=1` |

### r2-14-comments-whitespace

Closest: `imp-b14` and `imp-b15` are zero-byte files.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:comments.properties,optional:whitespace.yaml,optional:separator.properties` |
| work/comments.properties | `# only a comment` |
| work/whitespace.yaml | three spaces, then a newline |
| work/separator.properties | `#---` |

## 4. Relative locations, class path, jar

### r2-15-file-scheme-not-relative

Closest: `imp-k22` is `file:./inner/` from a directory import.
`file:../` and `file:./../` from `./config/application.properties` are not
tested. Decoy files exist at every prefix so the value says which path won.

| Path | Contents |
|---|---|
| work/config/application.properties | `spring.config.import=optional:../rel.properties,optional:file:../file-parent.properties,optional:file:./../file-dot.properties` |
| work/rel.properties | `k=rel` / `only.rel=1` |
| work/file-parent.properties | `k=from-work` / `only.work=1` |
| work/config/file-parent.properties | `k=from-config` / `only.config=1` |
| work/file-dot.properties | `k=dot-from-work` / `only.dot-work=1` |
| fixture/file-parent.properties | `k=from-parent` / `only.parent=1` |
| fixture/file-dot.properties | `k=from-parent-dot` / `only.parent-dot=1` |

### r2-16-jar-dotdot

Closest: `imp-k01` is one `../` from `sub/`. This is two levels, a sibling
via `../`, and a `../../../` that leaves the jar root. All three are optional
so a missing escape does not hide the others.

`jar: yes`.

| Path | Contents |
|---|---|
| classpath/application.properties | `spring.config.import=optional:classpath:sub/deep/a.properties` |
| classpath/sub/deep/a.properties | `k=from-a` / `spring.config.import=optional:../../c.properties,optional:../peer.properties,optional:../../../escaped.properties` |
| classpath/c.properties | `k=from-c` / `only.c=1` |
| classpath/sub/peer.properties | `k=from-peer` / `only.peer=1` |

### r2-17a-classpath-dot-forms

Closest: `imp-a08` is `classpath:extra.properties`, `imp-a09` is `classpath:/extra.properties`.
`classpath:./`, `classpath:/./` and `classpath:sub/../` are not tested.
Decoys make a wrong clean visible.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:classpath:./extra.properties,optional:classpath:/./extra.properties,optional:classpath:sub/../extra.properties` |
| classpath/extra.properties | `k=cp-extra` / `only.cp=1` |
| classpath/sub/extra.properties | `k=cp-sub` / `only.sub=1` |
| work/extra.properties | `k=work-extra` / `only.work=1` |

### r2-17b-classpath-star-slash

Closest: `imp-g17` is `optional:classpath*:extra.properties` (no slash).
This one is mandatory and has the slash.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=classpath*:/extra.properties` |
| classpath/extra.properties | `k=cp-extra` |

### r2-18-location-additional-profile

Closest: `imp-k06` is a single-file location importing a sibling; `imp-k07`
is an additional location importing a sibling. They are not combined, and
neither adds a profile file of the single-file location nor a `../` import.

Args: `--spring.config.location=file:./custom/base.properties`, `--spring.config.additional-location=file:./add/`, `--spring.profiles.active=dev`.
Profile expressions: `dev`.

| Path | Contents |
|---|---|
| work/custom/base.properties | `k=base` / `spring.config.import=optional:peer.properties,optional:../sibling/other.properties` |
| work/custom/peer.properties | `k=peer` / `only.peer=1` |
| work/sibling/other.properties | `k=sibling` / `only.sibling=1` |
| work/custom/base-dev.properties | `k=base-dev` / `only.base-dev=1` |
| work/add/application.properties | `k=add` / `spring.config.import=optional:local.properties` |
| work/add/local.properties | `k=local` / `only.local=1` |
| work/add/application-dev.properties | `k=add-dev` / `only.add-dev=1` |
| work/application.properties | `k=from-root` / `only.root=1` |

### r2-27-dir-classpath-dedup

The README names this as a limit and says it was not recorded. Class path
is a directory, not a jar. `b.properties` imports the same bytes as
`classpath:/a.properties` via `file:../classpath/a.properties` (the
recorder's working directory is `work/`, so `../classpath/` is the fixture's
class path directory).

| Path | Contents |
|---|---|
| classpath/application.properties | `k=from-app` / `spring.config.import=optional:classpath:/a.properties,optional:classpath:/b.properties` |
| classpath/a.properties | `k=from-a` / `only.a=1` |
| classpath/b.properties | `k=from-b` / `spring.config.import=optional:file:../classpath/a.properties` |
| work/marker.properties | `marker.work=1` |

`work/application.properties` is absent, so the class path file is the one
Boot reads.

## 5. Wildcards, hints, odd paths

### r2-19-wildcard-order

Closest: `imp-a28` imports `file:./config/*/` and does not set one key from
several directories, and does not plant a dot-directory or a plain file in
the parent.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:file:./mods/*/` |
| work/mods/a/application.properties | `shared=a` / `k=a` |
| work/mods/b/application.properties | `shared=b` / `k=b` |
| work/mods/c/application.properties | `shared=c` / `k=c` |
| work/mods/.hidden/application.properties | `shared=hidden` / `k=hidden` |
| work/mods/not-a-dir.properties | `shared=file` / `k=file` |

### r2-20-wildcard-nested-profile

Closest: `imp-a27` is `config/*/extra.properties`, a file wildcard, with no
profile variant inside the match.

Args: `--spring.profiles.active=dev`. Profile expressions: `dev`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:file:./mods/*/cfg/` |
| work/mods/a/cfg/application.properties | `shared=a` / `k=a` |
| work/mods/a/cfg/application-dev.properties | `shared=a-dev` / `k=a-dev` |
| work/mods/b/cfg/application.properties | `shared=b` / `k=b` |
| work/mods/b/cfg/application-dev.properties | `shared=b-dev` / `k=b-dev` |

### r2-21-hint-misleading-profile

Closest: `imp-a20` is `[.yaml]` on an extensionless file, with no profile.
Every candidate below is valid YAML and valid properties (`k=...`), so a
wrong loader still yields a value instead of a parse error that hides the rest.

Args: `--spring.profiles.active=dev`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:fake.properties[.yaml],optional:raw[.yaml]` |
| work/fake.properties | `k=from-fake.properties` |
| work/fake.properties.yaml | `k=from-fake.properties.yaml` |
| work/fake.yaml | `k=from-fake.yaml` |
| work/fake-dev.properties | `k=from-fake-dev.properties` |
| work/fake-dev.yaml | `k=from-fake-dev.yaml` |
| work/fake.properties-dev | `k=from-fake.properties-dev` |
| work/fake.properties-dev.yaml | `k=from-fake.properties-dev.yaml` |
| work/raw | `k=from-raw` |
| work/raw.yaml | `k=from-raw.yaml` |
| work/raw-dev.yaml | `k=from-raw-dev.yaml` |
| work/raw-dev | `k=from-raw-dev` |

### r2-22-hint-utf16

Closest: `inv-hint-encoding-utf16` is a location hint, not an import.
`imp-i05` is ISO-8859-1, which is accepted.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:extra.properties[encoding=UTF-16]` |
| work/extra.properties | `k=extra` |

### r2-41-backslash

Closest: `imp-k03` is a space in a properties name. A backslash is not tested.
Both the slash path and the literal-backslash filename exist, with different
values. The properties file bytes are `spring.config.import=optional:sub\\extra.properties`
so the decoded value contains one backslash.

| Path | Contents |
|---|---|
| work/application.properties | bytes `spring.config.import=optional:sub\\extra.properties\n` / `k=base` |
| work/sub/extra.properties | `k=slash` / `only.slash=1` |
| work/sub\extra.properties | `k=backslash` / `only.backslash=1` |

### r2-42-bom

No `imp-*` fixture starts a file with a UTF-8 BOM (`EF BB BF`).

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=optional:bom.properties,optional:bom.yaml` |
| work/bom.properties | BOM then `k=bom-props\n` |
| work/bom.yaml | BOM then `k: bom-yaml\n` |

## 6. Multi-document files

### r2-23-properties-doc-placeholder

Closest: `imp-f01` resolves a placeholder in the same document. `imp-i07`
is an imported `#---` file whose second document does not import.

| Path | Contents |
|---|---|
| work/application.properties | `name=extra` / `k=doc0` / `#---` / `spring.config.import=optional:${name}.properties` / `k=doc1` |
| work/extra.properties | `k=from-extra` / `only.extra=1` |

### r2-24-imported-properties-doc-imports

Args: `--spring.profiles.active=dev`. The second document of the imported
file imports, and the location is a placeholder set in the first document.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:extra.properties` |
| work/extra.properties | `k=base` / `name=more` / `#---` / `spring.config.activate.on-profile=dev` / `spring.config.import=optional:${name}.properties` |
| work/more.properties | `k=from-more` / `only.more=1` |

### r2-24b-imported-properties-doc-inactive

Same files as r2-24. No arguments, so the `dev` document does not apply.

### r2-32-placeholder-earlier-yaml-doc

Closest: `imp-f13` is a placeholder defined in an inactive document.
`imp-e13` is a first document that imports, not a later document that imports
using the first document's key.

| Path | Contents |
|---|---|
| work/application.yml | `name: extra` / `k: doc0` / `---` / `spring:` / `  config:` / `    import: optional:${name}.properties` / `k: doc1` |
| work/extra.properties | `k=from-extra` / `only.extra=1` |

### r2-44-imported-yaml-doc-placeholder

Args: `--spring.profiles.active=dev`. The imported YAML's second document
imports, using a key from its first document.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:extra.yml` |
| work/extra.yml | `name: more` / `k: base` / `---` / `spring:` / `  config:` / `    activate:` / `      on-profile: dev` / `    import: optional:${name}.properties` / `k: devdoc` |
| work/more.properties | `k=from-more` / `only.more=1` |

### r2-40a-only-commas

Closest: `imp-k20` is empty `;` parts, not a value of only commas.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `spring.config.import=,,,` |

### r2-40b-yaml-null-item

Closest: `imp-k19` is a null import as a whole document, not a null item in
a list between two real locations.

| Path | Contents |
|---|---|
| work/application.yml | `k: base` / `spring:` / `  config:` / `    import:` / `      - optional:a.properties` / `      - null` / `      - optional:b.properties` |
| work/a.properties | `k=a` / `only.a=1` |
| work/b.properties | `k=b` / `only.b=1` |

## 7. Cycles and the same file twice

### r2-25-cycle-three

Closest: `imp-d08` is a two-file cycle.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:a.properties` |
| work/a.properties | `k=a` / `spring.config.import=optional:b.properties` |
| work/b.properties | `k=b` / `spring.config.import=optional:c.properties` |
| work/c.properties | `k=c` / `spring.config.import=optional:a.properties` |

### r2-26-four-spellings

Closest: `imp-d11` is `a.properties` and `./a.properties`. `imp-k12` is
`config/../a.properties` and `a.properties`. `file:` is not in either list.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:extra.properties,optional:./extra.properties,optional:file:./extra.properties,optional:sub/../extra.properties` |
| work/extra.properties | `k=extra` / `only.extra=1` |

### r2-28-symlink

No `imp-*` fixture uses a symlink. Harness, before either run:
`ln -sfn real.properties work/link.properties`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:real.properties,optional:link.properties` |
| work/real.properties | `k=real` / `only.real=1` |

### r2-29-absolute-existing

The README says an absolute `file:` import of a file that exists was not
recorded. Harness: `ABS` is the absolute path of this fixture's `work`
directory, computed when the fixtures are generated, and written into the
import. Both files exist.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:file:ABS/abs-extra.properties,optional:ABS/abs-bare.properties` |
| work/abs-extra.properties | `k=abs-extra` / `only.abs-extra=1` |
| work/abs-bare.properties | `k=abs-bare` / `only.abs-bare=1` |

## 8. Placeholders

### r2-30-placeholder-default-scheme

Closest: `imp-f06` is `${nope:extra}.properties`, a default that is a name
fragment. A default that itself contains a colon and a scheme is not tested.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:${missing.file:file:./extra.properties},optional:${missing.cp:classpath:/cp-extra.properties},optional:${missing.short:sub/dir}/a.properties` |
| work/extra.properties | `k=from-file-default` / `only.file=1` |
| classpath/cp-extra.properties | `k=from-cp-default` / `only.cp=1` |
| work/sub/dir/a.properties | `k=from-short` / `only.short=1` |

### r2-31a-placeholder-comma-list

Closest: `imp-f05` says a placeholder is not resolved from a file imported
on the same line. Nothing resolves a placeholder to a comma-separated list.
A file whose name is the literal text `a.properties,b.properties` is planted
so a split and a literal name give different values.

| Path | Contents |
|---|---|
| work/application.properties | `where=a.properties,b.properties` / `spring.config.import=optional:${where}` |
| work/a.properties | `k=a` / `only.a=1` |
| work/b.properties | `k=b` / `only.b=1` |
| work/a.properties,b.properties | `k=literal-comma` / `only.literal=1` |

### r2-31b-placeholder-to-vault

The placeholder resolves to a kind the maker refuses. The refusal, if it
fires, must name the feature. The value is resolved text, not the literal
`${where}`.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `where=optional:vault://secret/app` / `spring.config.import=${where}` |

### r2-33a-placeholder-nested-env

Closest: `imp-f02` puts the environment variable directly in the import.
A nested placeholder whose leaf comes from the environment is not tested.

Environ: `LEAF=nested`.

| Path | Contents |
|---|---|
| work/application.properties | `prefix=sub` / `outer=${prefix}/${leaf}.properties` / `spring.config.import=optional:${outer}` |
| work/sub/nested.properties | `k=nested` / `only.nested=1` |

### r2-33b-placeholder-from-json

Closest: `imp-f14` is default properties, `imp-f02` is an environment
variable in the location text. The import is in the file; the value it
needs is only in `SPRING_APPLICATION_JSON`.

Environ: `SPRING_APPLICATION_JSON={"target.file":"from-json.properties"}`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:${target.file}` |
| work/from-json.properties | `k=from-json` / `only.json=1` |

### r2-33c-import-in-json-placeholder-from-file

The import itself is in JSON and its placeholder is defined in the file.
Closest: `imp-f15` is the placeholder in an argument, with the value also
in an argument.

Environ: `SPRING_APPLICATION_JSON={"spring.config.import":"optional:${target.file}"}`.

| Path | Contents |
|---|---|
| work/application.properties | `target.file=from-file.properties` / `k=base` |
| work/from-file.properties | `k=from-file` / `only.file=1` |

### r2-34-placeholder-circular

Closest: `imp-f07` is an unresolvable placeholder, not a cycle.

| Path | Contents |
|---|---|
| work/application.properties | `k=base` / `imp=${imp}` / `spring.config.import=optional:${imp}` |

### r2-37-env-content-imports

Closest: `imp-i01` is an `env:` import whose value is ordinary keys.
Nothing puts `spring.config.import` inside that value. The recorder's
process environment may contain a newline (the newline check applies to
directives, not to `environ`). The value of `EXTRA_PROPS` is two lines:
`k=from-env` and `spring.config.import=optional:more.properties`.

| Path | Contents |
|---|---|
| work/application.properties | `spring.config.import=optional:env:EXTRA_PROPS` |
| work/more.properties | `k=from-more` / `only.more=1` |

## 9. Schemes, case, and URL syntax

Each of these is its own fixture so a refusal does not hide a neighbour.

### r2-35a-uppercase-file

`spring.config.import=optional:FILE:./a.properties`. `work/a.properties` is `k=from-a`.

### r2-35b-uppercase-classpath

`spring.config.import=optional:CLASSPATH:/a.properties`.
`classpath/a.properties` is `k=from-cp`. `work/a.properties` is `k=from-work`.

### r2-35c-uppercase-configtree

`spring.config.import=optional:CONFIGTREE:/run/secrets/`. `work/application.properties` also has `k=base`.

### r2-35d-uppercase-http

`spring.config.import=optional:HTTP://127.0.0.1/x.properties`. `k=base` in the same file.

### r2-35e-uppercase-optional

The word optional is uppercase, and there is no lowercase `optional:` prefix.
`spring.config.import=OPTIONAL:vault://secret/app`. `k=base`.

### r2-35f-uppercase-env

`spring.config.import=optional:ENV:MY_CFG`. Environ: `MY_CFG=k=from-env` (one line).

### r2-35g-semicolon-configtree

Closest: `imp-g25` is `vault` as the second part. `location-configtree-prefix-in-group` is a `spring.config.location`, not an import.

`spring.config.import=optional:a.properties;configtree:/run/secrets/`. `work/a.properties` is `k=a`.

### r2-35h-aws-parameterstore

Closest: the `imp-g*` rows use `aws-parameterstore:` as a refused kind, but
the location text in the table is the prefix, and the hyphen is the point
of the maker's wider-than-`URL_PREFIX` rule. This row is the import
`optional:aws-parameterstore:my-param` with `k=base`, so a silent treatment
as a relative file would show up as a loaded file or a missing-file error
rather than the named refusal.

### r2-36a-file-percent

`spring.config.import=optional:file:./a%20b.properties`.
`work/a b.properties` is `k=space`. `work/a%20b.properties` is `k=literal`.

### r2-36b-file-fragment

`spring.config.import=optional:file:./a.properties#frag`. `work/a.properties` is `k=a`.

### r2-36c-file-host

`spring.config.import=optional:file://localhost/tmp/jago-no-such`. `k=base`.

### r2-36d-file-triple-slash

Harness: `ABS` is the absolute path of `work`. The import is
`optional:file://ABS/triple.properties` (three slashes before the absolute
path: `file://` + `/...`). `work/triple.properties` is `k=triple`.

## 10. What this list does not contain

These are already an `imp-*` fixture, so they are not run again: a single
relative import, a two-file cycle, a self import, `optional:` on a missing
file, an empty file, one profile variant, `spring.profiles.active` set by an
imported file (`imp-e07`), a profile group in the declaring file (`imp-e14`),
`classpath*:` without a slash (`imp-g17`), and the pilot jar placements
(`imp-h*`). The maker's own suite is cited from the previous reviewer's
completed step (tests pass; 48 fixtures re-recorded byte for byte) and is
not re-run here.

Count: 62 scenarios. r2-11, r2-12, r2-13, r2-17, r2-24, r2-33, r2-35, r2-36
and r2-40 use letter suffixes and are separate fixtures.
