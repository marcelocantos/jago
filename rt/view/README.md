# rt/view: Thymeleaf pages

`view` renders Thymeleaf templates (standard dialect, HTML mode, with
Spring's message source) with the bytes the JVM's Thymeleaf writes.
The design is [docs/design/views.md](../../docs/design/views.md); this
file says what the package does today.

It implements a closed subset and refuses the rest. `Compile` reads
every template; a construct outside the subset refuses that template
with its name, line and the construct, and `Check(view)` gives the
refusals of a view and of every template its fragment expressions can
reach. `Render` writes nothing for a refused view.

## Supported

- Markup that Thymeleaf does not process, written as it stands: tags
  with their inner whitespace and quoting, text, comments, DOCTYPE.
- `th:replace` and `th:insert` with fragment expressions
  (`~{template :: name (args)}`, `~{:: name (args)}`, `~{::element}`),
  fragments passed as arguments, `th:fragment` with parameters,
  `th:block`.
- `th:text` (escaped), `th:if`, `th:unless`, `th:switch` and
  `th:case` (including `*`), `th:with`, `th:remove="all"`.
- `th:href`, `th:src`, `th:class`, `th:title`.
- Expressions: `${name}`, `#{key}`, `@{/path}`, string and integer
  literals, tokens, `+`, `==`, `!=`, `!`, `? :`, parentheses, and
  preprocessing (`__${...}__`).
- Messages: UTF-8 `.properties` bundles per locale, falling back to
  the base bundle, and through the JVM's default locale when a locale
  has no bundle (Boot's `fallback-to-system-locale`). An absent
  message is `??key_locale??`.
- Links: context-relative only; the request's `EncodeURL` is applied.

## Not implemented (each is a refusal, not a guess)

`th:each`, `th:object` and `*{...}`, `th:field`, `th:errors`,
`th:value`, `th:for`, `th:min`, `th:action`, `th:utext`, `th:attr`;
inlined `[[...]]`; property, index and method access in `${...}`;
the expression objects (`#fields`, `#temporals`, `#numbers`,
`#strings`); comparison and arithmetic other than `+`; message
parameters; link parameters and absolute links; a body written into a
minimized tag (`<td th:text="..." />`); unbalanced markup; other
values of `th:remove`. Refused at render time, not compile time: an
attribute set to an empty value, and replacing an attribute that was
not written in double quotes (what Thymeleaf writes then is not
recorded).

Outside this package, and supplied by the caller through
`RequestContext`: locale resolution, session id rewriting, and
Spring's resource URL versions.

## Evidence

Measured, against Spring PetClinic at corpus revision 1a87d298 (Boot
4.2.0, Thymeleaf 3.1.7) on Temurin 21; see
[testdata/petclinic/README.md](testdata/petclinic/README.md).

- `TestPetClinicPagesMatchTheJVM`: 47 recorded responses (the welcome
  page, the error page at 500 and at 404; ten locales, an unknown one
  and none; a new session and an established one) rendered and
  compared byte for byte. All equal. The test supplies the URL
  encoder (webjar versions and the session id from the recording's
  `Set-Cookie`); that behaviour belongs to the web pack and is not
  proven here.
- `TestSeededFaultsDiffer`: one space added in the layout, a message
  from another locale, a changed message and a markup character in a
  message each make the page differ from the JVM's.
- `TestSupportedViews`: of PetClinic's 12 templates, `welcome`,
  `error` and `fragments/layout` are supported; the other nine are
  refused with a line and a construct, and render nothing.

Known limits of the evidence: no recorded page carries a character
that needs escaping (the rule was measured on the live application,
`<b>&'"` in a form field, but that page is not a fixture yet); and
the attribute-whitespace rule rests on one tag in the layout.
