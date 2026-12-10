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

## J4. A write failure carries Jackson's reference chain

**Choice.** `WriteError` records the exception class, Jackson's original
message, the partial text and the path (`Path []Ref`), prepended by each
bean property, list index and map entry the failure passes through
(`through`), and `JacksonMessage()` appends `(through reference chain:
...)` as Jackson's `JsonMappingException.getMessage` does. **Why.** The
second review: the first repair kept class and root message only, and
Spring puts the whole text into the response (`Could not write JSON: …`,
and the 500 body of a definition error). **Measured:** `graphs` on both
lines, cycles of every shape, 1000 on Jackson 2 and 500 on Jackson 3
with the full chain.

## J5. What the witness cannot tell, the pack refuses

**Choice.** Two inputs are refused by name rather than answered:
a byte that is not UTF-8 inside a member name (`ErrInvalidMemberName`) and,
on Jackson 2, a creator property repeated after the bean is built
(`ErrCreatorFallback`). **Why.** The generator found both. In the first,
Jackson counts the location of what follows from the symbol table, not the
bytes; in the second the answer depends on a field the witness does not
record (a private final field is a mutator, a record's is not), and the
recorded Jackson 2 answers differ between a class and a record.
**Alternative.** Record the fallback mutator in the witness (it needs the
dump of every profile re-recorded), which would let the pack answer. Jackson
3 has no fallback and the error is implemented.


## J6. The wording of Jackson 3 is a stated limit, checked by what holds

**Choice.** The ratchet of case ids is removed. What the test enforces on every
case, whatever the seed: Jackson 3 reads or rejects it, the Spring exception
(or the Java exception that escapes), the shape of the response. The text of
messages and the class of the cause may differ, and their number is counted.
**Why.** The third review's fresh seeds put 62 new ids outside the list: "wording
only" was open-ended, and four of thirteen sampled had a different cause class.

## J7. Jackson 3.1 is claimed with its defaults; a non-default value of its new settings is refused

**Choice.** Boot 4.1 and 4.2 (Jackson 3.1.7 and 3.1.8) replay with their
own default tables. Of the settings Jackson 3.1 added, the nine features and
`maxStringLength` are each recorded on and off (`jp31`); none is approximated,
and any non-default value is refused by name. **Measured:** 50,210 cases per
line, 4.1 and 4.2 fixtures identical. **Cost.** A mapper that turns one of
them on is refused until its effect is modelled.
