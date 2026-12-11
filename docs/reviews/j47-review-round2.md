# J47 recheck of cac76648

Reviewer: Grok 4.7 (a different session from the first review, 3478d508). Author of the patch: Claude Mythos 5.2. Code under review: cac766486706b88b8e0d3ca0a121fb4c4a04a595. Parent: 3478d508. Master tip at review time, 3d14ae8a, changes only the addendum, roles, and the sixth replay record; the Go under review is cac76648. Work was done in a detached checkout at `/Volumes/Storage/worktrees/jago-j47-recheck`. Probes live under [docs/reviews/j47-round2](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2).

**Verdict: ACCEPT.** The four required changes are closed. The two new tests fail on the parent for the reason they state. A `packRefusal` still cannot be turned into another answer before `App.filtered`. Residue is listed after the seven answers. This review did not re-run the oracle or cv jobs 2171, 2172 and 2174; those claims in the addendum stay the author's.

## 1. Required change 1 — closed

An error from `rt/json` that is neither a `*WriteError` nor a `*json.Error` reaches the client as HTTP 501, header `X-Jago-Not-Converted`, body `jago: ` plus the pack's text. A catch-all advice does not answer it. The three definition errors that are Jackson's stay `HttpMessageConversionException` and the advice answers 200.

The classify probe is the first review's [classify-main.go.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47/classify-main.go.txt), rerun unmodified (`describe` still prints the parent's web column). No message-text edit was required: the probe prints `err.Error()` and does not match on it. Command, from the scratch checkout: `GOWORK=off go run /tmp/j47-round2/classify/main.go`. Output: [classify-out.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/classify-out.txt).

Current web fate is [writeJSON](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go) lines 314–348 and [readFailure](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/bind.go) lines 832–851. The probe column is current for a `*WriteError` or `*json.Error` (the `NotImplemented` and `ClassDefinition` arms were already there). It is stale for every other error: the parent panicked `newNotWritable` or returned `newConversion`; cac76648 panics or returns `packRefusal`. The HTTP column below is the measurement of that arm. Command: `GOWORK=off go run /tmp/j47-round2/http/main.go`. Output: [http-out.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/http-out.txt). The advice matches every throwable and writes `advice <type> <value>`.

| Case | Shape | Probe column | HTTP now |
|---|---|---|---|
| write enum value 99 | `*WriteError` NotImplemented | 501 | 501 `W.enum()`, body names Color |
| write self-reference | `*WriteError` ClassDefinition, flag false | conversion | 200, advice `*web.HttpMessageConversionException`, "Type definition error: [simple type, class Node]" |
| write default kind | `*WriteError` NotImplemented | 501 | same `writeJSON` arm as the enum row (read, respond.go:315–318) |
| write undescribed object | `*WriteError` NotImplemented | 501 | same arm |
| write enum where a bean is declared | `*WriteError` NotImplemented | 501 | same arm |
| write float map key | `*WriteError` NotImplemented | 501 | same arm |
| write pattern `ppp` | `*WriteError` NotImplemented | 501 | 501 `W.pattern()` |
| write `Unwritable` | `*witness.Unsupported` | stale: NotWritable | 501 `W.unwritable()`, "serializer com.example.Custom" |
| read default kind | `*json.Error` NotImplemented | 501 | same `readFailure` arm as the pattern read (read, bind.go:841–843) |
| read array from a string | `*json.Error` ClassDefinition, flag false | conversion | 200, advice `HttpMessageConversionException`, `java.lang.String[]` |
| read pattern `ppp` | `*json.Error` NotImplemented | 501 | 501 `R.pattern()` |
| read float map key | `*json.Error` NotImplemented | 501 | 501 `R.floatkey()` |
| read `Unreadable` | `*witness.Unsupported` | stale: conversion | 501 `R.unreadable()`, `@JsonAnySetter` |
| read `ErrEncoding` | `*errors.errorString` | stale: conversion | 501 `R.encoding()` |
| read `ErrInvalidMemberName` | `*errors.errorString` | stale: conversion | 501 `R.member()`. Direct `Read` of bytes `7b22ff223a317d` is the same error |
| read `ErrCreatorFallback` (Jackson 2) | `*errors.errorString` | stale: conversion | 501 `R.creator2()` |
| read creator repeat (Jackson 3) | `*json.Error` ClassDefinition, flag false | conversion | 200, advice `HttpMessageConversionException`, class Money |
| read `ErrExtendedYear` | `*errors.errorString` | stale: conversion | 501 `R.year()` |

None of the rows that are now 501 is a Jackson exception. Each text starts with `json: not implemented`. The three rows that stay an exception are the ones whose text is Jackson's: self-reference (`[simple type, class Node]`, and [graphs.json](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/testdata/fixtures/boot-4.0/graphs/graphs.json) records `InvalidDefinitionException` "Direct self-reference leading to cycle"), the array instantiator ("Cannot construct instance of `java.lang.String[]`"), and the Jackson 3 creator repeat ("No fallback setter/field defined for creator property 'currency'"). Refusing the others is the answer required change 1 asked for.

Fixture replay (`GOWORK=off go run /tmp/j47-round2/fixtures/main.go`, summary [fixtures-summary.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/fixtures-summary.txt)) printed zero `NotImplemented` rows. `boot-4.0/graphs` printed only its header, which fits a self-reference that stays a `*WriteError` with the flag clear. The non-typed rows are named in the residue.

## 2. Required change 2 — closed

The four sites are marked. `git diff 3478d508 cac76648 -- rt/json/temporal.go rt/json/write.go` adds `NotImplemented: true` at exactly four returns:

- [temporal.go:403](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go) write of a pattern `compilePattern` rejects
- [temporal.go:610](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/temporal.go) read of the same
- [write.go:278](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) enum value that is not a constant the mapper knows
- [write.go:758](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) enum map key of the same kind

Measured on the HTTP probe: enum value 99, write pattern `ppp`, and read pattern `ppp` are 501 and the body is the new text ("not implemented: value 99 is not a constant the mapper knows of Color", "pattern letter 'p'"). The enum map key is the same flag in the diff; the fixture replay never reached it (no `NotImplemented` row at all).

No other `ClassDefinition` site gained the flag. The bean-value split at [write.go:436](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) and [write.go:439](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) was already `NotImplemented: true` on the parent (one return covered both `dt == nil` and a non-bean); the commit splits the message and leaves the flag set. The fixture replay's zero `NotImplemented` rows mean no recorded case newly takes that flag. The sites a fixture shows Jackson throwing stay unmarked and stay exceptions: self-reference at [write.go:515](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go), array missing instantiator at [read.go:150](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go), Jackson 3 creator repeat at [read.go:1050](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/read.go). HTTP fates are in the table above.

## 3. Required change 3 — closed

`renderError` panics `packRefusal{"Boot's error body: " + err.Error()}` at [respond.go:691](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go). Three call sites. Each one, measured, answers 501 with that prefix. `httptest` returned the response; a panic that escaped `ServeHTTP` would have been a 500 from `net/http`. Command: `GOWORK=off go run /tmp/j47-round2/render/main.go`. Output: [render-out.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/render-out.txt).

- [app.go:936](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go), the error dispatch, inside `filtered`. A `@NotNull` stand-in whose rejected value is a plain `struct` makes `Mapper.Write` of the error map return a `*WriteError` (`NotImplemented`, "a value of Go type main.plain"). With no advice, `POST /holders` is 501, header `Holder.create()`, body `jago: Boot's error body: json: not implemented: a value of Go type main.plain ...`. A catch-all advice on this route answers the validation exception itself (200, "the advice answered") before `renderError` runs; that is the exception path, and it is why the measurement above has no advice.
- [app.go:1128](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go), a direct `GET /error`, inside `doDispatch`. `ObjectType.Unwritable` was set to a probe error so `Write(ObjectType, ...)` fails before any value is written. Status 501, header `a message converter this pack does not model` (no route), body `jago: Boot's error body: probe: the error body mapper refuses java.lang.Object`. The catch-all advice was installed and did not run.
- [respond.go:335](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go), the partial `ClassDefinition` path inside `writeJSON`. A self-reference after a 9000-character field returns a `*WriteError` with `NotImplemented=false`, class `InvalidDefinitionException`, `partialLen=9010` (above `tomcatOutputBuffer` 8192). `renderError` then fails because `ObjectType` is unwritable. `GET /wide` is 501, header `Node.write()`, and the body is the same `Boot's error body` text. The advice was installed and did not run. `refusePack` replaces the response, so the partial body is not what the client sees; the required answer is the 501.

`refusePack` at [wrapped.go:232](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/wrapped.go) sets status 501, the header, the body, and clears `res.error`. The error-dispatch check at app.go:936 therefore keeps the body.

## 4. Required change 4 — closed

`renderError` writes JSON `null` for a validation failure whose rejected value is a null String, and the same for a nil box.

Command is the render probe above. `spring.web.error.include-binding-errors=always`, Boot 4.0, `Accept: application/json`, `POST /holders` with `{}`, a holder bean, and a `@NotNull` property whose getter returns the held null.

- Null String (`web.NullString`): status 400, `"rejectedValue":null`, codes include `NotNull.java.lang.String`.
- Nil `*int32`: status 400, `"rejectedValue":null`, codes include `NotNull.java.lang.Integer`.

The mapper already treated the sentinel as null, so this JSON was null before cac76648 as well. `jdk.NullString == web.NullString` is true (both `"\xff"`, [webjava/jdk.go:64](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/webjava/jdk.go)). `Mapper.Write` of one `LinkedHashMap` wrote `{"sentinel":null,"niliface":null,"nilbox":null,"text":"x"}`. `Write` of the sentinel as `KindString` is the two bytes `null`; `Write` of `"x"` is `"x"`. That happens in [write.go:217](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/write.go) (`m.null` before the kind switch) and [mapper.go:227](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/mapper.go). `git diff 3478d508 cac76648 --stat` does not list `mapper.go`, and the `write.go` hunks are the three `NotImplemented` edits, not the null check.

What cac76648 changes is the Go value `rejected` stores. On the parent, `rejected` returns the argument unchanged ([validation.go](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/validation.go) at 3478d508), so a null String stayed `"\xff"`. Now [validation.go:169](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/validation.go) returns nil via `nullRejected` first. The new assertion fails on the parent with `rejectedValue = "\xff"` (question 6). The JSON text of either Go value is null.

## 5. The start-time describe check — closed, with the limits below

A described type `rt/json` cannot write stops the generated program's start by name. [emit.go:1809](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go) emits, only when `len(JSONDescribed) > 0`, a loop that returns `fmt.Errorf("the manifest's describe list names %s, which rt/json cannot write: %w", name, t.Unwritable)`. [emit.go:648](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go) turns that error into `jagoRefuse("%v", err)`, and [emit.go:532](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go) prints `jago: refusing to start: `. The describe probe checks those source strings are present and runs the same loop. Command: `GOWORK=off go run /tmp/j47-round2/describe/main.go`. Output: [describe-out.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/describe-out.txt). `witness.Build` used the Boot 4.0 default dump's mapper.

| Shape | `Unwritable` | Start |
|---|---|---|
| kind `interface`, `com.example.Api` | `witness kind "interface"` | stops, and the `jagoRefuse` text names `com.example.Api` |
| kind `generic`, `com.example.Box<java.lang.String>` | `witness kind "generic"` | stops, and the text names that type |
| bean `com.example.Odd` with property `bad` `Unsupported` set, `BeanSerializer`, accessors present | `property bad: a property this pack does not write` | stops, and the text names `com.example.Odd` and the property |
| `java.util.List<java.lang.String>` copied from the real dump, with `java.lang.String` | nil (kind collection) | does not stop |
| unknown scalar `com.example.Money` | `type com.example.Money` | stops (extra shape, same predicate) |

Empty list: the probe's copy of the emitter returns `""`, so `strings.Replace` of the `return mapper, built.Type, nil` line is a no-op and nothing is emitted. The source contains `described := ""` and the `len > 0` guard (the probe prints `SOURCE MISSING` when a needle is absent; it printed none).

Deterministic: [emitargs.go:431](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/emitargs.go) calls `sort.Strings(a.JSONDescribed)` after the append. The emit loop quotes names in slice order and does not sort again. The probe printed `{"z.Z", "a.A", "m.M"}` before the sort and `{"a.A", "m.M", "z.Z"}` after.

[Describe.java:220](/Users/marcelo/work/github.com/marcelocantos/jago/internal/witness/jackson3/jago/witness/Describe.java) records kind `enum`, `array`, `collection`, `map`, `reference`, `bean`, or `scalar`. It does not record `interface` or `generic`. A parameterized type the pack writes (`List<String>`) therefore does not stop, which matches the predicate (cannot write). A dump that did carry kind `interface` or `generic` would stop, because [witness.go:880](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/witness/witness.go) sets `Unwritable` for an unknown kind. A name the dump does not contain is refused earlier, at build, by [emitargs.go:421](/Users/marcelo/work/github.com/marcelocantos/jago/internal/build/emitargs.go) (`stage 5: the manifest's describe list names %s, which the witness facts ... do not describe`).

## 6. The two new tests — they fail on the parent for the reason they state

`GOWORK=off go test -count=1 -p 1 -run 'TestATypeThePackRefusesIsRefusedByName|TestRejectedValueOfANullPropertyIsNull' ./rt/web/` on the scratch checkout at 3d14ae8: `ok` in 0.369s.

Then `git checkout 3478d508 -- rt/web/respond.go rt/web/bind.go rt/web/validation.go`, leaving the tests at the child. The same command fails. Record: [tests-parent.txt](/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/j47-round2/tests-parent.txt). The three files were restored with `git checkout HEAD --` and `git status` on them was empty.

- `TestRejectedValueOfANullPropertyIsNull`: `rejected_test.go:26: the error body's rejectedValue = "\xff", want nil`. That is the parent's `rejected` returning the sentinel.
- `TestATypeThePackRefusesIsRefusedByName`, lines `3.5`, `4.0`, `4.1`, `4.2`, write and read: status 200, header empty, body `the advice answered`. That is the parent's `writeJSON` else (`newNotWritable`) and `readFailure` else (`newConversion`) letting the catch-all advice answer. The failure text is the one the test prints when the status is not 501.

## 7. A refusal still cannot be turned into another answer — holds

cac76648 does not add a recover. `git diff 3478d508 cac76648 -- internal/gen/emit.go` touches `EmitArgs.JSONDescribed` and the `json()` emission only. `app.go` is not in the commit.

`filtered` at [app.go:958](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) is still the sink: a `packRefusal` calls `refusePack` and is not returned as a throwable. `doDispatch` at [app.go:1055](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) and `invoke` at [app.go:1316](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) re-panic when `describe` says the value is not Java. `describe` at [app.go:426](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/app.go) still recognises only `*ErrorResponseException`, `Exception`, and `cfg.Java.Throwable`. `Entity`'s defer at [respond.go:75](/Users/marcelo/work/github.com/marcelocantos/jago/rt/web/respond.go) re-panics. The handler template's recover at [web.go.tmpl:234](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/support/web.go.tmpl) runs while the handler is being built; the function it returns (line 259) calls `write(c, v)` with no recover. `tx.Run` at [emit.go:1552](/Users/marcelo/work/github.com/marcelocantos/jago/internal/gen/emit.go) still wraps only the method body.

Measured: every 501 in the HTTP probe and in question 3's `/error` and `/wide` requests was produced with a catch-all advice installed, and the body is the refusal, not `the advice answered`. `TestATypeThePackRefusesIsRefusedByName` passes on the child for the same reason.

## Residue

These are not required changes.

- Fixture rows where Jackson throws and the pack returns a gap marker. The pack text is `json: not implemented ...`, and the harness at [fixture_test.go:191](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/fixture_test.go) already counts `Unsupported$`, `EnumMapDeserializer`, `ErrEncoding`, `ErrInvalidMemberName`, `ErrCreatorFallback` and `ErrExtendedYear` as named refusals. `unsupported.txt:12` (`Unsupported$Abstract`) is `fixtureOK=false`, Spring `HttpMessageConversionException` / `InvalidDefinitionException`, while the pack says `no accessors for class recorder.json.Unsupported$Abstract` (both `Unwritable` and `Unreadable`). `containers.json` and `enums.json` fail the whole bean because `byColor` or `byLevel` uses `EnumMapDeserializer`, including rows whose fixture cause is `MismatchedInputException`, `InvalidFormatException`, `ValueInstantiationException`, `InvalidDefinitionException`, `InputCoercionException`, `UnexpectedEndOfInputException` or `StreamReadException`. The pack never produces those cause texts. `malformed.txt:114` is the other way round: Jackson reads the input (`fixtureOK=true`) and the pack returns `ErrEncoding`. 501 here is the gap policy required change 1 asked for.
- The error-body JSON of a null String was already `null`, because `Mapper.null` treats the sentinel and a nil box as Java null. cac76648 changes the Go value `rejected` stores. Question 4 measures both.
- The emitted `if t == nil` branch is unreachable. [witness.go:317](/Users/marcelo/work/github.com/marcelocantos/jago/rt/json/witness/witness.go) `Built.Type` panics `witness: the dump does not describe ` + name. The probe recovered that panic for `com.example.Missing`. A missing name is also refused at build time by emitargs.go:421, so the generated program does not meet it.
- The start check reads `Unwritable` only. A type that is unreadable and writable does not stop start. The `Odd` bean in the probe is unreadable because its deserializer is `AbstractDeserializer`, and it stops because the unsupported property sets `Unwritable`. `List<String>` shows an implemented generic does not stop.
- On the partial-body path (respond.go:335), a later failure inside `renderError` becomes a clean 501 and `refusePack` drops the partial. That is the 501 required change 3 asked for.
- `GetRejectedValue` for a null was already fixed before cac76648. The new assertion is `rejected(nil, NullString)`.

## Claims in the addendum

The addendum says the four required changes, the start-time refusal, and the "what holds" note are fixed in cac76648, with tests for items 1 and 4. Those claims hold, on the measurements above. The suite claims (`web-test` cv job 2171, `gen-test` cv job 2172, the security replay, sixth replay cv job 2174 FAIL 0 of 17) were not re-run here.
