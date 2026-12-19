# Server-rendered pages: design (🎯T29.7)

Written on 19 December 2026 by the design worker for the Overseer. It
designs how PetClinic's Thymeleaf pages, forms, validation and session
state are served by Go with the same bytes as the JVM, and how the
four to five worker-days first estimated become about two elapsed days.
The first slice is built: [rt/view](../../rt/view/README.md).

Evidence is marked by kind: *measured* (run here against the PetClinic
jar at corpus revision 1a87d298, Boot 4.2.0, Thymeleaf 3.1.7, Temurin
21), *sourced*, *recalled* or *judgement*.

## 1. What the person using it sees

Someone opens PetClinic in a browser against the Go binary. They see
the same pages as on the JVM: styled, in their chosen language, forms
that keep what they typed and show the same error beside the same
field, a green "New Owner Created" banner after a save, and links that
work. The first thing they would notice if it were wrong is an
unstyled page, so the stylesheet, images and webjars are part of this
work and not an afterthought (section 4, slice 5).

## 2. Acceptance, as the oracle checks it

For every case in a `spring-petclinic` suite recorded from the JVM, a
`jago-oracle` replay against the Go binary finds no difference on:

- **HTTP**: status; the response body byte for byte (HTML is "anything
  else" in [oracle.md](oracle.md)'s comparison); `Content-Type`
  (`text/html;charset=UTF-8`), `Content-Language`, `Location` on
  redirects, `Cache-Control` and `Last-Modified` on static files.
- **SQL, transaction, state**: as for any operation (the JPA streams
  own these; this stream must not change them).
- **Session behaviour across steps**: a multi-step case (choose
  German, load a form, post it invalid, post it valid, follow the
  redirect, reload) gives the same pages at every step.

The suite must contain, at least: each of the 17 operations once
valid and once failing; each of the 10 bundled locales on one page
and an unknown locale; a first request that creates a session and the
request after it; each validation message on each form; a duplicate
pet name; a flash message shown once and gone on reload; the error
page as a browser asks for it (`Accept: text/html`) and as a script
does; a missing page; each static file the pages link to.

Seeded faults, each caught on the HTTP channel: one whitespace
character changed in rendered HTML; escaped and unescaped output
swapped; a message from the wrong locale; a flash message lost or
shown twice; a validation error on the wrong field; the session id
left off (or left on) a link; a webjar link without its version; a
static file with the wrong `Cache-Control`.

What the oracle cannot decide is listed, not counted: Thymeleaf
outside PetClinic's subset (refused at build time, by name).

## 3. What the JVM actually does (measured)

These came from recording the real application and shaped the design.

1. **A page's bytes depend on session state.** `GET /?lang=de`
   creates a session (the locale is stored in it), and Tomcat then
   writes `;jsessionid=<id>` into every link on that first response:
   11 URLs on the welcome page. The next request, carrying the cookie,
   has none. So "byte-identical HTML" needs the session id as a
   correlated value, in HTML bodies and in `Location`.
2. **Webjar links gain a version.** The template says
   `/webjars/bootstrap/dist/js/bootstrap.bundle.min.js`; the page says
   `/webjars/bootstrap/5.3.9/dist/js/...`. Spring's
   `ResourceUrlEncodingFilter` does this through the response's
   `encodeURL`, before Tomcat adds the session id.
3. **The error page depends on `Accept`.** `GET /oups` answers JSON to
   a client that does not ask for HTML and the `error` template to a
   browser. Status 500 either way; the exception message is not shown
   (`server.error.include-message` is `never`).
4. **`Accept-Language` is ignored.** `SessionLocaleResolver` has a
   default locale, so only `?lang=` changes the language.
5. **An unknown language falls back through the machine's locale.**
   `?lang=xx` has no bundle; Boot's default
   `fallback-to-system-locale` then tries the JVM's default locale
   before the base bundle. The answer depends on the host.
6. **Markup Thymeleaf does not touch comes out as written**, including
   the whitespace inside tags, a bare `style` attribute, comments, and
   a `<body>` nested inside a `<div>` (the layout inserts the page's
   whole `body` element).
7. **A removed attribute takes the whitespace after it; the last
   attribute takes the whitespace before it.** One tag in the layout
   (`th:src` followed by a line break and `alt`) decides between the
   two readings.
8. **Minimized tags with a body become a tag pair and keep their
   space**: `<td th:text="..." />` is written `<td >Madison</td>`.
   An unmatched `</a>` is written as it stands.
9. **Text and attribute values escape five characters**: `<b>&'"`
   typed into a form comes back as `&lt;b&gt;&amp;&#39;&quot;`.
10. **Validation messages are Hibernate Validator's**: "must not be
    blank", localised from that library's own bundles.
11. **Static files** answer with `Cache-Control: max-age=43200` (the
    app's 12 h setting), `Last-Modified` from the jar entry and
    `Accept-Ranges: bytes`.

Facts 1, 2 and 5 are the kind a renderer written from the Thymeleaf
manual would get wrong and a unit test would not notice.

## 4. Design

### 4.1 Rendering is a pure function, proven apart from the application

`render(template set, messages, view name, model, locale, URL
encoder) → bytes`. Nothing else enters. So it can be held to the JVM
without a database, a session or generated code:

- `rt/view` compiles the templates in the jar and renders them.
- A **view recorder** inside the real application (an extension of
  `jago witness`, which already runs inside real Spring for the MVC
  and validation dumps) writes, for each request of a list: the view
  name, the model as a typed tree (bean properties, with the Java
  type of each leaf), the binding results, the locale, whether the
  session was new, and the body the JVM sent.
- The Go test renders each recorded model and compares bytes.

This is what removes the dependency on the JPA streams: every
template can be proven against real data today, while JPA reads and
writes are still being built. It is also the fast loop: the rendering
tests of slice 1 run 47 pages in 0.3 s (measured), against tens of
seconds for one replay that boots a JVM.

### 4.2 An interpreter over a closed subset, checked at build time

`rt/view.Compile` reads every template once and refuses, by template,
line and construct, anything outside the subset. `Check(view)` gives
the refusals of a view and of every template its fragments reach.
`jago build` calls the same `Compile` on the jar's resources: an
operation whose view is refused does not close, and is a question
like any other blocker. The binary runs the same code at startup.

Templates are interpreted, not turned into Go source. One code path
serves the build check and the binary, the templates stay data (they
are packaged resources and a decision point only by their content
hash), and preprocessing (`__${...}__`) builds expressions at render
time in any case. Rendering speed is not a concern at PetClinic's
size; if it becomes one, compiled closures replace the tree walk
without changing the contract.

Expressions inside `${...}` are SpEL over the model. In the binary
the model holds translated Java objects, so property access
(`owner.lastName`, `pet['new']`) goes through generated accessor
tables, the same kind of descriptor the JSON pack already has for
Jackson. A property the tables do not hold is a build refusal.

### 4.3 The parser is held to Thymeleaf's own

A hand-written HTML reader is where silent byte differences come from
(fact 8). So the witness also dumps Thymeleaf's parsed event stream
for every template, and `jago build` requires the Go parser's events
to equal it, template by template. A difference refuses the template.
This closes the class "our parser read the markup differently" for
every application, not only for PetClinic's twelve files.

### 4.4 Forms: binding and validation are a second pure function

`bind(handler, request parameters, path variables, session
attributes) → (objects, BindingResult)`. The same recorder writes the
JVM's `BindingResult` (field, rejected value, codes in order, resolved
message) for each request, and the Go binder is compared with it
field by field. It covers what PetClinic uses and refuses the rest:

- `@ModelAttribute` methods run before the handler, in Spring's order;
  the handler's own model attributes are bound from the request;
- `@InitBinder`: disallowed fields (`id`), an added validator
  (`PetValidator`), a `Formatter` bean (`PetTypeFormatter`);
- conversion failures become `typeMismatch` errors with Spring's code
  list (`typeMismatch.pet.birthDate`, `typeMismatch.birthDate`,
  `typeMismatch.java.time.LocalDate`, `typeMismatch`), resolved
  through the application's messages;
- Bean Validation, with messages read from the Hibernate Validator
  bundles that are in the application's own jar (all its locales,
  nothing ported by hand); `rt/web` today has an English table only;
- `BindingResult.rejectValue` from translated code.

### 4.5 Session, flash, locale and links live in the web pack

- An in-memory session store keyed by `JSESSIONID`, with Tomcat's
  cookie (already modelled in `rt/web/session.go`). Boot does not
  persist sessions across restarts by default, so neither does Go.
- `SessionLocaleResolver` and `LocaleChangeInterceptor`, from the
  witness's record of the beans and their settings.
- Flash attributes: stored at the redirect, delivered to the next
  request for the target path, then removed.
- `redirect:` views with URI template variables.
- `encodeURL`: resource versions first, then `;jsessionid=` while the
  session id has not come back in a cookie. Applied to links in pages
  and to `Location`.
- The default locale for the bundle fallback (fact 5) is the witness's
  record of the JVM's default locale and a fixed key of the region:
  the binary states it in `REGION.md` and does not read the host's.

**Session operations move together.** A session lives in one process.
If one session-using operation stayed on Java while another ran on
Go, the user's language and flash messages would split in two. The
build therefore treats an application's session-using operations as
one unit: all convert, or all stay on Java. This is a rule in the
plan stage, reported as a blocker naming the operation that holds the
others back.

### 4.6 Static files

`rt/web` refuses an application with static content today
(`CheckStaticResources`). It gains the resource handler: the
configured locations and `/webjars/**` with the version-less lookup,
`Cache-Control` from `spring.web.resources.cache.*`, `Last-Modified`
from the jar entry, conditional requests. Each linked file is a suite
case.

### 4.7 What the oracle needs (raised with the oracle maker, not edited here)

- A session id inside an HTML body or a `Location` header is a
  generated identifier: masked as noise and compared by identity of
  position with the `Set-Cookie` that issued it. Today noise is
  derived for JSON field paths; an HTML body compares byte for byte.
- A stand must pin the JVM's default locale (`-Duser.language`,
  `-Duser.country`) so recordings do not depend on the machine.

Until the first is available, cases that create a session on a page
with links cannot pass replay; cases with an established session can.

## 5. Slices

Slices 1 and 2 are done. Slices 2 to 5 depend only on slice 1 and on nothing
in the JPA streams, own separate files, and can run as four workers at
once. Slice 6 joins them to generated code.

| # | Slice | Shows | Size (judgement) |
|---|---|---|---|
| 1 | Render core: layout, fragments with parameters, messages, links, switch, escaping | Welcome and error pages equal the JVM's in every locale and session state | built |
| 2 | View recorder; the other 7 views' constructs (`th:each`, `th:object`, `th:field`, `th:errors`, `#fields`, `#temporals`, `#numbers`, `#strings`, `[[...]]`, minimized tags, property access); the parser check of 4.3 | All 12 templates equal the JVM's on recorded models | built |
| 3 | Form binding and validation (4.4) | Every recorded `BindingResult` equal, every form error page equal | 1 day |
| 4 | Session, flash, locale, `encodeURL`, redirects (4.5) | A recorded multi-step session equal at each step | 1 day |
| 5 | Static files and webjars (4.6) | Every linked file equal with its cache headers | half a day |
| 6 | Generator: view-returning handlers, `ModelAndView`, the error view by `Accept`, the session rule; the `spring-petclinic` suite and stand | `GET /` and `GET /oups` pass replay; the other 15 as the JPA streams land | half a day, then follows JPA |

Elapsed: about two days with four workers on slices 2 to 5, against
four to five days in sequence. What made it smaller: rendering and
binding are proven as pure functions against recordings (no waiting
on JPA, sub-second loops); templates are interpreted, so there is no
template-to-Go generator to build; validation messages and webjar
versions are read from the jar, not ported.

**Slice 2** (measured): 108 JVM pages of all 9 views, in three
locales, rendered byte-identical from recorded models, and all 12
templates read as Thymeleaf's parser reads them. Not done: `jago
build` does not run the parser check, because it has no view stage
until slice 6.

**The smallest first slice** was the two pages that need no model
object: `GET /` and the error page. It is built, as the rendering
function only. Evidence (measured): 69 JVM responses (23 each of the
welcome page, `/oups` and a missing page: no session, and a new and an
established one for 10 locales and an unknown one) rendered
byte-identical by `TestPetClinicPagesMatchTheJVM`; four seeded changes
each make the page differ; the other nine templates are refused with construct and
line, and render nothing (as of slice 1). It is not yet an oracle replay of a
generated binary: PetClinic cannot start on Go until the JPA wiring
does, and the URL encoder is supplied by the test from the recording
(slice 4 builds it). `rt/view`'s escaping rule is measured on the
live application (fact 9) but not yet in a committed fixture.

## 6. Open questions for the owner

None blocks the next slices. Two choices were made that the owner may
want to change:

1. **Run slices 2 to 5 now, in parallel, ahead of the JPA streams?**
   Recommended: yes. They no longer depend on JPA, and they are where
   the elapsed time is.
2. **A subset with refusal, not a general Thymeleaf.** The target
   already says so. The subset grows only when an application needs a
   construct and a recording proves it. Recommended: keep.
