# Several jars behind one front door: design (🎯T28)

Written on 19 December 2026 by the design worker for the Overseer.
The owner, 17 December: "can we support the model of multiple JAR
files that were never designed to run together to be able to run as a
single executable against a single web front door?" Nothing here is
built. Evidence is marked *measured*, *sourced*, *recalled* or
*judgement*.

## 1. The idea in one paragraph

Each jar is converted exactly as it is today, alone, into its own Go
packages with its own wiring, configuration, data sources, security
and sessions. One `main` then starts every application in one process
and puts one HTTP listener in front of them, which hands each request
to the application that owns it. Nothing is merged: the applications
share a process and a port, not a container. The work is in what a
process shares that separate JVMs did not.

## 2. Acceptance, as the oracle checks it

- For each application, the replay of **its own suite, recorded from
  its own JVM running alone**, passes against the combined binary
  through that application's mount: HTTP, SQL, transactions, messages,
  outbound calls and final state.
- The same holds when the applications' suites are replayed **at the
  same time** against the one binary. This is the case that catches
  shared state.
- An operation that does not convert is served by that application's
  own JVM behind the same front door, and its cases pass too.
- A collision is never resolved silently: the build stops with a
  question, and the answer is a recorded decision.
- Seeded faults, each caught: a route handed to the wrong
  application; one application reading the other's value of a
  property both define; one application's session cookie accepted by
  the other; a process-wide default (time zone, locale) set by one
  leaking into the other's responses; one application's data source
  used by the other.

## 3. The front door

A mount says which requests belong to an application. Three kinds:

| Mount | Requests it takes | What the application sees | URLs for existing clients |
|---|---|---|---|
| **Host** | A `Host` header | Nothing changes | Unchanged, given a name per application |
| **Prefix** | A path prefix | The prefix is its servlet context path: redirects, cookie paths and links follow it, as they would under `server.servlet.context-path` on the JVM | Change by the prefix, unless the application already had that context path |
| **Flat** | The application's own route table | Nothing changes | Unchanged |

Each has a JVM run it is equal to: host and flat mounts equal the
application alone; a prefix mount equals the application alone with
that context path, and the suite is recorded that way.

Flat mounting is allowed only when it is provably unambiguous. The
build has every application's route table (it is static once the
class path is fixed), so it checks that no request can match two
applications. That check covers more than handlers: each application
also answers what it does not map (its 404 and error pages, its
security filter chain over `/**`, CORS preflights, static files,
`/error`, actuator paths). Under a flat mount exactly one application
must be named to answer unmatched requests, and a security chain or
filter that would have seen a request now owned by another
application is a collision. Where the check fails, the question
offers a prefix or a host.

The front door itself does only this dispatch. It adds no behaviour
of its own that a single application would not have had: no extra
headers, no rewriting beyond the context path.

## 4. What a process shares, and the rule for each

Separate JVMs isolated all of the following for free. This table is
the design; each row is a way one application could change another's
behaviour.

| Shared in one process | Rule |
|---|---|
| **Go package names and generated types** | Each application is generated under its own module path prefix. Two versions of one class, or the same application twice, do not meet |
| **Static fields of application classes** | Package-level in each application's own packages, so already separate |
| **State inside the runtime packs** (`rt/*`): about 280 package-level variables that are not literal tables (*measured* by a rough `grep`, not classified), and at least one switch that is process-wide today (`rt/security`'s Spring line; *sourced*, `cvfile.baseline.json`) | Each is classified once, mechanically: immutable table, or held per application through the application's context. A checker fails the build of jago itself if a mutable package-level variable in `rt/` is not on the classified list. Until a pack is per-application, the build refuses to combine applications that need it set differently, naming the pack |
| **Spring and Boot line** | Applications on different lines combine only when every pack they use is per-application. Otherwise refused, naming the two lines |
| **JVM-wide defaults**: default time zone and locale, system properties, `System.exit`, shutdown hooks, the security context strategy, the default uncaught-exception handler | Reads of launch-time values are per application (each had its own `-D` flags). A write found by the sweep in kept code is a question: it was process-wide on the JVM and would now reach the neighbours |
| **Environment variables, command line, working directory, `./config`** | One process has one of each, and Spring reads all of them. Each application gets its own configuration namespace (section 5). An unprefixed variable that two applications read is a collision |
| **The listener**: port, TLS, HTTP/2, compression, access log, graceful shutdown | Owned by the front door. Applications' `server.*` listener settings must agree or be decided; per-application settings (context path, session, error handling, multipart limits) stay per application |
| **Management port** (`management.server.port`) | A second listener per application is not one front door: mounted like the rest, or refused |
| **Cookies** | Under prefix mounts the cookie path separates them. Under host mounts the host does. Under flat mounts two applications that both issue `JSESSIONID` at `/` collide: a question |
| **Bean names, property keys, static resource paths** | No collision: each application has its own container, environment and resources. They matter only to the route check above |
| **Data sources, connection pools, caches, schedulers, Kafka consumers** | Per application, as generated. Consumer groups and schedules are unchanged, so the same work happens once |
| **Logging** | One stream, each line tagged with its application. The oracle does not compare logs |
| **CPU, memory, file descriptors, and fate** | Shared, and cannot be made otherwise: a crash, a leak or an exhausted pool in one application now affects all. Stated in `REGION.md`; a panic in one request is contained as it is today |

"A class, not a case": the checker in the third row is what keeps the
next pack, or the next global someone adds, from silently joining two
applications. It is small and belongs to slice 1.

## 5. Configuration

The manifest gains a list of applications; each entry is today's
manifest (jar, reference configurations, facts, decisions) plus a
name and a mount. Each application keeps its own decisions file and
its own supported region; the combined output has one `REGION.md`
that includes each.

At run time each application reads its own configuration: arguments
as `--<name>.<key>=<value>`, environment variables with the
application's prefix, and its own config directory. The front door's
own settings (port, TLS) are separate keys. A reference configuration
for the combination is a reference configuration for each
application, and the startup region check runs per application; the
binary refuses to listen unless all pass.

## 6. Calls between the applications

Two services that called each other over HTTP still do: the caller's
configured URL now points at the front door, and the request comes
back in through the listener. Behaviour is unchanged and the oracle's
outbound channel still sees it. The build reports these calls (an
outbound client whose base URL, in a reference configuration, falls
on a mount). Dispatching them in-process without a socket is possible
later (a transport that calls the front door's handler directly, so
filters, security and serialisation still run), and is not part of
the first slices.

## 7. What the oracle needs (raised with the oracle maker, not edited here)

A stand that starts one binary serving several suites, each suite
with a base URL or `Host` for its mount and its own dependencies, and
a replay mode that runs the suites together. Until then each suite is
replayed alone against the combined binary, with the other
application's dependencies started by the stand.

## 8. Slices

| # | Slice | Shows | Size (judgement) |
|---|---|---|---|
| 1 | **The same application twice.** PetClinic REST, two instances in one binary with different databases and one differing property, on two host mounts (then two prefixes). The `rt/` global-state checker | Per-application wiring, configuration, data sources and sessions really are separate: this is the worst case for name collisions, since every class, bean, route and key collides. Each instance passes the existing suite against its own database, alone and together; the seeded faults of section 2 are caught | 2 days |
| 2 | **Two different applications**, flat mount: PetClinic REST (already under `/petclinic`) and the oracle's ledger fixture or FACT. The route-disjointness check and the collision questions | The owner's sentence, literally: two jars never designed to run together, one executable, one listener, URLs unchanged | 1 to 2 days |
| 3 | Operations left on Java: each application's own upstream behind the front door | A partly converted application combines too | half a day |
| 4 | The report of calls between applications; `jago try` for a set of jars (would they combine, and what would collide) | Assessment at work before any conversion | 1 day |

Slice 1 is deliberately not the owner's sentence yet. It needs only
one convertible application, which exists today, and it attacks the
real risk (shared state) before the easy part (routing).

## 9. Open questions for the owner

1. **How should the URLs be divided?** Recommended: keep every
   application's URLs unchanged (flat) when the build can prove no
   request is ambiguous, and otherwise stop with a question whose
   answers are a prefix or a host name per application. Prefix-only
   would be simpler to build but changes URLs that clients already
   use.
2. **One process means shared fate.** A crash or memory exhaustion in
   one application takes the others down; separate JVMs did not.
   Recommended: accept it, say it plainly in `REGION.md`, and leave
   "several binaries behind one small front door" as a later option
   if an internal service needs isolation.
3. **Configuration names.** Each application needs its own namespace
   for environment variables and arguments. Recommended: prefix by
   application name (`ORDERS_SPRING_DATASOURCE_URL`,
   `--orders.spring.datasource.url=`), with an unprefixed variable
   accepted only when a single application reads it.
4. **Calls between the applications.** Recommended: leave them over
   HTTP through the front door at first and report them; build the
   in-process path only when a real pair of services shows the
   loopback cost matters.
