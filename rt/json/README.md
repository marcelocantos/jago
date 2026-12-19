# rt/json: Jackson as Spring's JSON converter uses it

`rt/json` writes and reads JSON the way the application's own Jackson
`ObjectMapper` does behind Spring's HTTP message converter: the same
output text, the same input coercions, and the failures Spring turns
into `HttpMessageNotReadableException` with Jackson's message. It does
not interpret Jackson's annotations, including JAXB annotations: a
mapper with no JAXB annotation module, which is what
spring-petclinic-rest records, writes the JavaBean names, and a module
that is registered has already put its names in the witness dump. The
closure enforces the limit (`packs/models/jaxb-json.yaml`): only a bare
`@XmlElement` closes, and an explicit element, another JAXB annotation
or a Jackson JAXB module on the class path is a blocker by name
(`internal/closure/jaxb_test.go`). The **witness** asks the
application's mapper, in a real JVM, for the serializer and
deserializer it built for each type and records their properties; this
package executes those descriptors.

## What each line claims

| Line | Spring Boot | Jackson | Claimed for |
|---|---|---|---|
| 3.5 | 3.5.16 | 2.21.4 | the `ObjectMapper` configurations of every profile below |
| 4.0 | 4.0.2 | 3.0.4 | the same profiles; the text of 3,410 failures is worded as Jackson 2 words them (see "Jackson 3") |
| 4.1 | 4.1.2 | 3.1.7 | the same profiles and the Jackson 3.1 ones (`jp31`, `tail31`), with Spring Boot's default mapper (petclinic's) |
| 4.2 | 4.2.0 | 3.1.8 | the same as 4.1; the two lines' fixtures are identical but for the version fields |

A mapper that sets any of the ten Jackson 3.1 settings to a non-default
value is **refused by name** at `witness.Build`: `APPLY_JSON_INCLUDE_FOR_CONTAINERS`,
`IGNORE_ABSTRACT_TYPES_FOR_DEDUCTION`, `USE_NULL_FOR_EMPTY_UNWRAPPED`,
`USE_NULL_FOR_MISSING_REFERENCE_VALUES`, `INFER_RECORD_GETTERS_FROM_COMPONENTS_ONLY`,
`WRAPPERS_DEFAULT_TO_NULL`, `TRUNCATE_TO_MSECS_ON_READ`,
`TRUNCATE_TO_MSECS_ON_WRITE`, `WRITE_UTC_AS_OFFSET` and
`maxStringLength` (default 100,000,000). Each was recorded on and off
from real Spring (the `jp-*` 3.1 profiles, `testdata/cases/jp31.txt`)
and the effect of none is approximated. A creator property repeated
after the object was built is refused by name (`ErrCreatorFallback`) on
Jackson 3.1 as it is on Jackson 2.

## Evidence

**Measured.** The oracle is real Jackson behind Spring's converter: the
recorder ([rt/web/testdata/recorder](../web/testdata/recorder)) reads
each input as a type through the application's converter and, when that
succeeds, writes the value back. [testdata/fixtures](testdata/fixtures)
holds the outcome; no fixture is written or edited by hand.
`TestFixtures` builds the descriptors from the witness dump recorded
alongside and replays every case.

| Line | Mapper | Profiles | Cases | Types refused by name | Compared |
|---|---|---|---|---|---|
| `boot-3.5` | Jackson 2.21.4 | default, jackson-a, -b, -c, -zone, `jp-*` (one `spring.jackson.*` property each), `graphs`, `gen` to `gen6`, `classes`, `classes2`, `found-by-generator`, `tail31` | 37,093 | 392 cases | everything |
| `boot-4.0` | Jackson 3.0.4 | the same profiles | 35,261 | 5,933 cases | everything except the text of 3,410 failures ("Jackson 3", below) |
| `boot-4.1` | Jackson 3.1.7 | the same, and `jp-*` for the Jackson 3.1 settings | 50,210 | 8,247 cases | everything except the text of 6,481 failures |
| `boot-4.2` | Jackson 3.1.8 | the same as 4.1 | 50,210 | 8,247 cases | everything except the text of 6,481 failures |

What Jackson 3.1 changed from 3.0 and this package reproduces: a
floating-point string that does not look like a number is refused by a
primitive `double` too (`1.5f`, `0x1p3`, ` NaN `, ` Infinity`), `+INF`
is read again, a negative fractional timestamp is read as Jackson 2 reads
it, an out-of-range timestamp or epoch day fails as "Failed to deserialize
T from timestamp value N" (or "decimal value D"), and a repeated creator
property is the error above. Boot 4.1 and 4.2 default mappers (what
spring-petclinic-rest uses, Boot 4.2.0 with Jackson 3.1.8) are accepted
and replay with no unexplained difference.

Per case the test compares: whether Jackson reads the input; when it
does, the text written back, byte for byte; when it does not, which
Spring exception that is, Jackson's exception class, Spring's message
(`JSON parse error: …`) and Jackson's own message with its location and
reference chain.

By case list (Boot 3.5, all four profiles together): scalars 896,
numbers 696, temporals 1,228, containers 768, beans 412, enums 344,
formats 64, malformed 288, unsupported 8. The profiles vary the mapper:
`jackson-a` (non-null inclusion, snake case, fail on unknown
properties, indentation), `jackson-b` (dates and durations as
timestamps, plain `BigDecimal`, `BigDecimal` for floats, fail on null
for primitives, a time zone), `jackson-c` (a date format, another
zone, non-empty inclusion, enums by `toString`, single values as
arrays, case-insensitive properties, sorted map entries).

The cases beyond the hand-written lists:

- `graphs` (`testdata/cases/graphs.txt`): self-reference, two beans that
  refer to each other, a map or list that holds itself, a chain deeper
  than the limit, written under each profile; each line compares the
  exception class and the full message, reference chain included (see
  "Writing a graph that refers to itself");
- `jp-*` (`testdata/cases/property-effects.txt`): for every
  `spring.jackson.*` property rt/web honours, a profile that sets it alone,
  and inputs whose answer it changes; rt/web's
  `TestHonouredPropertiesHaveEffect` fails if the answers equal
  `jp-base`'s;
- `gen`, `gen2` (`testdata/cases/gen.txt`, `gen2.txt`): the generator
  (next section).

## Differential generator

[internal/gen](internal/gen/main.go) writes inputs by mutating the
corpus, type by type: a recorded input of the type is parsed into an
ordered JSON tree (member order and duplicates kept) and mutated by
splicing members between documents of the same type, replacing a value by
one of another kind, renaming, duplicating and dropping members,
nesting and unwrapping, or the text is damaged. The type and the mapper
profile are the corpus case's. Every case is recorded on both lines and compared like any other.

| List | Seed | Cases | Profile |
|---|---|---|---|
| `gen.txt` | 20261211 | 8,007 | `gen` |
| `gen2.txt` | 42 | 5,033 | `gen2` |
| `gen3.txt` | 777 | 5,033 | `gen3` |
| `gen4.txt` | 31337 | 5,034 | `gen4` |
| `found-by-generator.txt` | by hand, around gen3's findings | 65 | `gen3` |

`gen2`, `gen3` and `gen4` were drawn after the repairs the earlier lists
drove, and `gen2` and `gen3` each found more; `gen4`, the last, found
nothing. Boot 3.5: **0 unexplained differences** in all five (317 cases over
the whole run, 177 of them in these lists, are of types refused by name).
Boot 4.0: 0 unexplained; the refused-by-name cases of these lists are
mostly types that contain an enum-keyed map, and 2,078 differ in
wording only (counted, "Jackson 3").

What the generator found, now fixed (each is in a case list): the BOM no
longer shifts the column of an error; a byte that is not UTF-8 inside a
member name is refused by name (`ErrInvalidMemberName`: Jackson counts the
location of what follows differently); the exception path names a
property as the input spelled it (an alias), not by its canonical name; a
`LocalDateTime` array validates the date before the time; the text of a
missing-creator-instantiator error uses Java's `trim` and the integer's
text; a `byte[]` element's message names the array type; base64 gives its
padding hint only after a backslash; Jackson 3 raises a definition error
for a creator property repeated after the bean exists; an equal map in the
test shim; `gen3` found two more: a date text with a signed year (Jackson
2.21's `StdDateFormat` takes `[+-]?\d{4,}` as a year: `-2024-01-01T10:00:00.000Z`
reads, `-0000-01-01` is "seems to fit", a year past six digits is refused,
`json.ErrExtendedYear`), and a raw timestamp of `-0`, which Jackson prints
as `0`.

`TestBootDefaults` holds the default-feature tables to the recordings.
The tests use stand-in JDK value types ([jsontest](jsontest/jdk.go));
the binding to rt/java's types is
[rt/web/webjava](../web/webjava/jdk.go), checked by `TestJDKBinding`
for carrying each kind of value, not held to the fixtures.

```bash
GOWORK=off go vet ./rt/json/... && GOWORK=off go test ./rt/json/...
```

Re-recording is rt/web's `web-record` job
([rt/web/README.md](../web/README.md), "Re-recording"): the cases are
[testdata/cases](testdata/cases) (`= <type>`, then one input per line;
`>> "…"` for a Go-quoted input, sent as bytes so that invalid UTF-8
survives).

### Jackson 3

Boot 4 uses Jackson 3. What differs in behaviour is implemented and
compared: the properties of a bean ordered by name and creator
properties first (through the witness), a constructor's parameter names
found without annotations, `FAIL_ON_TRAILING_TOKENS` and
`FAIL_ON_NULL_FOR_PRIMITIVES` on by default, empty beans written as
`{}`, a nesting limit of 500, supplementary characters written as
UTF-8 rather than escaped, `java.util.Date` with `Z` for a zero offset,
`"+INF"` refused, a negative fractional timestamp read Jackson 3's way,
error locations as byte offsets.

Declared gaps on Jackson 3 (what holds, and what does not):

- **Wording.** Jackson 3 reworded many failure messages (token names in
  backticks, formats spelled out, different exception classes for
  wrapped parser errors). **What holds** for every input, on any seed
  (`TestFixtures` checks each case, not a list of ids): whether Jackson 3
  reads or rejects the input, the class of the Spring exception it
  becomes (`HttpMessageNotReadableException`,
  `HttpMessageConversionException`, or a Java exception that escapes
  unwrapped), and therefore the status and the shape of the error
  response: the same five members of Boot's error body. **What does not
  hold**: the text of Spring's message and of Jackson's own message, and
  the class of the cause: Jackson 3 raises a `StreamReadException` where
  this package says `JsonMappingException` for some parser errors (the
  third review found four of thirteen). A failure reaches a client as
  "400 Bad Request" and, with `include-message`, as text that may differ.
  The number of cases whose text differs is logged per profile, not
  listed (3,387 recorded on the 3.0.4 line over all the profiles of the
  committed lists; the old id list and its ratchet were removed, since
  "wording only" was a claim a fresh seed can break).
- **Enum-keyed maps.** Jackson 3 reads `Map<SomeEnum, V>` as an
  `EnumMap`; such types are refused (453 cases are of types that
  contain one). Of the generated cases, 1,407 and 885.

## What is implemented

Strings (Jackson's escaping), booleans, every primitive and box with
Jackson's coercions from strings, numbers and floats; `BigDecimal`,
`BigInteger`; `java.time` (`LocalDate`, `LocalTime`, `LocalDateTime`,
`Instant`, `OffsetDateTime`, `ZonedDateTime`, `Duration`) as text and
as timestamps, `java.util.Date` with `StdDateFormat` or a
`SimpleDateFormat` pattern, `UUID`, `byte[]` as base64, `char[]`;
enums by name, `toString`, `@JsonValue`, a `String` factory, as map
keys; arrays, collections, maps, `Optional`, `Object` (untyped);
beans: fields, getters and setters, creators with properties, generic
beans, inheritance, `@JsonProperty`, aliases, ignored and read-only
properties, inclusion rules, `@JsonFormat` on dates and numbers,
`@JsonAnyGetter` (writing), naming strategies and ordering (all through
the witness); indentation; the reader's limits. The parser is a port of
Jackson's UTF-8 parser: the same tokens, the same errors at the same
positions.

A `java.time` text is resolved as JDK 21's `Parsed.resolve` does it under
STRICT and SMART: every field is range-checked and cross-checked
(`resolve_table_test.go`). Two gaps remain. A `VV` zone followed by
characters a zone id may hold is not parsed (`VV-MM`), and a region zone's
offset in a year before 1 is taken from 2000 rather than the zone's local
mean time.

## Beans are constructed by the translated constructor

Jackson builds a bean by calling its constructor (its default
constructor, or a creator with properties: a constructor, a record's
canonical constructor, a factory), so the field initialisers and the code
of the constructor run before any property is set, and what a read
leaves in a property the input does not name is what they put there.
Reading `{}` into a class whose fields are initialised (`alpha = "a"`,
`tags = new ArrayList<>(...)`) and writing it back writes those values.

The witness records that a default constructor exists and nothing of
what it does, so a bean is built **only through a constructor function
the generator supplies at registration**: `witness.BeanAccessors.New`
for a default constructor (the translated constructor, field
initialisers included) and `Creators` for a creator with properties. A
bean type registered without one is unreadable, by name (`no accessor
for the default constructor` or `for creator …`, naming the class, and
any type that contains it is unreadable too); it can still be written.
The test helper makes the same rule: `jsontest.Bean(construct, extra)`
takes the constructor and invents none (a nil one is no constructor);
`jsontest.Construct` is the constructor of a class that assigns nothing
but defaults. Recorded cases (`testdata/cases/construct.txt`, both Boot
lines, `default` and `jackson-a`): initialisers (including a property
the input sets to `null`), a constructor and setters that compute other
fields, a record whose compact constructor normalises and throws, a bean
holding beans with initialisers. `TestBeansAreConstructedByTheTranslatedConstructor`
shows the refusal.

## The scalar input classes, and what escapes Jackson

`go run ./internal/gen -classes` draws the replacement of a scalar leaf as
often from [classes.go](internal/gen/classes.go) as from the generic pool:
JSON strings holding the digits of every script (the BMP ones: Java reads a
String by UTF-16 unit), whitespace of every Unicode kind, signs, radix
prefixes and overflow, boolean and enum spellings in other cases and
scripts, UUIDs, dates, and numerals Java reads and Go does not (`-0`,
`1E400`, `.5`, `NaN`). `classes.txt` (seed 20261214, 6,023 cases, profile
`classes`) is recorded on both lines and replayed. It found: a digit
outside the Basic Multilingual Plane is not a digit (`javaDigit`), and a
`DateTimeException` read as the root value (an `Instant` of `1e39`) is not
wrapped by Jackson at all: Spring does not turn it into a 400, it
propagates (`json.Error.Raw`; rt/web answers it as the Java exception,
a 500 unless something handles it).

## Writing a graph that refers to itself

Jackson fails the write; this package does the same and never recurses
without bound. A property that holds the bean it belongs to is an
`InvalidDefinitionException` (`FAIL_ON_SELF_REFERENCES`): Spring answers
500 with `Type definition error: [simple type, class …]` (the type of the
property). A longer cycle, a map that holds itself, or a finite graph
deeper than `StreamWriteConstraints.getMaxNestingDepth()` (1000 on
Jackson 2, 500 on Jackson 3, the same number as the read limit) fails at
that depth with `Document nesting depth (n) exceeds the maximum allowed
(m, from `StreamWriteConstraints.getMaxNestingDepth()`)`, which Spring
reports as `Could not write JSON: …`. What the generator had written when
it failed, with every open object closed, is `WriteError.Partial`: when
that is more than Tomcat's 8192-byte buffer the response is already
committed, so rt/web sends a 200 with that text (and, for a definition
error, Boot's error body appended and the connection dropped); otherwise
Boot's error response. Recorded in rt/web's `rvjson` profile on both
lines, with the boundary (the size of the partial output) pinned to the
byte.

The text of the failure is Jackson's, line by line, including the
reference chain it appends: `WriteError` carries the exception class,
the message, the `Partial` text and `Path`, the chain of
`Class["property"]` and `Class[index]` references from the outermost
value inward (`JacksonMessage()` is the text with `(through reference
chain: A["b"]->B["c"])`; a depth error lists the whole chain, which is
what Jackson prints). On Jackson 3 a definition error's message gains
`\n at [No location information]`. The `graphs` profile compares each
case's text with Jackson's on both lines.

## What fails loudly

A mapper setting this package does not implement is an error from
`witness.Build` or `json.NewMapper`, naming it: the application cannot
be served by this pack as configured. A type it does not implement is
built with `Unreadable` or `Unwritable` set, naming the reason, and only
the operations that read or write it are affected (they stay on Java).

Refused types and members: polymorphic type information
(`@JsonTypeInfo`), `@JsonUnwrapped`, `@JsonAnySetter`, `@JsonFilter`,
`@JsonIdentityInfo`, managed references, injection, views when one is
selected, custom serializer and deserializer classes, a class-level
`@JsonFormat` shape, delegating and scalar creators, external type ids,
`@JsonSetter(nulls)`, a `@JsonFormat` with a locale, features or
leniency, collection and map classes the JDK binding does not build,
map keys other than strings, numbers, enums and the `java.time` types
recorded, a type Jackson itself builds no serializer or deserializer
for, a JDK value type the runtime binding lacks (`ZonedDateTime` with
rt/java).

Refused settings: anything in the feature tables that is not at the
recorded default and not implemented, for example
`WRITE_DATES_WITH_ZONE_ID`, `FAIL_ON_IGNORED_PROPERTIES`,
`USE_BIG_INTEGER_FOR_INTS`, `READ_UNKNOWN_ENUM_VALUES_AS_NULL`,
non-default stream read constraints, a date format class other than
`StdDateFormat` and `SimpleDateFormat`. On Jackson 2,
`FAIL_ON_TRAILING_TOKENS` and a disabled `FAIL_ON_EMPTY_BEANS` are
refused too: they are recorded for Jackson 3 only.

A byte that is not valid UTF-8 inside a member name is refused
(`json.ErrInvalidMemberName`; found by the generator), and so is a creator
property that comes again after the bean is built on Jackson 2
(`json.ErrCreatorFallback`): Jackson 2 stores it through a field it
infers for the property (a private final field, but not a record's) and the
witness dump does not record whether one exists; Jackson 3 never has one
and raises the definition error `No fallback setter/field defined for
creator property`, which is implemented.

Input in UTF-16 or UTF-32 is refused (`json.ErrEncoding`): Jackson
detects them; this package reads UTF-8.

Not modelled: the innermost cause of a failure beyond the two forms the
web fixtures exercise (`Error.MostSpecific`: the `java.time` exception
behind a failed date, and the parser's exception behind a wrapped
mapping exception).

## For the generator

```go
dump, err := witness.Load("witness-json.json")             // or the dump embedded in the build
built, err := witness.Build(dump, webjava.JDK(), accessors) // descriptors and the mapper configuration
mapper, err := json.NewMapper(built.Config)
t := built.Type("java.util.List<com.acme.OwnerDto>")        // by canonical type name
out, err := mapper.Write(t, value)
v, err := mapper.Read(t, body)                              // *json.Error carries Jackson's class, message, location and path
```

`accessors` is the Go side of the application's classes: one closure
per member the dump names.

```go
&witness.Accessors{
    Beans: map[string]*witness.BeanAccessors{
        "com.acme.OwnerDto": {
            GoType: reflect.TypeOf((*OwnerDto)(nil)),
            New:    func() any { return newOwnerDto() },        // the translated default constructor, initialisers and all; required to read the type
            Getters: map[string]func(any) any{
                "method:getFirstName": func(o any) any { return o.(*OwnerDto).getFirstName() },
                "field:id":            func(o any) any { return o.(*OwnerDto).id },
            },
            Setters: map[string]func(any, any){
                "method:setFirstName": func(o, v any) { o.(*OwnerDto).setFirstName(str(v)) }, // str: nil to java.NullString
            },
            Creators: map[string]func([]any) any{                // a creator with properties
                "constructor:(java.lang.String,int)": func(a []any) any { return newPoint(…) },
            },
        },
    },
    Enums:  map[string]*witness.EnumAccessors{"com.acme.Color": {GoType: …, Constants: map[string]any{"RED": ColorRED}}},
    Arrays: map[string]*json.ArrayOps{"[Lcom.acme.Address;": json.SliceOps[*Address]()},
}
```

`New` (and the creators) are not optional for a type that is read: a
bean type without one is refused on read by name (above). A member's key is `Member.Key()` of the dump's member: `method:<name>`,
`field:<name>`, `constructor:(<raw parameter types>)`,
`static:<name>(<types>)`. `Build` reports a member it needs and does
not find (`no accessor …`), so the generator emits exactly the closures
the dump refers to.

Values cross in the encoding's form
([docs/design/encoding.md](../../docs/design/encoding.md)): a `String`
is a Go string (null is `java.NullString`), a box is a pointer, an
`Object` is an `any` in which null is nil. JDK value types, collections
and maps are made and read through the `json.JDK` binding;
`webjava.JDK()` is the one for rt/java.

## For the witness

One dump (format 1) for the canonical type names the application's
converted operations read and write as bodies; the recorder's
`Describe.java` is the reference implementation, in two forms
([jackson2](../web/testdata/recorder/src/jackson2/java/recorder/rec/Describe.java),
[jackson3](../web/testdata/recorder/src/jackson3/java/recorder/rec/Describe.java)).
It must use the application's own mapper (the one Spring's JSON
converter holds), after startup.

- `jackson`: the version. `mapper`: every feature of
  `SerializationFeature`, `DeserializationFeature`, `MapperFeature`
  and the stream features (on Jackson 3 also `DateTimeFeature` under
  `dateTime` and `EnumFeature` under `enumFeatures`), the time zone and
  whether it was set, the locale, the date format's class and pattern,
  the default inclusion, the naming strategy's class, the registered
  modules, the stream read constraints.
- `types`, by canonical name, transitively over every type reached:
  `java`, `raw`, `kind` (scalar, enum, array, collection, map,
  reference, bean), the serializer's and deserializer's class names
  (through `findTypedValueSerializer` and `findRootValueDeserializer`,
  so that module type modifiers apply), whether type information is
  attached, element and key types, the implementation class of a
  collection or map, key serializer and deserializer, content
  inclusion.
- Enums: the constants with what each is written as (as a value and as
  a key), the texts the deserializer accepts and which constant each
  means (found by asking the mapper), the factory if any.
- Beans, writing: the property writers in order, each with its name,
  type, member, suppression (nulls, a value, empty), serializer class,
  format, inclusion, and what would make it unsupported (unwrapping,
  views, type information); any-getter, filter, object id.
- Beans, reading: the creator (default, properties with their
  parameters, delegating, none) and its member, the settable properties
  with member, aliases, format, null handling, the ignored and included
  names, any-setter, unwrapping, external type ids, case
  insensitivity.

Class names in the dump are Jackson's own; a Jackson 3 dump is mapped
to Jackson 2's names when loaded, and a class without a counterpart
makes its type refused.

## Layout

| Path | What |
|---|---|
| `*.go` | the pack: parser, reader, writer, values, `java.time` formats |
| `witness/` | the dump format, `Build`, the default-feature tables |
| `jsontest/` | stand-in JDK value types for the tests; `jsontest/recorder` is the recorder's data classes in Go |
| `testdata/cases/` | the committed inputs |
| `testdata/fixtures/boot-<line>/<profile>/` | what real Jackson did, and the dump |
| `internal/gen` | the differential generator of inputs (`-classes`: scalar input classes) |
