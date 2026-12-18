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
  `th:href`, `th:src`, `th:class`, `th:title`. They apply in
  Thymeleaf's precedence order, and a rewritten attribute keeps its
  "=" spacing and quotes.
- Expressions: `${name}`, `#{key}`, `@{path}`, string and integer
  literals, tokens, `+`, `==`, `!=`, `!`, `? :`, parentheses. Inside
  `${...}` they follow SpEL (no conversion between text and numbers;
  `!` and `? :` take booleans only), outside it Thymeleaf's own rules.
- Preprocessing (`__${...}__`) inside a link only, and only for values
  that are plain text.
- Character references in `th:` values, those ending in `;`.
- Messages: UTF-8 `.properties` bundles, looked up in the order of
  Java's `ResourceBundle` (scripts and the Chinese regions included)
  and through the JVM's default locale when a locale has no bundle. An
  absent message is `??key_locale??`.
- Links: context-relative and page-relative; the request's `EncodeURL`
  is applied.

## Not implemented (each is a refusal, not a guess)

`th:each`, `th:object` and `*{...}`, `th:field`, `th:errors`,
`th:value`, `th:for`, `th:min`, `th:action`, `th:utext`, `th:attr`,
`data-th-*`, and any `th:` name not written in lower case; inlined
`[[...]]` in text, comments and scripts; property, index and method
access in `${...}`; the expression objects (`#fields`, `#temporals`,
`#numbers`, `#strings`); comparison and arithmetic other than `+`; the
no-op token `_`; `null` or a boolean beside `+` outside `${...}`;
message parameters and quoted keys; link parameters and absolute
links; a body written into a minimized or void element; unbalanced
markup; a repeated attribute; recursive fragments; other values of
`th:remove`; Norwegian locales.

Outside this package, and supplied by the caller through
`RequestContext`: locale resolution, session id rewriting, and
Spring's resource URL versions.

## Evidence

Measured, against Spring PetClinic at corpus revision 1a87d298 (Boot
4.2.0, Thymeleaf 3.1.7) on Temurin 21; see
[testdata/petclinic/README.md](testdata/petclinic/README.md) and
[testdata/edge/README.md](testdata/edge/README.md).

- `TestPetClinicPagesMatchTheJVM`: 69 recorded responses, rendered and
  compared byte for byte, all equal: 23 of the welcome page (200), 23
  of the error page after an exception (500) and 23 for a missing page
  (404), each with no session and, per language (ten and an unknown
  one), a new and an established one. The test names every case. It
  supplies the URL encoder (webjar versions and the session id from
  the recording's `Set-Cookie`); that behaviour belongs to the web
  pack and is not proven here.
- `TestEdgeCasesMatchTheJVM`: templates written for the corners of the
  subset, recorded from the real Thymeleaf inside the same
  application: one page of escaping, expressions, attribute rewriting,
  switch, fragments and links, and seven pages of bundle lookup.
- `TestSeededFaultsDiffer`: a control and four seeded changes (a space
  added in the layout, a message from another locale, a changed
  message, a markup character in a message), each of which makes the
  page differ from the JVM's.
- `TestRefused` and `TestPreprocessedValueIsText`: what the subset
  does not model is refused by template and line, and renders nothing.
- `TestSupportedViews`: of PetClinic's 12 templates, `welcome`,
  `error` and `fragments/layout` are supported; the other nine are
  refused with a line and a construct.

Known limits of the evidence: the attribute-whitespace rule rests on a
few tags, and a preprocessed value is limited to letters, digits and
`/ . _ -`, which is narrower than what Thymeleaf would take.
