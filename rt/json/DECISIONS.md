# rt/json: judgement calls

Each entry: the question, the choice, why, and what reversing it costs.
Evidence is marked measured, sourced or judgement. rt/web's
[DECISIONS.md](../web/DECISIONS.md) holds the web pack's.

## J1. A bean is readable only through a supplied constructor

**Question.** Where do a bean's field initialisers come from?
**Choice (the architect's ruling).** From the translated constructor the
generator supplies at registration; a type registered without one is
refused by name on read, and the test helper (`jsontest.Bean`) invents
none. **Alternatives.** Have the witness record the initial values
(impossible: a constructor's code is arbitrary); build from a Go zero
value with every String null (what the helper did: it wrote nulls where
Java writes `"a"`). **Why.** Measured: Jackson 2 and 3 write `{"zeta":"z",
"alpha":"a",…}` for `{}` read into a class with initialisers, and
`slug`, `log` and `size` computed by a constructor and setters for
`Computed`; the first review found the zero-value construction writing
nulls. **Reversal.** None wanted; a generator that cannot supply the
constructor leaves the operation on Java.

## J2. A write that fails keeps what was written

**Question.** What does Spring answer when serialization fails half way?
**Choice.** `WriteError.Partial` is the generator's output at the
failure with the open scopes closed; rt/web decides from its size
whether Tomcat had committed the response. **Why.** Measured on both
lines (rt/web `rvjson` profile): below 8192 bytes Boot's error response,
above it a 200 with the closed partial text. **Residue.** With indented
output the closing text assumes at least one entry in each open object.

## J3. Direct self-reference is a definition error, a longer cycle a depth error

**Choice.** Only a bean property holding the bean itself is
`InvalidDefinitionException` (as `BeanPropertyWriter._handleSelfReference`
does); a map or collection holding itself, or two beans that refer to
each other, recurse until the nesting limit. **Why.** Measured: the
recordings show both, with the messages. **Reversal.** None.
