# FACT court-search pilot

This hand-authored Go stand covers the four requests of the pinned
[FACT oracle fixture](../../oracle/fixture/fact/README.md). The hybrid
launcher starts the real FACT JVM for the application lifecycle, so
the oracle compares the JVM's startup SQL as well as the Go request
SQL. The Go stand serves the four HTTP responses itself. The stand is
bound to the oracle's loopback address and refuses routes and request
forms outside its scope.

Record FACT with `cv -d -wait -label fact-record fact-record`. Use the
printed run directory as `FACT_RUN` for
`cv -d -wait -label fact-court-replay fact-court-replay`. The replay
builds fresh binaries into scratch, records two JVM controls, and uses
the run's D49 oracle in exact SQL mode. To iterate on the Go candidate,
set `FACT_NOISE` to the noise file from a previous replay of the same JVM
recording.

## Request path

The pinned jar's `CourtsController.getCourtsBySearch` calls
`CourtService.getCourtsByPrefixAndActiveSearch`. Its only application
field read is `courtRepository`. It passes the bound prefix and
`true` to `findCourtByNameStartingWithIgnoreCaseAndDisplayedOrderByNameAsc`,
then maps the result through the `CourtReference` constructor. The JVM
recording confirms this read and its eager association queries. The
MapIt dependency belongs to other methods of the service. The recorded
search has no outbound calls.

Request binding and method validation stop the missing and overlong
prefixes before this read. In the fourth case the recorded Spring
Security chain denies anonymous access to `/courts/all` before the
controller. The Go stand uses jago's web and security runtimes for
argument binding, method validation, error dispatch, request caching,
and session cookies. The stand's entry point implements the anonymous
Bearer challenge. The recorded requests each start a fresh process,
so they exercise the initial available permit of FACT's rate limiter.

The repository read escapes prefix wildcards, compares case
insensitively, filters by `displayed`, orders by name, and hydrates Court
with its eager InPerson and ServiceCentre associations. For the fixture
prefix, Hibernate issues one Court query, 58 InPerson queries, and
57 ServiceCentre queries. InPerson's joined ServiceCentre supplies
the association for one court and avoids the extra query. The Go
repository follows that same rule for each row.

The stand establishes a request-level experiment. The general
`jago build` operation closure still includes the bean's construction
and cross-cutting configuration. It leaves the court-search operation
open. Authenticated or localized requests, requests in an existing
session, traffic that exhausts the rate limit, and the contact-type
write are outside this pilot.
