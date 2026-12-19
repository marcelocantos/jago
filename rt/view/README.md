# rt/view: Thymeleaf pages

`view` renders Thymeleaf templates (standard dialect, HTML mode, with
Spring's message source) with the bytes the JVM's Thymeleaf writes.
The design is [docs/design/views.md](../../docs/design/views.md); this
file says what the package does today.

It implements a closed subset and refuses the rest. The rule is that
whatever is not modelled exactly is refused when the templates are
compiled: `Compile` reads every template once, parses every
expression, resolves every fragment reference and refuses recursion.
Nothing is parsed at render time. A refusal carries the template, line
and construct; `Check(view)` gives the refusals of a view and of every
template its fragment expressions can reach, and `Render` writes
nothing for a refused view. What only the model's values can decide
(a type an operator does not take, a preprocessed value that is not
plain text) fails the rendering, again writing nothing.

## Supported

- Markup that Thymeleaf does not process, written as it stands: tags
  with their inner whitespace and quoting, text, comments, DOCTYPE.
- `th:replace` and `th:insert` with fragment expressions
  (`~{template :: name (args)}`, `~{:: name (args)}`, `~{::element}`),
  fragments passed as arguments (inserted through a parameter of an
  enclosing `th:fragment`), `th:fragment` with parameters,
  `th:block`.
- `th:text` (escaped), `th:if`, `th:unless`, `th:switch` and
  `th:case` (including `*`), `th:with`, `th:remove="all"`,
  `th:href`, `th:src`, `th:action`, `th:value`, `th:class`,
  `th:title`, `th:for`, `th:min`. They apply in Thymeleaf's
  precedence order, and a rewritten attribute keeps its "=" spacing
  and quotes. A minimized element given a body is written as a pair of
  tags.
- `th:each` over a list or null, with one variable, repeating the
  whitespace before the element where Thymeleaf does.
- Forms: `th:object="${name}"`, `*{...}`, `th:field` on a text, date or
  hidden `<input>` and on a single `<select>` with its options, and
  `th:errors`, as thymeleaf-spring6 and Spring's `BindStatus` do them:
  Spring's own HTML escaping for a field's value (`Zo&euml;`), a
  `@DateTimeFormat` pattern of yyyy, MM, dd and separators, the
  rejected value of a field in error, and messages resolved from the
  error codes.
- Expressions: `${...}`, `#{key}`, `@{path}`, string and integer
  literals, tokens, `+`, `==`, `!=`, `!`, `? :`, parentheses. Inside
  `${...}` they follow SpEL (no conversion between text and numbers;
  `!` and `? :` take booleans only), with property access (`a.b`,
  `a?.b`, `a['b']`), `-` and the order comparisons on integers, and
  `#fields.hasErrors`, `#fields.hasAnyErrors`, `#fields.allErrors`,
  `#temporals.format`, `#numbers.sequence` (ascending) and
  `#strings.listJoin`. Outside it they follow Thymeleaf's own rules.
- `[[...]]` in text, escaped.
- Preprocessing (`__${...}__`) inside a link, for values that are
  plain text, and as the field name of a `*{...}`.
- Character references in `th:` values, those ending in `;`.
- Messages: UTF-8 `.properties` bundles, looked up in the order of
  Java's `ResourceBundle` (scripts and the Chinese regions included)
  and through the JVM's default locale when a locale has no bundle. An
  absent message is `??key_locale??`.
- Links: context-relative and page-relative; the request's `EncodeURL`
  is applied.

## The model

nil, `string`, `bool`, integers, `LocalDate`, `[]any` (any Java
collection) and `Object` (any other Java object: properties and
`toString`; `DateProperties` and `Printed` add a `@DateTimeFormat`
pattern and a `Formatter`'s text). A form's errors sit under
`BindingResultPrefix + name`, as a `*BindingResult` or any `Errors`.

## Not implemented (each is a refusal, not a guess)

`th:utext`, `th:attr`, `data-th-*`, other `th:` attributes, and any
`th:` name not written in lower case; `th:each` with a status variable
(declared or `...Stat`), on a fragment's own element or with
`th:insert`; `th:field` on a checkbox, radio, password, number, range
or other input type, on a textarea or a multiple select, beside
`th:value`, or for an object held in a template variable; `[(...)]`,
and inlining in comments and scripts; index and method access;
other expression objects; `*`, `/`, `%`; comparisons and `-` outside
`${...}`; the no-op token `_`; `null` or a boolean beside `+` outside
`${...}`; message parameters and quoted keys; link parameters and
absolute links; a body written into a void element, or a fragment into
a minimized one; unbalanced markup; a repeated attribute; recursive
fragments; other values of `th:remove`; dates without a pattern;
`MessageFormat` syntax in a message with arguments; Norwegian locales.

Outside this package, and supplied by the caller through
`RequestContext`: locale resolution, session id rewriting, and
Spring's resource URL versions.

## The parser check

`CheckEvents(name, events)` compares this package's reading of a
template with the events of Thymeleaf's own parser; a template read
differently is refused from then on. All 12 of PetClinic's agree.
`jago build` does not call it yet: the build has no view stage.

## Evidence

Measured, against Spring PetClinic at corpus revision 1a87d298 (Boot
4.2.0, Thymeleaf 3.1.7) on Temurin 21; see
[testdata/petclinic/README.md](testdata/petclinic/README.md) and
[testdata/edge/README.md](testdata/edge/README.md).

- `TestRecordedViewsMatchTheJVM`: 108 pages of all 9 views rendered
  from the models the JVM gave them (36 requests, in en, de and fa),
  byte for byte, all equal: paged lists, owners with pets and visits,
  and each form empty, filled and with errors. The test pins the count
  per view.
- `TestPetClinicPagesMatchTheJVM`: 69 recorded responses of the
  welcome and error pages, per language (ten and an unknown one), with
  a new and an established session, and with none. The test names
  every case. In both tests the test supplies the URL encoder (webjar
  versions and the session id from the recording's `Set-Cookie`); that
  behaviour belongs to the web pack and is not proven here.
- `TestEdgeCasesMatchTheJVM`: templates written for the corners of the
  subset, recorded from the real Thymeleaf inside the same
  application: escaping, expressions, attribute rewriting, switch,
  fragments, links, bundle lookup, loops and their whitespace, form
  fields and inlining.
- `TestParseMatchesThymeleaf`: the parser check, above.
- `TestSeededFaultsDiffer`: a control and four seeded changes, each of
  which makes the page differ from the JVM's.
- `TestSeededFaultsCaught`: the 24 source faults of this slice, each
  applied to a copy of the package; the suite fails for every one.
- `TestRefused`, `TestRefusedAtRender` and
  `TestPreprocessedValueIsText`: what the subset does not model is
  refused by template and line, and nothing is written.

Known limits of the evidence: two rules have no JVM recording and rest
on Spring's code (a field in error shows the rejected value;
`th:field` for a template variable is refused); the
attribute-whitespace rule rests on a few tags; and a preprocessed
value is limited to letters, digits and `/ . _ -`, which is narrower
than what Thymeleaf would take.
