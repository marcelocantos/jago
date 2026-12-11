# J47 review

Reviewer: Grok 4.7. Author of the patch: Claude Mythos 5.2. Tree reviewed: `e63bee4c` (the four commits below), in a detached scratch worktree. The product tree was not built or edited. Probes: [docs/reviews/j47/classify-main.go.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/classify-main.go.txt), [docs/reviews/j47/txsubst-main.go.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/txsubst-main.go.txt). Raw output: [classify-output.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/classify-output.txt), [txsubst-output.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/txsubst-output.txt), [parent-tests.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/parent-tests.txt).

J47 in [docs/judgement-calls.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/judgement-calls.md) is treated as a claim. The oracle replays it cites were not re-run (no JVM). What follows was read or measured on `e63bee4c`.

## Verdicts

| Commit | Verdict |
|---|---|
| `60be5358` A JSON type the mapper has no description of is refused by name | **REJECT** |
| `e91211d8` FieldError.getRejectedValue() of a null property is null | **REJECT** |
| `e6c7dd43` (only `internal/build/manifest_test.go` and G32 in `internal/gen/DECISIONS.md`) | **ACCEPT** |
| `e63bee4c` a test that a JSON pack gap is refused by name | **ACCEPT** |

### Required changes, most serious first

1. `60be5358`. A gap that is not a `*json.WriteError` or a `*json.Error` still becomes a Java exception. [rt/web/respond.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go) `writeJSON` at the final else (line 346) panics `newNotWritable` for anything else, including `*witness.Unsupported` from `Type.Unwritable`. [rt/web/bind.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/bind.go) `readFailure` (lines 833–836) returns `newConversion` for anything that is not a `*json.Error`. Measured cases that take those branches: `Unwritable`, `Unreadable`, `ErrEncoding`, `ErrInvalidMemberName`, `ErrCreatorFallback`, `ErrExtendedYear`. Each message says the pack does not implement the case, or the comment says Jackson would have read it. An exception handler can answer `HttpMessageNotWritableException` and `HttpMessageConversionException`, and what no handler takes is Boot's error page. That is the failure this commit says it closed.
2. `60be5358`. Four `ClassDefinition` sites are the pack's own gap and are flagged `NotImplemented: false`, so `writeJSON` / `readFailure` raise `HttpMessageConversionException`. [rt/json/temporal.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go) lines 403 and 610 (a pattern letter `compilePattern` does not implement, on write and on read). [rt/json/write.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) lines 278 and 755 (a value that is not an enum constant, as a value and as a map key). Mark them as the pack's gap, the same way the undescribed-bean sites are marked.
3. `60be5358`. [rt/web/respond.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go) `renderError` (lines 685–687) panics the raw error from `Mapper.Write`. A `NotImplemented` `*WriteError` raised while writing Boot's error body never becomes `packRefusal`. `App.filtered` then re-panics it, because `describe` does not recognise `*WriteError`. Use the same refusal as `writeJSON`.
4. `e91211d8`. [rt/web/validation.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/validation.go) `errorAttributes` (line 197) still stores `fe.RejectedValue` through `rejected` without `nullRejected`. A null String is `"\xff"` in that map. Boot's error JSON then writes a string, not null. The same file's `newNotValid` was updated to print `"null"`. This consumer was not.

## 1. Paths from rt/json through rt/web

**Verdict.** Yes. Two families remain. A `*WriteError` or `*json.Error` with `NotImplemented` set is refused by name (501) in `writeJSON` (respond.go:315–318) and `readFailure` (bind.go:838–841), and `App.filtered` (app.go:958–960) answers it. Everything else below still becomes a Java exception. `renderError` does not consult the flag at all.

The web fate in the table is what those two functions do with the error the probe produced. Command: `GOWORK=off go run .` in `j47probe/classify` ([classify-output.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/classify-output.txt)). Kind: measured, except the fixture column, which is read.

### Writes that produce `ClassDefinition`

| Site | Classed as | Correct? |
|---|---|---|
| [write.go:278](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) enum value is not a constant. `NotImplemented` false. Probe message `json: value 99 is not a constant of Color`. | Jackson | **No.** The text is the pack's. A Java enum has no such value, and no fixture under `rt/json/testdata` or `rt/web/testdata` records Jackson throwing this. `writeJSON` raises `HttpMessageConversionException`. |
| [write.go:327](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) default kind. `NotImplemented` true. Probe: `writing type mystery.Type` → 501. | Pack gap | Yes. |
| [write.go:437](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) runtime Go type missing from the mapper, or registered but not `KindBean`. `NotImplemented` true. Probe: undescribed `*plainBean` where `Object` is declared, and a registered enum where a bean is declared. Both 501. | Pack gap | Yes for the flag. The message says "no description" for the registered enum as well. Jackson would write the enum. 501 is the right answer for a pack gap; the wording is wrong. See question 6. |
| [write.go:512](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) direct self-reference. `NotImplemented` false. Probe message `[simple type, class Node]`. Fixture [rt/json/testdata/fixtures/boot-4.0/graphs/graphs.json](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/testdata/fixtures/boot-4.0/graphs/graphs.json) records `Direct self-reference leading to cycle` as `InvalidDefinitionException`. | Jackson | Yes. |
| [write.go:755](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) enum map key is not a constant. Same message and flag as line 278. | Jackson | **No.** Same reason as line 278. |
| [write.go:774](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) map key type outside the supported set. `NotImplemented` true. Probe: `java.lang.Float` → 501. | Pack gap | Yes. No fixture shows Jackson raising `InvalidDefinitionException` for a float key. Judgement: Jackson's key serializer stringifies `Float`. 501 is the pack-gap answer. |
| [write.go:825](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) `dynamic` for `java.lang.Object` when `byGo` and `Classify` both miss. `NotImplemented` true. Probe: 501, and the message names the describe list. This is the petclinic advice path. | Pack gap | Yes. |
| [temporal.go:403](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go) `compilePattern` fails while writing. `NotImplemented` false. Probe message `json: pattern "ppp": pattern letter 'p' (count 3) is not implemented`. The pattern comes from the witness, so Jackson accepted it. | Jackson | **No.** Pack gap, delivered as `HttpMessageConversionException`. |

`Write` returns `t.Unwritable` before any of the above ([write.go:18–20](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go)). `bean` returns it again at line 441. That error is `*witness.Unsupported`, not a `*WriteError`. The probe's "write Unwritable sentinel" is `json: not implemented for HasSerializer: serializer com.example.Custom`, and `writeJSON`'s final else turns it into `HttpMessageNotWritableException`. A witnessed serializer the pack does not implement, `@JsonTypeInfo`, and an unknown witness kind all land here (`witness.build`, [witness.go:760–882](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/witness/witness.go)). This is the fallback the question names, and it is a pack gap answered as a Java exception.

### Reads that produce `ClassDefinition`

| Site | Classed as | Correct? |
|---|---|---|
| [read.go:150](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go) `missingInstantiator` for an array. `NotImplemented` false. Probe: `Cannot construct instance of java.lang.String[]` from the JSON string `"x"`. Fixture [containers.json](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/testdata/fixtures/boot-4.0/default/containers.json) `containers.txt:52`: cause `InvalidDefinitionException`, Spring `HttpMessageConversionException`. | Jackson | Yes. Non-array `missingInstantiator` is `ClassMismatched`, not definition. |
| [read.go:294](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go) default kind. `NotImplemented` true. Probe: 501. | Pack gap | Yes. |
| [read.go:1050](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go) Jackson 3, a creator property repeated after the instance exists. `NotImplemented` false. Probe original `No fallback setter/field defined for creator property 'currency'`. Fixture [tail31.json](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/testdata/fixtures/boot-4.0/tail31/tail31.json) `tail31.txt:144`: `InvalidDefinitionException`, Spring `HttpMessageConversionException`. | Jackson | Yes. |
| [read.go:1045](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go) the Jackson 2 arm of that same branch panics `ErrCreatorFallback`, which is not a `*json.Error`. Probe: the sentinel's own text, and `readFailure` maps it to `HttpMessageConversionException`. The comment says Jackson 2 may set a field the dump does not record. | Pack gap | **No.** It never becomes `NotImplemented`. It is the non-`*json.Error` branch. |
| [read.go:1595](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go) map key type. `NotImplemented` true. Probe: `a map key of type float` → 501. Enum keys that are merely unknown are `ClassInvalidFormat` (fixture `enums.json`, "not one of the values accepted for Enum class"), not this site. | Pack gap | Yes. |
| [temporal.go:610](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go) `compilePattern` fails while reading. `NotImplemented` false. Probe: the same `pattern letter 'p'` message, delivered as `HttpMessageConversionException`. | Jackson | **No.** Same pack gap as the write. |

### The two fallbacks

`writeJSON` after the `*WriteError` arm ([respond.go:345–347](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go)): the comment says "A type this pack refuses" and the code panics `newNotWritable`. Measured for `*witness.Unsupported`.

`readFailure` when the error is not a `*json.Error` ([bind.go:833–836](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/bind.go)): the comment says "A type or input this pack refuses" and the code returns `newConversion`. Measured:

- `Unreadable` `@JsonAnySetter` → `HttpMessageConversionException`
- `ErrEncoding` (UTF-16 BOM). Comment at [read.go:85–87](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go): Jackson would detect UTF-16 or UTF-32.
- `ErrInvalidMemberName`. Comment at read.go:71–74: Jackson reads on.
- `ErrCreatorFallback`. Comment at read.go:78–83: Jackson 2 may set the field.
- `ErrExtendedYear`, input `"+1234567-01-02T03:04:05Z"` as `java.util.Date`. Comment at [temporal.go:1195–1198](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go): Jackson parses a year of more than six digits.

`renderError` ([respond.go:685–687](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go)) panics that raw error. Kind: read. A gap raised there does not become 501, and it is not a Java exception `filtered` will turn into Boot's page either: `describe` ([app.go:426–436](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go)) does not recognise `*WriteError` or `*witness.Unsupported`, so `filtered` re-panics and the Go server takes the panic.

## 2. Can packRefusal be recovered before App.filtered?

**Verdict.** Not on the path from a JSON read or write to the client. `tx.Run` can replace a non-Java panic, and a probe shows it, but the JSON gap is not raised inside `tx.Run`.

`packRefusal` is not a Java throwable ([wrapped.go:224–228](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/wrapped.go)). `java.Caught` returns nil for it, and every recover below re-panics when `describe` or `Caught` says it is not Java. Kind: read.

| Site | What it does with packRefusal |
|---|---|
| `Ctx.Entity` defer, [respond.go:75–86](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go) | Restores headers only for `HttpMediaTypeNotAcceptableException` before Spring 7.1, then `panic(r)`. |
| `App.invoke`, [app.go:1314–1320](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) | Re-panics when `describe` is false. A Java throwable from the handler is dropped and resolution continues. `packRefusal` is not dropped. |
| `App.doDispatch`, [app.go:1054–1058](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) | Re-panics when `describe` is false. `resolve` is only entered for a Java throwable. |
| `App.filtered`, [app.go:958–960](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) | The sink: `refusePack`, 501, body `jago: ` plus the text. |
| `renderError` | Does not catch it. See question 1. |
| `FilterChainProxy.DoFilter`, [rt/security/chain.go:270–277](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/chain.go) | `Caught` nil → `panic(r)`. |
| `exceptionTranslationFilter`, [rt/security/filters.go:501–503](/Users/marcelo/work/github.com/marcelocantos/jago/rt/security/filters.go) | Same. |
| `ProviderManager.attempt` | Same shape: re-panic when `Caught` is nil. |
| [internal/gen/support/web.go.tmpl](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/support/web.go.tmpl) lines 234–241 | Recover runs while the handler func is being built, not while it serves a request. A non-`error` panic is re-panicked. `packRefusal` is not an `error`. |
| [rt/web/instanceof.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/instanceof.go) lines 65 and 93 | Swallows a failed `Class_().GetName` or `UnsupportedOperationException` from `getSuperclass`. Anything else is re-panicked. Not on the `packRefusal` path. |

`tx.Run` ([rt/tx/aspect.go:169–198](/Users/marcelo/work/github.com/marcelocantos/jago/rt/tx/aspect.go)) is the one recover that can substitute. `catch` takes every panic. If rollback returns, line 174 panics the original value again. If rollback panics, `completeAfterThrowing` panics that failure and the original is gone. `TransactionTemplate.Execute` (lines 256–263) does the same, and `IsUnchecked` is true for a non-throwable, so it re-panics rather than wrapping `UndeclaredThrowableException`, unless rollback itself throws. Probe [txsubst-output.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/txsubst-output.txt): with rollback succeeding, the escaped value is the gap struct; with rollback throwing `rollback failed`, the escaped value is that error. Kind: measured. `packRefusal` is unexported, so the probe uses a struct of the same kind (a non-throwable). `java.Caught` is nil for both.

That substitution is not on the JSON path. The generated handler binds, calls `impl`, then writes ([web.go.tmpl:259–271](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/support/web.go.tmpl)). `tx.Run` wraps the method body only ([emit.go:1548–1550](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go)). `writeJSON` and `readFailure` run outside it. A completion failure can replace a panic that the transactional method itself raised. It cannot replace the advice-write gap this commit is about.

## 3. The describe list

**Verdict.** A listed bean whose accessors were translated is kept, and the list is in the build identity. An enum is refused at build by name. An interface, a generic, or a bean property the pack marks unsupported is kept and then hits the question-1 fallback at run time: not refused at build, not 501. An accessor with no Go translation is refused at build by name. The four variant fact files are stale and nothing that builds the mapper reads them.

Kind: read, plus one measured test.

- The manifest field is `Describe` ([internal/build/manifest.go](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/manifest.go)). Identity hashes `describe %s\n` in manifest order, not sorted ([identity.go:55–57](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/identity.go)). Reordering the list changes the identity. The facts file is hashed too (lines 72–77), so the re-witnessed `facts/reference.json` is in the identity. The list is part of the identity.
- Stage 5 ([emitargs.go:416–425](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/emitargs.go)) stops if a listed name is absent from the first reference config's facts, and the error names `-describe`. The name is `jsonNorm`'d and appended to `bodyTypes`. `pruneDump` keeps it and what it reaches. Nothing in that hand-off drops a listed bean.
- Enum: every pruned type with `kind == "enum"` fails the build, `stage 5: JSON type %s is an enum: enum accessors are not generated yet` (emitargs.go:440–442). That is a refusal by name, for a listed enum and for an enum a listed type reaches.
- Interface or generic: a witness kind other than bean or enum is left in the embedded dump (the loop `continue`s). `witness.build`'s default arm sets `KindObject` and `Unwritable` to `witness kind %q` ([witness.go:880–882](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/witness/witness.go)). The build succeeds. The write then takes the `Unwritable` fallback and becomes `HttpMessageNotWritableException`. Silently wrong relative to "refused at build by name".
- A bean property with `Unsupported != ""` is omitted from `JSONBeans` (emitargs.go:452) but stays in the dump. `beanSer` then sets `Unwritable` for the whole type ([witness.go:1196–1197](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/witness/witness.go)). Same run-time Java exception. `NewMapper` does not fail on `Unwritable`.
- An accessor the translation does not have: `jagoAccessors` calls `e.fail("JSON type %s is not in the translation")` or `creator %s was not translated` ([emit.go:1843](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go), and the creator arm near line 1906). `Emit` returns that error. Refused at build by name.
- Only `facts/reference.json` and `facts/variants/reference.json` contain `ValidationMessageDto`. `management-port`, `open-in-view-true`, `security-off` and `virtual-threads` do not (search of `pilots/petclinic-rest/facts`). The build reads `facts/<config>.json`. The pilot has one reference config, `reference` ([pilots/petclinic-rest/jago.yaml](/Users/marcelo/work/github.com/marcelocantos/jago/pilots/petclinic-rest/jago.yaml)). `CheckWiring` unmarshals each variant file and does not read the JSON dump (no `.JSON` use in [wiringcheck.go](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/wiringcheck.go)). Nothing that builds the mapper disagrees with the four stale files. They would fail stage 5 if someone used one of them as `facts/reference.json`. The README copies `variants/reference.json`, which was re-witnessed. The script passes `-describe` for every config; the four files were not regenerated. That is a stale input, not a reader that now disagrees.
- `TestDescribedTypesAreWitnessed` checks that each listed name is in `facts/reference.json` and survives `pruneDump`. Measured: `GOWORK=off go test -count=1 -p 1 -run TestDescribedTypesAreWitnessed$ ./internal/build/` → `ok` in 0.464s. It does not generate accessors and it does not look at the four variants. G32 says so.

## 4. Removal of jsonany.go

**Verdict.** Nothing still calls it. The advice test's hand-written description matches the fields the writer reads from the witnessed type, after the Jackson 3 rename. The test does not load the witnessed dump. The new gap test does not use the description at all. It still tests the refusal. It does not test that the generated mapper was built from the recording.

Kind: read. Search of the worktree for `jsonany` hits only [docs/judgement-calls.md](/Users/marcelo/work/github.com/marcelocantos/jago/docs/judgement-calls.md) (the removal) and G32 (the removal). No Go file, no test, and the any-getter comments in `witness.go` do not name `jsonany.go`.

`loadJSONDump` calls `witness.Load`, which rewrites Jackson 3 names, and the embedded dump is that rewritten form. The generated application calls `Build` on it. The comparison below is what `beanSer` sees after that rewrite.

Recorded type, [facts/reference.json](/Users/marcelo/work/github.com/marcelocantos/jago/pilots/petclinic-rest/facts/reference.json) lines 49309–49521. Hand-written type, [rt/web/advice_http_test.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/advice_http_test.go) lines 35–38 and 176–184. Fields `beanSer` and `format` actually read:

| Field | Recorded, then renamed | The test | Effect on the write |
|---|---|---|---|
| Serializer | `UnrolledBeanSerializer` → `BeanSerializer` (`renamed3`, witness.go:398) | `BeanSerializer` already | Same. `beanSer` requires that exact name (witness.go:1172). |
| `ser.anyGetter` | false (line 49377) | omitted, so false | The any-getter flag is not set, so the property path is used. |
| `ser.shape` | `ANY` | `ANY` | Same. |
| `message` writer | `BeanPropertyWriter` | `BeanPropertyWriter` | Same. |
| `message` member | method `getMessage` | method `getMessage` | `Member.Key` is `method:getMessage`. The test registers that getter. |
| `message` serializer | `tools.jackson.databind.ser.jdk.StringSerializer` → `std.StringSerializer` | the fixture's `java.lang.String` serializer, taken after `Load` | `propertySerializer` accepts `std.StringSerializer` (witness.go:697). |
| `message` format | shape `ANY`, empty pattern and zone | omitted | `format` returns nil for both (witness.go:1072 and 1103). |
| `contentInclusion` | `USE_DEFAULTS` | omitted | `USE_DEFAULTS` is a no-op (witness.go:1253). nil is the same. |
| `nullSerializer` | true | omitted | The struct has no such field. Ignored on unmarshal. |
| `additionalProperties` writer | `AnyGetterWriter` | `AnyGetterWriter` | Same. Map type, so `prop.AnyGetter` is set (witness.go:1221). |
| Deserializer | `BeanDeserializer`, `deser.anySetter` true (line 49514) | no deserializer | Read only. `beanDeser` returns `Unreadable` `@JsonAnySetter` for the recording (witness.go:1328). The test's type is `Unreadable` because Jackson built no deserializer. `Write` never looks at `Unreadable`. The test never reads the bean. |

The gap test calls `adviceMapper(t, false)`, which does not insert the hand-written bean (advice_http_test.go:165–174). It tests an undescribed value of the advice's Go type. That is the failure the oracle saw. It does not notice if the witnessed type later becomes `Unwritable`.

## 5. GetRejectedValue and other nulls

**Verdict.** `GetRejectedValue` now returns Java null for a null String and for a typed nil. One other consumer in the same file still hands `"\xff"` out: the error-body map. No other member translated application code calls was found that does.

Kind: read, and the test in question 6 (measured).

| Member | What a null becomes | Verdict |
|---|---|---|
| `FieldError.GetRejectedValue`, [model.go:82–87](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/model.go) | `nullRejected` (lines 91–102) maps nil, `NullString` (`"\xff"`), and a nil pointer, slice, map or interface to a nil interface. | Does not leak. This is the member petclinic's advice calls (`getRejectedValue()Ljava/lang/Object;` in [packs/models/spring-web.yaml](/Users/marcelo/work/github.com/marcelocantos/jago/packs/models/spring-web.yaml) line 284). |
| `ResponseEntity.GetBody`, [model.go:53](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/model.go) | Returns `e.Body` unchanged. | No leak found. `EntityOf` and `Body` store the argument the caller passed. Nothing in `rt/web` stores `NullString` into `Body` and then returns it through `GetBody`. A caller that passed `NullString` as an Object body would get `"\xff"` back. |
| `ConstraintValidator.IsValid`, via `Custom` | `violations` ([validation.go:355–360](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/validation.go)) sets the value to nil when `null` is true, and `null` is true for `NullString` and a typed nil (lines 453–465), before `custom` runs. | Does not leak. |
| `MethodArgumentNotValidException` message, `newNotValid` (validation.go:111–117) | A null rejected value is the text `"null"` before `%v`. | Does not hand `"\xff"` to the caller. The message is a String. A non-null value is still formatted with Go `%v`, which is the residue J47 states. Not a null leak. |
| `GetDetail`, `GetTitle`, `GetField`, `GetDefaultMessage`, `GetCode`, `GetObjectName` | Return `string`. `NullString` in a String return is the encoding of Java null, not an Object that is non-null. | Not the leak this question asks about. `getDetail` is mapped as `Ljava/lang/String;` (spring-web.yaml line 246). |
| Request-body binder, [web.go.tmpl:437–438](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/support/web.go.tmpl) | A null body whose Java type is String is returned as `web.NullString`. | The String encoding. Correct. |
| `webjava.FieldErrors` | Puts the `*FieldError` on a list. The rejected value is read later through `GetRejectedValue`. | Does not itself return `"\xff"`. |
| `BindingResult.errorAttributes` (validation.go:197) | `jdk.Put(m, "rejectedValue", rejected(jdk, fe.RejectedValue))`. `rejected` does not call `nullRejected`. | **Leaks.** A null String is stored as `"\xff"`. This is not a member application code calls. It is the `rejectedValue` field of Boot's error JSON. Required change 4. |

## 6. Anything else, and the two tests

**Verdict.** Both tests pass on `e63bee4c` and fail when the lines they exist to guard are reverted. The rejected-value test fails for the reason it states. The gap test fails, but the client-visible failure is not the status-400 error page its comment describes.

Kind: measured. Commands and output: [parent-tests.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/parent-tests.txt).

- `TestRejectedValueOfANullPropertyIsNull` on the commit: `ok` (0.431s). With `GetRejectedValue` reduced to `return e.RejectedValue`: fail, `getRejectedValue() = "\xff"` for the null String and `(*int32)(nil)` for the nil box. The plain nil case still passed. That is the bug the test names.
- `TestAGapOfTheJSONPackIsRefusedByName` on the commit: `ok` (0.159s), all four Boot lines. With the `NotImplemented` branch of `writeJSON` removed, so a definition error is again `newConversion`: fail on 3.5, 4.0, 4.1 and 4.2. The failure is `Post …: EOF`, and the server log is `invalid WriteHeader code 0` in `Ctx.flush` (app.go:1024). `TestingNotValid` ([export_test.go:9–12](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/export_test.go)) leaves the status unset. `invoke` drops the Java conversion exception, resolution `SendError`s that 0, and `flush` panics. The comment at advice_http_test.go:119–120 says the client used to receive Boot's error page at status 400. This revert does not produce that page. The assertion that the branch is load-bearing is true. The comment's account of the old answer is not what this test shows.
- `TestDescribedTypesAreWitnessed`: `ok` (0.464s). It matches what G32 claims for it.
- [write.go:437](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) tells a registered non-bean "the mapper has no description of it". The probe registered the enum and still got that sentence. The 501 flag is right. The sentence is not.
- `newNotValid` still formats a non-null rejected value with `%v`. J47 says this. Confirmed by reading validation.go:117. Not a null leak, and not fixed.

## What this review did not do

The oracle replay was not re-run. No JVM, Docker, Gradle or Maven. The main working tree was not tested. `corpus/sealed/` and `docs/reviews/T6/` were not read.
