# Pre-run Adversarial Scenario List (`rt/config` `spring.config.import` review)

Committed BEFORE recording or running any of these scenarios against Spring Boot or `rt/config`.
No scenario is tuned after seeing results.

Each scenario will be recorded from real Spring Boot on both **4.2.0** (petclinic `BOOT-INF/lib`) and **4.1.3** (`testdata/recorder/boot-4.1`), then replayed through `rt/config.Load`.

Outcomes per scenario and Boot line:
- `MATCH` — every property, active profile, property source list/order, source keys, queries, binds, profile expressions, and (where Boot fails) error/message matches.
- `REFUSED BY NAME` — `rt/config` returns `*config.UnsupportedError` naming the documented feature.
- `MISMATCH` — Boot's answer and `rt/config`'s answer disagree (or a refusal fails to fire / fires silently or with the wrong behavior).

## 1. Precedence (10 scenarios)

| ID | Description |
|---|---|
| `ri-01-prec-matrix-all-layers` | Same keys across packaged `application.properties`, external `application.yml` (doc1 importing `imp.yaml` + doc2), `application-dev.yml`, `imp.yaml`, `imp-dev.yaml`, environment variable, and CLI argument (`--spring.profiles.active=dev`). Tests every pairing. |
| `ri-02-prec-two-imports-order-ab` | `spring.config.import=a.properties,b.properties`, both setting `shared`. |
| `ri-03-prec-two-imports-order-ba` | `spring.config.import=b.properties,a.properties`, reversed order of `ri-02`. |
| `ri-04-prec-nested-import-vs-first-later-keys` | `application.yml` doc1 imports `a.yml` (which imports `b.yml`); doc2 sets overlapping keys. Tests nested import vs declaring file's later document keys. |
| `ri-05-prec-profile-file-import-vs-base` | `application-dev.properties` imports `dev-extra.properties` while `application.properties` sets the same key (`--spring.profiles.active=dev`). |
| `ri-06-prec-multi-level-decl-all-four` | Imports declared at 4 levels simultaneously: CLI arg, environment, external file, packaged file, all setting `shared` and distinct keys. |
| `ri-07-prec-semicolon-group-order` | `spring.config.import=a.properties;b.properties` where both exist and set `shared`. |
| `ri-08-prec-env-import-vs-file-import` | `spring.config.import=file:./a.properties,env:EXTRA_CFG` vs OS env key precedence. |
| `ri-09-prec-imported-later-doc-vs-nested-import` | Imported `a.yml` doc1 imports `b.yml` and sets `k=a1`; doc2 sets `k=a2`; `b.yml` sets `k=b`. |
| `ri-10-prec-defaults-import-vs-packaged` | `Defaults` declares `spring.config.import=from-def.properties`; packaged `application.properties` sets `shared=cp`, imported file sets `shared=def`. |

## 2. Location Resolution (13 scenarios)

| ID | Description |
|---|---|
| `ri-11-loc-rel-packaged-jar` | `classpath_jar: true`; `spring.config.location=classpath:/sub/app.properties` imports relative `peer.properties` inside the jar. |
| `ri-12-loc-rel-external-config` | External `./config/application.properties` imports `sub/extra.properties` and `../root-extra.properties`. |
| `ri-13-loc-rel-spring-config-location` | `--spring.config.location=file:./custom/base.properties` imports `peer.properties` and `../sibling/other.properties`. |
| `ri-14-loc-rel-additional-location` | `--spring.config.additional-location=file:./add/` where `add/application.properties` imports `local.properties` and `classpath:cp-only.properties`. |
| `ri-15-loc-rel-classpath-dir` | `classpath_jar: true`; `classpath/application.properties` imports `sub/` (trailing slash) containing `application.properties` which imports `inner.properties`. |
| `ri-16-loc-dotdot-chain-and-trailing-slash` | `--spring.config.location=file:./a/b/` where `a/b/application.properties` imports `../../shared/` (trailing slash via `..`). |
| `ri-17-loc-spaces-and-nonascii-yaml` | `application.yml` imports `"dir with space/café résumé.yaml"` (spaces and non-ASCII UTF-8). |
| `ri-18-loc-windows-backslash` | `application.properties` imports `sub\extra.properties` (Windows-style backslash separator; `work/sub/extra.properties` exists). |
| `ri-19-loc-hint-extensionless-and-misleading` | `application.properties` imports `rawcfg[.yaml]` (extensionless) and `fake.properties[.yaml]` (misleading `.properties` extension containing YAML), with `--spring.profiles.active=dev` and both `fake.properties-dev` and `fake-dev.properties` present. |
| `ri-20-loc-dir-with-profile-variants` | `application.properties` imports `confdir/` containing `application.properties`, `application-dev.properties`, `application-prod.yml`, with `--spring.profiles.active=dev,prod`. |
| `ri-21-loc-wildcard-order-and-multi` | `application.properties` imports `mods/*/` where `mods/` has `c/`, `a/`, `b/`, and `.hidden/`, each containing `application.properties`. |
| `ri-22-loc-symlink-file-and-dedup` | `work/real.properties` and symlink `work/link.properties -> real.properties`; `application.properties` imports `real.properties,link.properties` (dynamic symlink creation). |
| `ri-23-loc-absolute-existing-file` | Importing an existing absolute path `file:<abs>/abs-extra.properties` and bare `<abs>/abs-bare.properties` (dynamic scratch path). |

## 3. Activation & Profiles (8 scenarios)

| ID | Description |
|---|---|
| `ri-24-act-on-profile-importer-and-imported` | `on-profile` on importing docs (`dev`, `prod`) and inside imported `imp.yml` (`dev`, `!dev`, `qa`). |
| `ri-25-act-on-cloud-platform-both` | `on-cloud-platform` on importing docs (`kubernetes`, `heroku`) and inside imported `k8s.yml` (`kubernetes`, `cloud_foundry`) with `KUBERNETES_SERVICE_HOST` + `KUBERNETES_SERVICE_PORT`. |
| `ri-26-act-import-sets-profiles-active` | Imported `imp.properties` sets `spring.profiles.active=dev`; `imp-dev.properties` and `application-dev.properties` exist. |
| `ri-27-act-import-sets-profiles-include` | Imported `imp.properties` sets `spring.profiles.include=extra`; `imp-extra.properties` and `application-extra.properties` exist. |
| `ri-28-act-import-sets-profiles-group` | Imported `imp.properties` sets `spring.profiles.group.prod=db,cache`; `--spring.profiles.active=prod`; `imp-db.properties` and `imp-cache.properties` exist. |
| `ri-29-act-profile-doc-import-sets-active` | `application.yml` doc with `on-profile: dev` imports `bad.properties` setting `spring.profiles.active=other` (Boot error & message check). |
| `ri-30-act-profile-variant-sets-include` | `application.properties` imports `imp.properties`; `--spring.profiles.active=dev`; `imp-dev.properties` sets `spring.profiles.include=extra` (Boot error & message check). |
| `ri-31-act-variant-via-default-profiles` | `application.properties` sets `spring.profiles.default=fallback` and imports `imp.properties`; `imp-fallback.properties` and `imp-default.properties` exist. |

## 4. Placeholders in Import Value (6 scenarios)

| ID | Description |
|---|---|
| `ri-32-ph-later-key-same-file` | `application.properties` declares `spring.config.import=${target.file}` above `target.file=late.properties`. |
| `ri-33-ph-later-doc-same-yaml` | `application.yml` doc1 declares `spring.config.import: ${target.file}`; doc2 defines `target.file: from-doc2.properties`. |
| `ri-34-ph-from-profile-file` | `application.properties` declares `spring.config.import=optional:${from.prof:fallback.properties}`; `application-dev.properties` sets `from.prof=dev-target.properties` (`--spring.profiles.active=dev`). |
| `ri-35-ph-from-env-and-nested` | `spring.config.import=${outer}` where `outer=${prefix}/${name}.properties`, `prefix=sub`, env sets `NAME=nested`. |
| `ri-36-ph-undefined-mandatory` | `spring.config.import=${missing.no.def}` (mandatory undefined placeholder). |
| `ri-37-ph-undefined-optional-and-default` | `spring.config.import=optional:${undef.one},optional:${undef.two:fallback.properties}`. |

## 5. Failure & Edge Cases (19 scenarios)

| ID | Description |
|---|---|
| `ri-38a-missing-in-profile-file` | Missing mandatory import in `application-dev.properties`. |
| `ri-38b-missing-in-imported-file` | Missing mandatory import in `a.properties` imported by `application.properties`. |
| `ri-38c-missing-in-arg` | Missing mandatory import in `--spring.config.import=nope.properties`. |
| `ri-38d-missing-in-env` | Missing mandatory import in `SPRING_CONFIG_IMPORT=nope.properties`. |
| `ri-38e-missing-in-json` | Missing mandatory import in `SPRING_APPLICATION_JSON`. |
| `ri-38f-missing-in-defaults` | Missing mandatory import in `Defaults`. |
| `ri-39-fail-optional-dir-and-wildcard` | `spring.config.import=optional:missingdir/,optional:missingwild/*/`. |
| `ri-40a-group-optional-first-missing` | `spring.config.import=optional:missing.properties;present.properties`. |
| `ri-40b-group-mandatory-first-optional-second-missing` | `spring.config.import=present.properties;optional:missing.properties`. |
| `ri-40c-group-optional-first-second-missing` | `spring.config.import=optional:present.properties;missing.properties`. |
| `ri-41a-on-not-found-json` | `SPRING_APPLICATION_JSON` sets `spring.config.on-not-found=ignore`, `application.properties` has missing mandatory import. |
| `ri-41b-on-not-found-defaults` | `Defaults` sets `spring.config.on-not-found=ignore`, `application.properties` has missing mandatory import. |
| `ri-41c-on-not-found-imported` | Imported `a.properties` sets `spring.config.on-not-found=ignore`; `application.properties` imports `a.properties,nope.properties`. |
| `ri-42-fail-cycle-three-files` | Three-file cycle: `a.properties` -> `b.properties` -> `c.properties` -> `a.properties`. |
| `ri-43-fail-same-file-diff-spellings` | Same file imported under 4 spellings: `extra.properties`, `./extra.properties`, `file:./extra.properties`, `sub/../extra.properties`. |
| `ri-44-fail-malformed-yaml-imported` | `spring.config.import=optional:bad.yaml` where `bad.yaml` has invalid YAML syntax (`a: [unclosed`). |
| `ri-45-fail-malformed-props-imported` | `spring.config.import=bad.properties` where `bad.properties` has an invalid `\uZZZZ` escape. |
| `ri-46-fail-bom-files` | `application.properties` imports `bom.properties` (UTF-8 BOM) and `bom.yaml` (UTF-8 BOM). |
| `ri-47a-only-commas` | `spring.config.import=,,,`. |
| `ri-47b-spaces-around-commas` | `spring.config.import= optional:a.properties , optional:b.properties `. |
| `ri-47c-yaml-list-with-null` | YAML list import `[optional:a.properties, null, optional:b.properties]`. |
| `ri-48a-unreadable-mandatory` | `chmod 000` unreadable file imported as mandatory (dynamic scratch permissions). |
| `ri-48b-unreadable-optional` | `chmod 000` unreadable file imported as `optional:` (dynamic scratch permissions). |

## 6. Refusals — Unusual Spellings & Sites (14 scenarios)

| ID | Description |
|---|---|
| `ri-49-ref-uppercase-vault` | `spring.config.import=optional:VAULT://secret/app` |
| `ri-50-ref-uppercase-configtree` | `spring.config.import=optional:CONFIGTREE:/run/secrets/` |
| `ri-51-ref-uppercase-http` | `spring.config.import=optional:HTTP://localhost/x.properties` |
| `ri-52a-ref-uppercase-file` | `spring.config.import=optional:FILE:./a.properties` |
| `ri-52b-ref-uppercase-classpath` | `spring.config.import=optional:CLASSPATH:/a.properties` |
| `ri-52c-ref-uppercase-env` | `spring.config.import=optional:ENV:MY_CFG` |
| `ri-52d-ref-uppercase-resource` | `spring.config.import=optional:RESOURCE:vault://secret/app` |
| `ri-52e-ref-uppercase-optional` | `spring.config.import=OPTIONAL:vault://secret/app` |
| `ri-53-ref-prefix-relative-path` | `spring.config.import=optional:vault:relative/path` |
| `ri-54-ref-double-optional` | `spring.config.import=optional:optional:vault://secret/app` |
| `ri-55-ref-group-second-configtree` | `spring.config.import=optional:a.properties;configtree:/run/secrets/` |
| `ri-56-ref-group-second-http` | `spring.config.import=optional:a.properties;http://localhost/x.properties` |
| `ri-57-ref-group-second-vault` | `spring.config.import=optional:a.properties;vault://secret/app` |
| `ri-58a-ref-inside-optional-import` | `application.properties` imports `optional:sub.properties` which imports `optional:aws-secretsmanager:my-secret`. |
| `ri-58b-ref-in-defaults` | `Defaults` sets `spring.config.import=optional:sm://my-secret`. |

## 7. Pilot's Shape — Extra Placements & Real `java -jar` (3 scenarios)

| ID | Description |
|---|---|
| `ri-59-pilot-config-wildcard-dir` | `classpath_jar: true`; packaged `application.properties` has `spring.config.import=optional:oidc.properties`; `oidc.properties` only at `work/config/oidc/oidc.properties` (`./config/*/`). |
| `ri-60-pilot-classpath-config-subdir` | `classpath_jar: true`; packaged `application.properties` at jar root has `spring.config.import=optional:oidc.properties`; `oidc.properties` only at `classpath/config/oidc.properties`. |
| `ri-61-pilot-real-java-jar` | Real `java -jar` invocation from a separate working directory, testing all 5 README placements + beside-jar + `./config/*/` (dynamic probe in scratch). |

Total: **78 scenarios** (73 static fixture cases + 5 dynamic probes: `ri-22` symlink, `ri-23` absolute existing file, `ri-48a`/`ri-48b` unreadable `chmod 000` files, `ri-61` real `java -jar` launch).
