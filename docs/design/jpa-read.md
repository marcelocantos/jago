# Spring Data JPA reads (🎯T22)

The unit is an operation under a reference configuration. A successful
read owns the HTTP response, all SQL in order with its binds, the
transaction boundaries and the effect on subsequent requests. One missing
piece leaves that operation on the JVM. The first experiment is the
JSON GET /vets in spring-projects/spring-petclinic at corpus revision
1a87d298. The HTML list uses a different overload. Owner search returns
a view. Neither exercises the second milestone, a real derived query with
a lazy relation in a separate service.

## From the built service to a method

1. Boot the actual jar once per configuration in an isolated build
   environment. Key the facts by artifact and dependency hashes, active
   profiles, resolved structural properties, dialect, server major and
   pack version. Leave connection details out. Refuse a missing or stale
   witness, a conflicting fact or an uncovered configuration at startup.
   No request or reference recording is input to the generator.
2. Get the selected repository bean and factory information from Spring
   Data. Record interface, domain and ID types, fragment dispatch, erased
   JVM descriptor, bridge target and return adaptation (optional, list,
   collection, page). Take query lookup, named and annotated queries,
   parsed PartTree property paths, sort and parameter roles from the
   selected implementation. Record the actual ordered advisors, effective
   transaction attributes, cache manager, key and conditions. A method
   spelling alone proves none of these.
3. Walk Hibernate's resolved mapping metamodel by entity and role.
   Preserve inherited accessors, physical tables, identifier, selectable
   order, column names, Java and JDBC types, nullability, join direction
   and keys, collection semantics, fetch timing, style and batch size.
   Record provider settings including padding and the enabled filters.
   Resolve MVC mappings and Jackson properties separately. In particular,
   the list returned by a getter may be sorted even though SQL is not.
4. Validate each reachable call, result path and advice against a closed
   set of supported shapes. Emit typed Go methods and immutable plans
   for this configuration. Share bodies only for identical facts. A plan
   contains statement variants, typed bind sources, decoding slots,
   fetch dependencies, result assembly and explicit guards. Hash it into
   build identity. Runtime arguments select among generated variants.
   Changing a mapping, dependency, decision or profile invalidates proof.

### Closure and the assessment contract

Index accepted resolutions by configuration, selected receiver bean,
declaring interface, method name and descriptor. At the invoke site in
internal/closure, require one resolution for **every** feasible dispatch.
Follow its generated dependencies including entity getters, serialization,
cache and transaction advice. Discharge the repository type edge only
where the entire use is covered. Keep the framework catalog default-deny.
Do not whitelist JpaRepository, mark all abstract methods modelled, or
treat a marker interface as a concrete implementation. A repository can
serve findAll() while findAll(Pageable), save and a fragment remain open.
A call through a parent interface still needs the resolved receiver.
Report the first and remaining blockers via the existing operation report,
with source location, method descriptor, configuration, reason and missing
fact. Keep static closure separate from an oracle verdict for a particular
build. A pilot with explicit glue has no right to change general closure.

## Supported increments

* Start with a single persistence unit, PostgreSQL, a single integer
  identity, scalar text and integer fields including inherited ones,
  read-only REQUIRED and open-in-view disabled. Implement unpaged findAll
  and findById (null argument error, absent Optional, repeated identity).
  Use Hibernate's identifier loader for the latter, which may join where
  a criteria query fetches separately. Never add a default order.
* For derived methods admit resolved scalar paths, equality, IsNull,
  IsNotNull, less/greater comparisons and And, then explicit Or groups.
  Handle the null equality variant with IS NULL. Fixed OrderBy and
  allowlisted Sort keys map to generated physical expressions and
  directions. Bind values, never concatenate user paths or values.
  Refuse unknown properties, operators or sort combinations.
* For Page emit the selected content **and Spring's resolved count**
  plan, with their own binds. Respect PageableExecutionUtils short-page
  elision, offset plus size on a nonempty partial later page, and the
  count on a full or empty later page. Check page totals, ordering,
  first/last/empty results and real SQL separately. A Slice is different.
* For declared JPQL accept only a validated Hibernate semantic tree for
  one entity root, entity selection, scalar comparisons to typed
  parameters, null tests, boolean groups and scalar ordering. Preserve
  parameter reuse, precedence and Spring's actual count derivation.
  Reject other nodes, including joins outside a modelled fetch, functions,
  projections, subqueries, bulk DML and native SQL.
* Deny every unrecognised shape with a structured reason before emission.
  This includes custom implementations, SpEL, write methods, dirty
  checking, cascades, composite IDs, converters, inheritance strategies,
  listeners, filters, locks, tenant switches, second-level or query caches,
  unsupported advice, streaming, open-in-view and unproved exception paths.
  Mapped superclasses are distinct from polymorphic inheritance.

## Execution

Use rt/jdbc's JpaTransactionManager with rt/tx and the transaction-bound
connection. Bind a persistence context to the physical transaction,
share it with REQUIRED participants, detach on commit or rollback and
never reuse it across requests. Intern by persistence unit, entity root
and typed ID before following edges. A collection is keyed by owner and
role and distinguishes unloaded, loading, loaded empty, loaded nonempty
and failed. Resolve cycles via the identity map. Finish eager work before
returning. Load a lazy association on its first initializing access in
the owning context, then reuse it. An initialized value survives detach.
On detached uninitialized access raise Hibernate's LazyInitializationException
with the witnessed role and cause, through the same exception translation
and HTTP handling. No empty default, new session or silent extra query.

For /vets the controller copies the cached no-argument result into Vets.
The repository extends Repository, uses @Transactional(readOnly=true)
and @Cacheable("vets"). Execute advice in witnessed order, including the
hit path. Publish only complete successful results, isolate cached values
according to the provider's copy policy and preserve empty hits. Follow
the actual eager many-to-many collection loader, including owner-key
order, batch width, partial batches and the one-key variant. Preserve
root iteration order. Sort specialties by Java String order in the getter,
derive the count and inherited properties, and wrap the list as Jackson
does. Cache scope ends with the process in the isolated read-only pilot.

## Proof and refusal

Compile plans from provider-specific rules and mapping facts. Match
Hibernate aliases, projection and join order, placeholders, bind types
and values, nulls and batch partitioning. Never turn a captured query
sequence, list of IDs, JSON or row data into a plan. Generate once, then
use the same binary on fresh independent PostgreSQL databases. The
unmodified JVM supplies expected outcomes via jago-oracle record and
noise. Compare exact SQL including reads, transactions (grouping,
read-only and outcome), HTTP including array order, and database state.
Control schema initialization outside both processes for an existing
database. State which startup checks are excluded, if any.

Exercise empty, singleton, sparse nonmonotone IDs, shared and absent
associations, reverse insertion order, Unicode, and more than one batch.
Repeat in-process to observe caching. The next fixture needs two
different predicate values and a null, duplicate sort keys, page edges,
an eager and a lazy path, repeated lookup, a detached failure and a
second request proving isolation. Verify reference responses before
accepting a comparison. Record the build and cases judged.

Negative controls must fail on their intended channel. Reverse the
getter order (HTTP), omit an association fetch (SQL even for an empty
relation), swap owner binds (SQL), remove the read-only boundary
(transaction), bypass the cache (warm SQL), count on a short first page
(SQL), reuse another transaction's entity or return an empty detached
collection (HTTP). Reject unsupported overloads and malformed or stale
facts in build tests. A missing dependency or inconclusive oracle is a
failed check. A reviewer independent of the maker judges the result.

## Implemented boundary, 17 December 2026

The [two-application check](../../pilots/petclinic/README.md) replaces
the original pinned pilot template. The build manifest selects a single witnessed profile.
Both jago build and jago jpa-read require a closed operation. A source
translation and a witnessed read cannot yet share one output. The try
report consumes the same trusted metadata when requested.

* ReadWitness boots Spring against an empty PostgreSQL database. It
  inspects MVC mappings, Spring Data base dispatch, the query object
  selected by the repository proxy, transaction and cache advice,
  Hibernate persisters and Jackson properties. The witness recognizes
  a small set of controller and getter bytecodes using Spring ASM.
  An unsupported method body, selected query or fetch shape becomes a
  named refusal. The version-specific query lookup is intentional.
  A method that looks derived may have resolved to a declared query.
* internal/jparead checks the witness against the archive digest, GET
  registration and actual invokeinterface receiver and descriptor. It
  produces concrete, parameterised SQL variants. The Go module contains
  the selected plans and rt/jpa, which calls rt/jdbc and rt/tx. Neither
  the compiler nor the runtime has a fixture template or recorded answers.
* The generated reads cover findAll, Integer findById and a single
  derived scalar equality with a fixed sort key, including null equality.
  Required path variables and required or optional request parameters
  use MVC conversion for String, Integer, Long and Boolean. Scalar types
  must agree with the Hibernate mapping. Direct ResponseEntity.ok(list)
  and ResponseEntity.of(optional) are supported. Only the latter turns
  a missing row into an empty 404.
  A controller may forward its arguments unchanged to a concrete Spring
  service. Both injected receivers, the exact virtual and interface
  calls, and the effective read-only REQUIRED advice are witnessed.
  Within one transaction the service may assign several findById
  results to locals using orElseThrow, then sum lazy set sizes. Lookups
  retain argument order and projections retain local order. Repeated
  keys share the row and its loaded set until commit or rollback.
  This sequence requires a single repository, unbatched lazy loading,
  and an empty local 4xx handler for NoSuchElementException. Branches,
  other service computations and controller post-processing stay blocked.
  A direct findAll(PageRequest.of(page, size)) can return a Page.
  Its two integer parameters are required and the sort is unsorted.
  Bind offset and limit, then run Spring's count over the mapped id
  for a full page or an empty later page. Short first or non-empty
  short later pages infer the total. The query and count share one
  transaction. The pilot covers full, partial, empty and beyond-end
  pages, and checks page metadata and count suppression separately.
* Declared queries must select one unjoined entity with equality on a
  direct text property to a single required named text parameter.
  Optionally order by one text property. The witness checks the selected
  Spring query and Hibernate semantic nodes. The compiler uses mapped
  columns for both the predicate and sort. Joins, native SQL, custom
  rewriters, disjunctions and expression values stay on Java.

### Closure after the independent review

The earlier standalone PetClinic oracle comparison proved only the
observed JSON cases. It did not justify generating a route that had
unmodelled cross-cutting code. A separate eligible roster now holds
the eager and cached behaviours to the same four data sets.

These are whole-operation static results from jago closure -brief. The
new run uses -jpa-witness for the two supported configurations. With no
witness, repository inheritance alone grants no credit.

| Executable application | Before | After | What moved |
|---|---:|---:|---|
| Spring PetClinic 1a87d298 | 0/17 | 0/17 | GET /vets retains all 17 blockers. Spring can select the JAXB XML writer. |
| Music library | 5/6 | 7/8 | The two new operations close. The query with an unused argument remains blocked. |
| FACT, jar SHA-256 beginning c0f8833a | 0/98 | 0/98 | No first blocker moves. JpaRepository is still first on 87 operations. |

FACT contains Spring Data JPA 3.5.13, Hibernate 6.6.53.Final and pgjdbc
42.7.15. The legacy witness resolved 35 FACT repository tables. No route
advanced. The default configuration enables open-in-view.
After accepting application/json as a produces condition, 58 of 60 GET
mappings reach that configuration check. A diagnostic rerun with
open-in-view off still yields no supported routes. Rate limiting is
the first witness refusal on 44, validation on 10, mapping conditions
on two, documentation annotations on two, conditional registration on
one and view rendering on one.

### Layered services and serialization

The following comparison uses the same jar for each pair of measurements.
The starting point is 69caf62e. Each compiler gets its own fresh witness.

| Application | Before | After |
|---|---:|---:|
| Layered ticket service | 0/6 | 5/6 |
| Boot 4 music library | 7/8 | 7/8 |
| Boot 3 music library with YAML and JSON | 7/8 | 0/8 |
| Boot 3 music library declaring application/json | 0/8 | 7/8 |

The older dependency set installs a YAML writer. An unrestricted
operation can select it. The JSON-only compiler cannot replace that
operation. At that checkpoint the same rule kept the XML-capable /vets on Java.
A JAXB root and element annotation on a plain list wrapper are inert
when the witnessed JSON writer is the only eligible writer. Check the
actual MVC converter and mapper, not only the bean type. Walk the
serialized hierarchy including interfaces and Object, default and
property inclusion, feature settings and the serializers for the page,
page request and sort. A mix-in or unsupported serializer is a blocker.

### Spring MVC discovery and the original clinic

The current compiler closes six of the original 17 operations with a
fresh schema 2 PostgreSQL witness. The previous unversioned format
cannot establish the MVC discovery rules. Regenerate it for the same jar
and configuration. A matching jar digest alone cannot recover missing facts.

* Spring's handler adapter filters discover binder and model methods.
  Its exception resolver discovers local and inherited mappings. Only
  specifically recognized callbacks can run. Jackson's merged class
  annotations must all be accounted for, including annotations inherited
  from interfaces. Both adapters check per-type configuration overrides.
  The witness lists unsupported MVC, server, data source and JPA property
  names without storing their values in the diagnostic.
* For GET /vets the witness preserves writer order and JAXB names, fields
  and ordering. MVC selects a response after the read, so an unacceptable
  media type can still populate the cache. Only the default synchronous,
  unbounded Caffeine builder, manual cache and no-argument key qualify.
  A warm hit bypasses both SQL and transaction creation. An inactive
  JCache customizer cannot be assumed harmless until its factory and the
  selected manager have been checked.
* GET /, GET /owners/find and GET /owners/new have constant view names.
  The latter two construct empty models because no ID can be bound from
  those paths. The witness validates the branch, constructors, accessors
  and binder. Thymeleaf expands the static fragment structure using
  symbolic messages and links. Request-time Go code selects translations,
  rewrites URLs with the new session ID and honors locale changes and
  resets. No request, response recording or repository call is used to
  compile a view.
* GET /oups selects Boot's error controller. HTML uses the verified status
  view. JSON contains the current request time. GET /vets also dispatches
  to the application error page when only HTML is acceptable. Invalid
  page ranges and unhandled read failures use Boot error dispatch.

GET /owners/{ownerId}/edit, GET /owners/{ownerId} and GET /vets.html now
convert too (see below). Four GETs remain: the owner search (binding, a
derived paged query and a single-result redirect), the two pet forms
(select options and the form controller's constructor) and the new-visit
form (a date of today, which needs the zone recorded).
An ID lookup can select a parent and its ordered children in one join
and still issue a separate ordered read for each child's collection.
A plan that drops those reads because the form only displays scalar
fields would give the wrong SQL. The five POSTs also require binding,
validation, mutation, flush and redirect or flash semantics. All eleven
remain blocked. The pilot checks the count through both try and build.

### Entity graphs, measured escapes and configuration (🎯T29.3)

Schema 2 of the witness adds what the owner edit form and the first
review of this lane needed. An older witness is refused with a request
to regenerate it.

* **Graph routes.** A view whose only model attribute comes from a
  `@ModelAttribute` factory of the form
  `repo.findById(id).orElseThrow(() -> new IllegalArgumentException(...))`
  is admitted when the path variable, the lambda's bytecode, the
  repository (Spring Data's own `findById`, read-only transaction, no
  cache) and the entity graph are recognised. GraphRead walks
  Hibernate's built metamodel under an annotation allowlist: an eager
  `List` bag of children ordered by one column, each child's optional
  eager many-to-one, and one eager ordered `Set` below the children.
  Aliases come from the attribute mappings' own SQL alias stems. The Go
  side derives the root join, the single-key and `= any (?)` batch
  statements from those facts alone, never from a recording; batch keys
  follow the existing last-loaded-first rule. A missing row is Boot's 500
  error page; an unconvertible id is its 400 page, both compiled from the
  application's error view. Closure walks the factory, the repository
  call and every graph entity.
* **Form value slots.** Spring's `th:field` escapes with
  `HtmlUtils.htmlEscape` (named HTML 4 entities) where `th:text` uses
  Thymeleaf's own table, so no table is assumed: the witness renders every
  BMP character and one astral sample through the real template and keeps
  the table per slot, then verifies it with nulls and a mixed sample.
* **JSON bytes.** The witness records the written form of every character
  through the app's own mapper and the UTF-8 generator HTTP uses. Go
  writes compact JSON from that table with no trailing newline. Jackson 3
  writes U+2028, U+2029 and astral characters raw; Jackson 2.21 writes
  astral characters as upper-case surrogate escapes. The oracle compares
  JSON as values, so each recording also keeps a SHA-256 of every body's
  bytes (`bodySHA256`, not compared by replay). The clinic journey
  requires the same bytes on both stands for an escape-heavy case and
  seeds two faults it must catch: a trailing newline, and lower-case
  escape digits, which keep the length and the JSON value.
* **Configuration is default-deny.** Names are read through Boot's own
  `ConfigurationPropertySource` view of each property source, so an
  environment variable is judged under the names Boot's binder maps it
  to (`SPRING_WEB_LOCALE_RESOLVER` is `spring.web.locale-resolver`), and
  `SPRING_APPLICATION_JSON`, profile files, command-line arguments and
  custom enumerable sources are judged key by key. A key under any
  namespace that Boot's `spring-configuration-metadata.json` declares
  must be one the read lane honours or has shown cannot change a
  converted answer, at the value it needs; a key in such a namespace that
  no metadata names is refused as unknown. An environment variable whose
  first word is such a namespace and that maps to nothing is refused as
  written; other environment variables and system properties are not
  read. Keys outside those namespaces from the app's own sources (files,
  arguments, JSON) are allowed only when the app's classes read no
  configuration themselves (`@Value`, `Environment`, binders), so they
  can reach an answer only through placeholders in judged keys.
  A non-enumerable source is refused. Hibernate's merged settings
  (`ConfigurationService`, which includes a classpath
  `hibernate.properties` and system properties) are judged the same way.
  Each allowed entry carries its reason in `ReadContract`.
* **Locale.** `?lang=` values go through a port of Spring 7.1's
  `StringUtils.parseLocale` and the JDK's `Locale`: `forLanguageTag`
  (legacy tags, extensions, Unicode keywords, private use and its
  `lvariant` sequence), the constructor with its compatibility variants,
  and `toLanguageTag`. `rt/jpa/testdata/locale/corpus.tsv` pins it to
  3,305 answers recorded from the JVM (`record.sh`): a fixed list and a
  seeded walk over both grammars. `corpus-spring6.tsv` is the same inputs
  through Spring 6.2.19 (Boot 3), which answers every row identically. Every value the JVM accepts is modelled,
  so no value falls back to an unexplained failure; the values it refuses
  (`validateLocalePart`) are a 500 on both. Routing an odd value to the
  Java service instead was rejected: the locale lives in the session, and
  the hybrid stand's sessions are not shared, so the next page would
  diverge. A locale without its own bundle reads a measured fallback
  bundle, because `ResourceBundle` falls back to the JVM's default locale
  before the base bundle; Norwegian bundle names are refused, because
  `ResourceBundle` maps `nb` and `nn` to `no` and the runtime selects by
  language alone.
* **JVM defaults.** The witness records the default locale, zone and
  charset it ran under; the oracle's reference JVM runs on the same host.
  The generated binary logs them at startup as what its evidence covers.
  A deployment JVM with other defaults is outside that evidence.
* **Flash attributes.** Views that read `${message}` or `${error}` from a
  redirect's flash map render them absent on a GET. A flash set by a POST
  that stays on Java does not cross to a GET served by Go; mixed-lane
  deployments must keep such pairs together.

### Views over a loaded graph (🎯T29.3)

GET /owners/{ownerId} renders the whole loaded graph: the owner, a loop
over its pets and, inside it, a loop over each pet's visits.

* **The handler.** `showOwner` builds a `ModelAndView` for a constant view,
  loads the model factory's entity again through the same repository call
  and adds it under the factory's model name (`GraphRead.reload` proves the
  bytecode). Spring runs the factory first, so the route makes two
  identifier loads in two read-only transactions and renders the second.
  `jpa.Graph.Reload` carries that to the runtime.
* **Symbolic compilation.** `ViewCompiler.symbolic` renders the template
  through the app's own resolver with the graph symbolic. Every `${...}`
  and `*{...}` that Thymeleaf evaluates goes through `SymbolicView`, which
  parses it with Spring's SpEL parser and accepts only: properties read
  by plain getters, the identifier, collections, `?.` on a value that can
  be null (a bare property of one is refused, since SpEL fails the
  render), string literals and integers, string concatenation with SpEL's
  `"null"` for a null operand, `#temporals.format` with `yyyy`, `MM` and
  `dd`, and an entity's `toString` when it returns `getName()` or a
  constant for a null name. `th:each` without a status variable and
  `th:if`/`th:unless` are taken over by processors that run just before
  Thymeleaf's own. A condition is decided at compile time only when it
  reads constants or names the model never holds; a condition on a loaded
  value is refused. Anything else is refused by name
  (`TestRefuseUnsupported/Templates`).
* **Iteration whitespace** is Thymeleaf's own rule: for the element names
  in `TemplateModelController`'s list, the whitespace text before the
  element is written again before every element after the first.
* **Escaping is measured,** not assumed: a second render writes every
  text value as every character, and each value's table is read back.
* **Samples.** The witness renders three sample graphs (nulls in varied
  places, the special-character sample in every text column, lists of
  several, one and no elements, dates at both ends of the four-digit
  years) through the app's own dialect and SpEL evaluator, in six
  locales including Thai Buddhist and Japanese imperial calendars, and
  requires the same output in each. The generated binary renders the
  same samples before it opens a database or a listener and refuses to
  start on any difference. Seven faults in evaluation and writing are
  refused this way in the journey (`startupJourney`).
* **Dates.** Hibernate reads a DATE through `java.sql.Date` in the JVM's
  default zone and Julian-Gregorian calendar. The witness probes the
  attribute's own extractor: every date keeps its fields except the ten
  days the 1582 cutover skipped (5 to 14 October), which move ten days
  on, and the runtime does the same. A default zone whose clocks skip a
  midnight is probed on each such date; a gap that would carry a date
  into the next day (Pacific/Apia in 2011) makes dates ambiguous, and
  the route is refused. The oracle checks 1582-10-10 against the JVM.
* **Names the model never holds** (`${message}` and `${error}`, a
  redirect's flash attributes) are absent on this route in Go. In a
  hybrid deployment a POST served by Java that redirects here with a
  flash message loses it; that, with the session-held locale, is the
  session-split residue.

### A paged list view (🎯T29.3)

GET /vets.html pages the vets five at a time and renders each vet's
specialties sorted by name.

* **The handler** takes `int page` as a request parameter with a
  default, calls a private method that builds `PageRequest.of(page - 1,
  size)` and calls the repository's `findAll(Pageable)`, and a second
  private method that adds the current page, the page count, the item
  count and the list to the model. When the page is below 1 or above
  the page count (at least 1), it redirects to page 1 instead.
  `PageView` proves the three bodies opcode by opcode, the size from its
  constant and the redirect target from the view name. The repository
  call must be the base `findAll(Pageable)` with its read-only
  transaction; a `@Cacheable` on it must use the simple key generator,
  so the runtime caches by page index, apart from the same cache's
  unkeyed entry.
* **Conversion.** The witness asks the binding initializer's conversion
  service which converter it picks for `String` to `int` and requires
  one of Spring's own, with no property editor registrars. Only then
  are the application's formatters counted as constructed and unused.
* **The view** is compiled symbolically like the owner page, with three
  further constructs: comparisons and `+`/`-` over two integers (SpEL's
  wrapping arithmetic), `#numbers.sequence` (inclusive, step ±1) in
  `th:each`, and a condition on a compared value, which becomes a
  runtime branch. A relation read through a getter that sorts it with
  `Comparator.comparing` becomes a stable sort by that key, with the
  JVM's `NullPointerException` (a 500) when a key is null and the list
  has two or more elements. Links with a query keep Tomcat's order:
  path, `;jsessionid`, anchor, query.
* **Samples.** Five page samples (first, middle, last, empty, and a
  last page that is short) render through the app's engine in six
  locales and again in the binary at start-up. Six more evaluation
  faults are refused there.
* **The oracle** records `vets-html` (defaults, cache, the bounds, an
  overflow of `page * size` that the JVM reports as a 500, and
  unparsable numbers as 400), `vets-html-changed` (special characters,
  nulls and 21 vets), `vets-html-nullsort` (a null specialty name) and
  `vets-html-empty`. Locale cases add a translated page and its
  redirect with and without a session. Seeded faults: a cache keyed one
  page off (`pagecache`, SQL), a redirect bound without the `max(…, 1)`
  (`pageredirect`, HTTP), and the session id written after the query
  (`linkquery`).
