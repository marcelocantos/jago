# rt/form: Spring MVC form binding and validation

`form` turns a form request into a bound model object and Spring's
`BindingResult`, as a function of the object as loaded, the request and
the locale (design: [docs/design/views.md](../../docs/design/views.md)
4.4). It implements what Spring PetClinic's forms use and refuses the
rest with a `*NotImplementedError` that names it.

## Use

`New` reads the application's message bundles and the Hibernate
Validator bundles of its jar. `Env.Bind(binder, target, input, locale)`
binds and validates one model attribute; a handler with two (`Owner`
and `@Valid Pet`) calls it twice. The handler's own checks are
`Result.RejectValue`. The template reads `HasFieldErrors`, `Messages`,
`AllMessages`, `FieldValue` (what an input shows) and `ActualValue`
(what a select compares its options with: after a failed conversion the
two differ). `SuppressedFields` is `getSuppressedFields`, sorted; `Rejected`
is what rt/view asks of a result.

What the caller supplies, as translated code and generated tables:
classes and accessors, the `@InitBinder` settings, the application's
`Validator` and `Formatter`, and the request's parameters, path
variables and headers. **Header names must be as the client spelled
them**: Spring binds headers by that spelling, and Go's `net/http`
canonicalises them. Header values are the bytes received; the binder
reads them as ISO-8859-1, as Tomcat does (`City: Zürich` sent as UTF-8
binds `ZÃ¼rich`).

## Behaviour that is Spring's, not obvious

- Request headers bind: `City: x` sets `city`, `Birth-Date: x` sets
  `birthDate`, `city: x` sets `city`; `first-name: x` sets nothing.
- `_city` without `city` sets null; `!city` is a default; `city[]` binds
  `city`. A field that is not allowed is dropped silently.
- Field names are compared in Spring 7.1's canonical form (`PropertyPath`,
  ported in `propertypath.go`): `address['city']` and `address[city]` are
  one field, in a request and in the allowed-fields list, and are recorded
  as suppressed under the canonical spelling. A name that is no property
  path (`city.`, `a[`) is dropped and not recorded. The `!`, `_` and `[]`
  rewrites ask the list about the name as sent, as Spring does.
- Spring also binds spellings that are not the property's own, and these
  are refused rather than modelled: a property path the allowed fields
  permit (`address.city`, and `!`, `_` and `[]` around it, and the path
  left when one of those is removed, as `address[][]` leaves `address[]`),
  and a name
  that differs from a property only in the first letter's case
  (`FirstName`, `_FirstName`). Both are screened before any marker is
  removed. A path the allowed fields do not permit is suppressed.
- Parameters bind in name order. A repeated String field joins with
  commas; a repeated date or pet type takes the first.
- The path variables and headers are only used where no parameter has
  the name.

## Order of Bean Validation errors

The JVM lists them in no fixed order (measured: 28 orders in 40
identical posts of a blank owner). Here they are by property name, then
constraint. A page with two such errors on one field (a blank
telephone) therefore differs from some JVM responses byte for byte, as
the JVM's own responses differ from each other: the oracle has to
compare those as a set.

## Not implemented (each a refusal)

A parameter or path variable that is not valid UTF-8 (for a parameter the
JVM answers 400: the web pack's to do); multipart; constraints other than `@NotBlank`, `@Size` and `@Pattern`,
constraints on a converted field, cascades and custom constraints;
conversion to any type but `String`, `LocalDate` as `yyyy-MM-dd` and a
`Formatter`; nested properties, a first letter in the other case, and
allowed-field patterns; an
application's own `ValidationMessages.properties`; `MessageFormat`
syntax in a bundle message for an error with arguments; expressions and
escapes in a constraint message; Hibernate Validator other than 9.1
(`@NotBlank` changed between 8 and 9). Not expressible in the API:
`setDisallowedFields`, constructor binding.

A `@Pattern` expression is evaluated only within the subset that matches
as Java's does, listed in [rt/web/javaregexp.go](../web/javaregexp.go);
`\p{...}`, `\b`, flags, look-around, class intersection and the rest are
refused. rt/web's own validation (request bodies and parameters) does not
refuse them: it compiles them as Go reads them.

Known and not handled: Java's matcher recurses, so a repeated group such
as `(a|b)*` can overflow its stack on a value of several thousand
characters, where this one answers.

## Evidence

Measured against PetClinic's jar; see
[testdata/petclinic/README.md](testdata/petclinic/README.md).
`TestPetClinicFormsMatchTheJVM` replays 252 recorded requests and
compares:

- the errors (field, rejected value, code, codes, default and resolved
  message) on entry to the handler and after it, and the bound objects on
  entry;
- the suppressed field names, in 250 requests (the other 2 run no handler
  or record no result);
- on each compared page, every `<input>`: 574 labelled ones, 109 hidden
  `id`s, and 42 hidden `petId`s, which the template takes from the model
  (`${pet.id}`), so they say nothing about this package; and each error
  text and selected option. Pages of a GET whose Pet the request does not
  bind are not compared (3 inputs).

All match. The controllers, `PetValidator` and `PetTypeFormatter` are
hand-written in the test as the translator would emit them, so
translation of those is not proven here.

What the recording never sends is in `strict_test.go`, with expectations
from Spring 7.1's `WebDataBinder`, JDK 21 and Hibernate Validator 9.1.6
(`hibernate_table_test.go`). `make form-mutate` runs each named test on
the tree as it is, then seeds faults in the source one at a time: a fault
is caught only when its named test fails. A timeout, a failed build or
any other failure stops the gate.
