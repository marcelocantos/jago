# Research: Go target, demand and vendors

Delegate report, Grok 4.7 at high effort, 10 December 2026. Unedited.

The public record as of 10 December 2026 does not show a wave of Spring Boot estates being transpiled to Go. The measured pattern is polyglot: Go for new, small, high-churn services, and a still-dominant Spring Boot installed base that is getting cheaper to keep by upgrading the JVM. No product on the market sells an automated Java-to-Go transpiler.

Labels: **VERIFIED** means the page was fetched this session. **EXCERPT** means a search result quoted that URL and the full page was not fetched. **RECALLED** means memory, not re-opened.

## 1. Demand

### Named moves off the JVM

| Case | When | What actually moved | How | Measured result | Tag |
|---|---|---|---|---|---|
| croit (Ceph management backend) | Cut over in v2609.0, write-up 12 Oct 2026 | Kotlin/JVM backend to one Go binary. Not Spring Boot. 221 third-party libraries. | Strangler: Kotlin process forwarded already-ported domains to a side-by-side Go process; v2608 shipped mid-port. Motivation: one language with the existing Go agent, Gradle/startup pain, suspected better AI editing. | Dev cluster only, author flags that: idle CPU about a tenth (largely from replacing many `ceph` CLI spawns with one librados connection, so not a pure language effect); process memory about a quarter; artifact about 300 MiB to about 90 MiB; compressed image 19% smaller; API up in about 80% less time; JSON GET responses 1.5–2.5× faster; some large JSON bodies slower; LOC about +133%. No cloud-bill figure. | VERIFIED [croit.io](https://www.croit.io/blog/kotlin-to-go) |
| American Express payments/rewards | Case study dated 19 Dec 2019, page still live | New microservices, not a rewrite of an existing Spring estate. Bake-off of the same ISO 8583-to-JSON service in C++, Go, Java, and Node. | Manual. Chosen for tooling, tests, and GC behaviour, not peak speed. | Go was second in throughput at 140,000 req/s. No memory, startup, or dollar figures. | VERIFIED [go.dev/solutions/americanexpress](https://go.dev/solutions/americanexpress) |
| NuCorder (Cabestan, one maintainer) | 15 Jul 2026 | Personal Spring/Struts then Spring Boot app to Go. | Claude for an audit and a domain-by-domain port. About one week of migration plus one week of cleanup. | CI about 15–30 min down to about 5 min. Boot described as near-instant. CPU/RAM “significantly less”; some of the gain was spent on bigger nodes. No absolute RSS or bill. | EXCERPT [cabestan.io](https://cabestan.io/en/blog/java-go-migration-ai/) |
| Insider One event service | Oct 2026 | Eight-year Scala/Akka HTTP service to Go, in ten days. JVM, not Spring. Trigger was the Akka commercial licence plus idle capacity held for JVM warmup. | Claude Code, with the Scala source as the spec and live traffic as the oracle. Nothing counted until both services answered the same. | The post shows a before/after traffic chart. No RSS, CPU, or cost numbers in the excerpt. | EXCERPT [Insider Engineering](https://medium.com/insiderengineering/we-rewrote-an-8-years-old-scala-service-in-go-in-10-days-0f56cef407c6) |
| Anonymous Azure APIs (Qiita, ShinguAkira) | 12 Oct 2026 | Several small Java APIs to Go, staged, because working set sat above 90%. | Manual, phased. | For five comparable APIs, working set 893.60 MiB to 69.43 MiB (92.2%). One call-out API: 150.74 MiB to 12.58 MiB. No company name, no load test. | EXCERPT [Qiita](https://qiita.com/ShinguAkira/items/fbfaac3bff0b4132e932) |

Glasskube’s 18 Feb 2025 “Java/Kotlin to Go” post is still in search indexes (Kotlin operator idle above 2 GB; a light Spring Boot process at 8.2 s versus a Go server under 100 ms). Fetching `https://glasskube.dev/blog/from-java-to-go/` returned 404 today, so those figures are not verified.

### What the large Go shops actually published

Uber, 27 Feb 2025, more than 5,000 services. CPU allocation across three monorepos: **60% Go, 20% Java, 10% Web**. Arm migration covered 2,800 stateless Go services. Java was explicitly still ahead: “Java services will join the fold in the coming year.” VERIFIED [Uber](https://www.uber.com/blog/adopting-arm-at-scale-transitioning-to-a-multi-architecture-environment/).

A later Uber post (3 Dec 2026) says about 65% of services run Go and that those account for more than 2 million cores, where 1% CPU is several million dollars. EXCERPT [zero-growth stack](https://www.uber.com/in/en/blog/zero-growth-stack/). That is a Go-efficiency programme, not a Java exit. Earlier primary posts in the same vein: Go GC tuning saved about 70,000 cores across 30 services (22 Dec 2021, EXCERPT [Uber](https://www.uber.com/blog/how-we-saved-70k-cores-across-30-mission-critical-services/)); a 2022 post put the Go monorepo at about 50 million lines and about 2,100 Go services, with Go services showing about 8× the concurrency of Java services (EXCERPT [data races](https://www.uber.com/blog/data-race-patterns-in-go/)). A 2026 Uber talk on Kotlin states the goal was never to replace the Java backend (EXCERPT [Go Get It, with Kotlin](https://www.youtube.com/watch?v=w7e4g86EyXk)).

Twitch chat moved from Python to Go in late 2013, not from the JVM. VERIFIED-by-excerpt [Twitch, 2016](https://blog.twitch.tv/en/2016/07/05/gos-march-to-low-latency-gc-a6fa96f06eb7/) and [Twitch, 2022](https://blog.twitch.tv/en/2022/03/30/breaking-the-monolith-at-twitch/). Capital One’s published rewrite is Python to Go (30 Jun 2021, EXCERPT [Capital One](https://www.capitalone.com/tech/software-engineering/trading-snakes-for-gophers/)).

### Staying, or moving the other way inside the JVM

* Mercado Libre migrated a critical payments API from Grails to Spring Boot, zero downtime, because the platform was dropping Grails. EXCERPT [MELI, Dec 2024](https://medium.com/mercadolibre-tech/upgrade-without-disruption-744fcebbc2b7). The same company runs a separate Go toolkit for Go teams. EXCERPT [go toolkit](https://medium.com/mercadolibre-tech/for-devs-by-devs-67a395a03c3f). Polyglot, not a replacement.
* Allegro upgrades its internal Spring Boot starter across repos with Dependabot plus OpenRewrite. EXCERPT [Allegro, Sep 2024](https://blog.allegro.tech/2024/09/automating-code-migrations-at-scale.html).
* ING’s payment engine rewrite was Java to Kotlin, not Go. EXCERPT [KotlinConf talk](https://www.youtube.com/watch?v=mexcjkGZIm8).
* Discord’s published language exit is Go to Rust (Read States), because Go GC caused multi-second latency spikes. The original post does not describe a prior Java version of that service. EXCERPT [Discord](https://medium.com/discord-engineering/why-discord-is-switching-from-go-to-rust-a190bbca2b1f).

No primary-source Go-to-Java reversal turned up.

### How big Spring Boot is

Datadog, production telemetry, hundreds of thousands of Java services, published with data through October 2026 (library snapshot noted as June 2026). Among services whose framework could be identified:

| Fact | Figure |
|---|---|
| Spring Boot | 71% |
| Spring, not Boot | 7% (78% Spring combined) |
| Quarkus | about 1% |
| Micronaut | about 1% |
| HotSpot | 98.5% of services |
| GraalVM as the JDK distribution | 1% |
| Containers / serverless / VMs | 78% / 14% / 8% |
| Java 21 / 17 / 25 / 11 / 8 | 40% / 31% / 9% / 9% / 7% |
| Peak hour under 1 req/s | 52% of Java web services; 7% exceed 100 req/s |
| Spring code’s own CPU | median 1.45% of CPU, p95 9.14%; Quarkus 0.32% / 1.75% |
| Spring p99, same framework family | 333 ms on Java 8, 61 ms on Java 21 |

VERIFIED [Datadog State of Java](https://www.datadoghq.com/state-of-java/). Datadog customers are the sample. InfoQ notes New Relic has not published this series since 2024. EXCERPT [InfoQ, 2 Dec 2026](https://www.infoq.com/news/2026/12/datadog-java-report-2026/).

A global count of Spring Boot applications or developers did not turn up from a primary census. JetBrains’ 2025 ecosystem survey is 24,534 developers, April–June 2025, but the frameworks table was not opened. A Russia-only Axiom JDK / JUG Ru survey (more than 300 people, reported 31 Aug 2026) has 87.8% regularly using Spring. EXCERPT [CNews](https://www.cnews.ru/news/line/2026-08-31_bolshinstvo_java-razrabotchikov). vFunction’s CEO told CRN in the 2021 stealth announcement “21 billion Java virtual machines and 12 million Java developers.” That is a pitch line, not a count. EXCERPT [CRN](https://www.crn.com/news/cloud/vfunction-exits-stealth-with-12-2m-in-funding-tech-for-moving-legacy-apps-to-cloud-native).

### What shrinks the reward for leaving

Most of the estate is low-QPS and already containerized, so the bill is the per-pod RSS floor, not peak throughput. Upgrading Java version, inside Spring, already moves tail latency a lot (the 333 ms to 61 ms figure above). Low-pause collectors are available and barely used: ZGC p95 pause under 1 ms and Shenandoah 11 ms, versus G1 at 191 ms, but ZGC plus Shenandoah are 2% of services; 69% run whatever the JVM defaulted from container size. VERIFIED, same Datadog report.

Framework-versus-framework startup numbers that were opened only as excerpts, with no Go column:

* Personal sandbox, Spring Boot 4.1.1 / Quarkus 3.40.1 / Micronaut 5.2.2, 2 vCPU, GraalVM CE for JDK 25. JVM time-to-first-200: 6.318 s / 2.185 s / 2.507 s. Native: 0.132 s / 0.035 s / 0.041 s. RSS after first response, native: 79.5 / 33.6 / about 46 MB. EXCERPT [asmhatre/framework-benchmarks](https://ankurm.com/git.app/asmhatre/framework-benchmarks/src/branch/main/docs/output/05-summary.txt).
* A HighCircl summary of a 9 Oct 2025 gillius.org run (Spring Boot 3.5.6, Quarkus 3.28.1, Micronaut 4.5.4, one M2 Pro, small app plus Postgres). JVM startup 1.909 s vs 1.154 s, max RSS 388.9 vs 271.2 MB. Native 0.104 s / 149.4 MB vs 0.049 s / 70.5 MB. The gillius.org page itself was not opened.

Go’s own GC also got cheaper in this window (section 4), which narrows the pause argument and does not remove the RSS-floor argument. No like-for-like Spring Boot versus Go cost study with a published method was opened. HighCircl, 23 Nov 2026, says they know of none. EXCERPT [highcircl.com](https://www.highcircl.com/en/blog/go-vs-java).

## 2. Go equivalents of the Spring Boot surface

Semantic gaps below are **RECALLED** unless the row says otherwise. Canonical URLs are the project homes.

| Spring area | What Go teams actually use | How close |
|---|---|---|
| DI | [google/wire](https://github.com/google/wire) (compile-time), [uber-go/fx](https://github.com/uber-go/fx) and dig (runtime reflection) | No component scan, no scope proxies, no AOP, no qualifier annotations. Fx rejects cycles. Construction is `main`. |
| Web | `net/http` ServeMux (methods and wildcards since Go 1.22), [chi](https://github.com/go-chi/chi), [gin](https://github.com/gin-gonic/gin), [echo](https://github.com/labstack/echo), [fiber](https://github.com/gofiber/fiber) | Middleware is not a filter chain. No `DispatcherServlet`, content negotiation, or `@ControllerAdvice`. Routing itself is no longer the gap. |
| Validation | [go-playground/validator](https://github.com/go-playground/validator) | Struct tags. Not Bean Validation: no groups, no constraint composition, no method validation. |
| JSON | `encoding/json` now on the v2 engine; `encoding/json/v2` for stricter behaviour (VERIFIED, section 4). [sonic](https://github.com/bytedance/sonic), [goccy/go-json](https://github.com/goccy/go-json) | No Jackson polymorphic typing, custom serializer graph, or JavaBean names. v2 rejects invalid UTF-8 and duplicate keys; the v1 API does not. |
| ORM / JPA | [GORM](https://gorm.io/), [ent](https://entgo.io/), [bun](https://github.com/uptrace/bun), [sqlc](https://sqlc.dev/), [sqlx](https://github.com/jmoiron/sqlx), [pgx](https://github.com/jackc/pgx) | None is a persistence context. No dirty checking, lazy proxies, or flush ordering. sqlc and pgx are the faithful mapping: explicit SQL. |
| Transactions | `database/sql` `Tx`, passed by the caller | No `@Transactional` proxy. Self-invocation, `REQUIRES_NEW`, and rollback rules have nothing to map to. |
| Migrations | [golang-migrate](https://github.com/golang-migrate/migrate), [goose](https://github.com/pressly/goose), [Atlas](https://atlasgo.io/) | Not Flyway or Liquibase. Java migrations and their checksum history stay on the Java tool, often pointed at the same database. |
| Security | [x/oauth2](https://pkg.go.dev/golang.org/x/oauth2), [go-oidc](https://github.com/coreos/go-oidc), [golang-jwt](https://github.com/golang-jwt/jwt), [casbin](https://casbin.org/) | No `SecurityFilterChain`, no `@PreAuthorize` SpEL, no `SecurityContextHolder`. There is no goroutine-local to hang one on (section 4). casbin is a policy engine. |
| Kafka | [franz-go](https://github.com/twmb/franz-go) (pure Go, claims Kafka 0.8 through 4.4+, transactions, KIP-848; commits through Oct 2026, EXCERPT). Sarama: the OpenTelemetry collector removed its Sarama producer on 9 Jan 2026 after promoting franz-go, EXCERPT [issue 44565](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/44565). [confluent-kafka-go](https://github.com/confluentinc/confluent-kafka-go) is cgo over librdkafka. | No `@KafkaListener`, no Spring ack modes. franz-go is the client to target. |
| RabbitMQ | [amqp091-go](https://github.com/rabbitmq/amqp091-go) | AMQP 0-9-1. Not Spring AMQP’s listener containers. |
| JMS | None | No equivalent. |
| Scheduling | [robfig/cron](https://github.com/robfig/cron) | In-process only. Quartz clustering, JDBC job store, and misfire rules are absent. Distributed work is a queue ([asynq](https://github.com/hibiken/asynq), [river](https://github.com/riverqueue/river)) or a Kubernetes CronJob. |
| Caching | [ristretto](https://github.com/dgraph-io/ristretto), [go-redis](https://github.com/redis/go-redis) | No `@Cacheable`. |
| Config / profiles | [viper](https://github.com/spf13/viper), [koanf](https://github.com/knadh/koanf) | No `@ConfigurationProperties` relaxed binding. Profiles are a convention. |
| Actuator | [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/), [client_golang](https://github.com/prometheus/client_golang), `net/http/pprof` | No `/actuator` tree. You assemble health, metrics, and traces. pprof plus the 1.27 goroutine-leak profile is a different, stronger process view. |
| Spring Cloud | Kubernetes, Consul, or etcd for discovery and config. Envoy or Traefik as the gateway. [gobreaker](https://github.com/sony/gobreaker), [failsafe-go](https://failsafe-go.dev/), [backoff](https://github.com/cenkalti/backoff) | No Gateway filter API, no Config Server, no `@RefreshScope`, no Eureka. |
| Batch | asynq, river, [Temporal](https://temporal.io/) | No Spring Batch job repository, chunk steps, or restart metadata. |
| GraphQL | [gqlgen](https://github.com/99designs/gqlgen) | Schema-first codegen. Not annotation Spring GraphQL. |
| gRPC | [google.golang.org/grpc](https://pkg.go.dev/google.golang.org/grpc) | The closest semantic match on this list. Interceptors are not Spring advice. |
| WebSocket | [coder/websocket](https://github.com/coder/websocket), maintained. gorilla/websocket last release v1.5.3 on 14 Jun 2024; an open issue on 24 Mar 2026 asks again whether it is unmaintained, EXCERPT [issue 1016](https://github.com/gorilla/websocket/issues/1016). | Raw WebSocket. No STOMP or SockJS. |
| Templates | `html/template`. [templ](https://github.com/a-h/templ) is a different model. | Not Thymeleaf. No dialects, no natural templates. |
| HTTP clients | `net/http`, [resty](https://github.com/go-resty/resty), [go-retryablehttp](https://github.com/hashicorp/go-retryablehttp) | No RestTemplate, WebClient, or Feign. Declarative clients show up inside go-zero and Kratos, not as a standard. |

Spring-shaped Go projects: [go-spring/go-spring](https://github.com/go-spring/go-spring) is an IoC, IDL-first framework, about 1,800 stars on the org page. Release v1.3.0 on 4 May 2026 says development is paused pending outside evaluation. EXCERPT [releases](https://github.com/go-spring/go-spring/releases). It does not implement AOP, JPA, or Spring Cloud. A second tree, [go-spring-projects/go-spring](https://github.com/go-spring-projects/go-spring), describes a reflection container and an `autowired` tag. EXCERPT. Neither is in a state where a Spring Boot app could be retargeted at it.

The frameworks enterprises actually adopt in Go are not Spring clones: gin plus a hand-built `main`, Kratos, go-zero, CloudWeGo Hertz/Kitex, GoFrame. Current release and adoption figures for those four were not opened. RECALLED.

## 3. Running Java from Go

**Jacobin** ([platypusguy/jacobin](https://github.com/platypusguy/jacobin), [jacobin.org](https://jacobin.org/)). README fetched this session. A Go program that interprets Java 21 class files and uses Go’s GC. Stated gaps: no JNI, no JIT, no security manager, no sealed-class checks, weaker verification. It executes every bytecode except `invokedynamic`. Still to do: method handles, inner classes, `invokedynamic`, annotations. The authors say they are not looking for testers. The project site, as of August 2025, reported 1,710 tests and no packaged releases. EXCERPT [jacobin.org](https://jacobin.org/).

A Spring context cannot start on it. Spring and the JDK use `invokedynamic` for lambdas and string concatenation, Netty and Tomcat need JNI, and the container is built on reflection, proxies, and annotations.

**jvm.go** ([zxh0/jvm.go](https://github.com/zxh0/jvm.go)). The README calls it a toy for learning, far from complete, using `rt.jar` and Go’s GC. EXCERPT. Not a Spring host.

No other Go JVM turned up.

**GraalVM native image as a shared library.** The native-image tool builds an executable or a shared library with custom native entry points, under a closed-world assumption: reflection, proxies, JNI, and resources need hints. EXCERPT [GraalVM](https://www.graalvm.org/latest/reference-manual/native-image/). Spring Boot AOT generates those hints and the bean-factory source at build time. EXCERPT [Spring Boot docs](https://docs.spring.io/spring-boot/reference/packaging/native-image/introducing-graalvm-native-images.html). That can run a Spring context, because it is a normal Spring native image. Calling it from Go means cgo into a frozen binary. It is not a place to send a method the transpiler failed on, unless that method was in the closed-world build. No published Go-calls-Spring-native-image system was found. CRaC and native image are unsupported together. EXCERPT [Spring Boot GraalVM wiki](https://github.com/spring-projects/spring-boot/wiki/Spring-Boot-with-GraalVM).

**JNI the other way** (Go loads HotSpot, or HotSpot loads Go) was not re-opened. RECALLED projects include `jnigi` and `go-jni`. A full embedded HotSpot would run Spring and would cost a full JVM, which is the cost the migration is trying to drop. cgo got about 30% cheaper in Go 1.26 and is still a boundary (section 4).

**WebAssembly.** TeaVM and Graal’s wasm output, consumed by wazero, were not opened this session. RECALLED: TeaVM is a Java subset aimed at the browser, and wazero is a pure-Go wasm runtime. Nothing found that runs a Spring context this way.

A bytecode interpreter small enough to embed as a fallback for the untranslatable residue does not exist in a form that can run Spring. The residue has to be rewritten, or the process has to keep a real JVM.

## 4. Go language and runtime, through 1.27

Go 1.26 was released 10 February 2026. VERIFIED [release announcement](https://go.dev/blog/go1.26) and [notes](https://go.dev/doc/go1.26). Go 1.27 was released 19 August 2026. VERIFIED [announcement](https://go.dev/blog/go1.27) and [notes](https://go.dev/doc/go1.27). `pkg.go.dev/plugin` rendered from the go1.27.5 tree. VERIFIED.

| Topic | As of 1.27 | Why it matters for hosting Java | Tag |
|---|---|---|---|
| Generic methods | Allowed on ordinary methods. **Interface methods cannot declare type parameters, and a generic method cannot implement an interface method.** | Java generic methods are erased and live on interfaces. A transpiler still cannot put a type parameter on a Go interface. | VERIFIED |
| Variance, specialization, generic type tests | Not added. | Java wildcards and `List<String>` versus `List<Object>` still have no expression. RECALLED that this was already true; 1.27 did not change it. | RECALLED |
| `new(expr)` and self-referential type constraints | 1.26 | Small. `new(int64(n))` helps optional JSON fields. | VERIFIED |
| Green Tea GC | Default in 1.26. 10–40% less GC overhead on GC-heavy programs; about another 10% on Ice Lake / Zen 4 and newer via vector scans. Opt-out `GOEXPERIMENT=nogreenteagc` was planned to disappear in 1.27. | The 1.27 notes never mention Green Tea, so whether the opt-out survived was not confirmed. The algorithm comment describes batched mark/scan of small objects, not a moving collector. Java’s GC moves objects; Go’s still does not, which keeps cgo pointer rules and object identity stable. | VERIFIED notes; EXCERPT [source comment](https://go.dev/src/runtime/mgcmark_greenteagc.go?m=text) |
| cgo | Baseline call overhead about 30% lower in 1.26. No absolute nanosecond figure in the notes. | Embedding HotSpot or librdkafka stays expensive relative to a call. | VERIFIED |
| Weak pointers, cleanups | `weak` and `runtime.AddCleanup` shipped in 1.24. Cleanups run concurrently since 1.25. `AddCleanup` allows several cleanups, interior pointers, and does not pin an object the way `SetFinalizer` can. | Closer to a phantom-clean action than Java finalizers ever were. Still not prompt, still not a `finally`, and a cleanup must not retain the object. | EXCERPT [Go 1.24 notes](https://go.dev/doc/go1.24), [Go 1.25 notes](https://go.dev/doc/go1.25) |
| Arenas | Not in the 1.26 or 1.27 notes. The arenas experiment was already on indefinite hold; a goroutine-local “memory regions” design was still without a prototype in a December 2026 discussion comment. | There is no request-scoped bump allocator to imitate a Java thread’s young generation. | EXCERPT [discussion 70257](https://github.com/golang/go/discussions/70257) |
| Goroutine-local storage | Proposal for language-level goroutine locals closed as not planned, 6 Nov 2024, restating a decision “made long ago.” A 2025 request that could have been used as GLS was closed the same way. | `ThreadLocal` and `SecurityContextHolder` cannot be emulated. The idiom is an explicit `context.Context`. pprof labels exist and are not a store. | EXCERPT [issue 69478](https://github.com/golang/go/issues/69478), [issue 68785](https://github.com/golang/go/issues/68785) |
| `reflect` | 1.26 adds iterators `Type.Fields`, `Type.Methods`, `Value.Fields`, `Value.Methods`. | `StructOf` and `MakeFunc` can build struct types and function values. They cannot attach methods to a type created at runtime, so no runtime proxy class. RECALLED; the 1.26 iterator addition was verified. | VERIFIED for the iterators |
| `plugin` | Still in the standard library at 1.27.5. Linux, FreeBSD, macOS only. Same toolchain, tags, and dependency sources required or it crashes. The docs tell you to prefer a static binary. | Useless as a plugin host for translated Java modules. | VERIFIED [pkg.go.dev/plugin](https://pkg.go.dev/plugin) |
| JSON | `encoding/json/v2` and `encoding/json/jsontext` are standard in 1.27. v2 rejects invalid UTF-8 and duplicate object names. v1 is implemented by v2; behaviour kept, error text may change; `GOEXPERIMENT=nojsonv2` restores the old code, opt-out expected to go away. Unmarshal “significantly faster,” marshal about the same. | A Java port must not assume v1’s duplicate-key-last-wins once it imports v2. Jackson defaults still differ either way. | VERIFIED |
| Iterators | Range over function, from 1.23. | Usable for Java `Iterator` / streams only as a library convention. RECALLED. | RECALLED |
| `testing/synctest` | 1.27 adds `synctest.Sleep` and `httptest.NewTestServer` on a fake network. | Virtual-time tests for goroutines. Not Java virtual threads, and not structured concurrency. | VERIFIED |
| Structured concurrency | No nursery in the standard library. | `errgroup` remains the library answer. The new tool is the goroutine-leak profile, not a scope. | RECALLED for errgroup |
| Goroutine leaks | Experimental profile in 1.26, generally available in 1.27 (`/debug/pprof/goroutineleak`). Detects goroutines blocked on an unreachable channel, mutex, or `Cond`. Misses leaks held by globals. Contributed by Uber. | Java’s thread dump has no equivalent of this. It does not make panics into exceptions. | VERIFIED |
| SIMD | `simd/archsimd` experimental in 1.26 (amd64). 1.27 revises amd64 and adds arm64 NEON and wasm, plus an experimental portable `simd` package. Both behind `GOEXPERIMENT=simd`. API not stable. | Not the Java Vector API. Hand-written assembly is no longer the only door. | VERIFIED; portable design also EXCERPT [blog, 24 Sep 2026](https://go.dev/blog/simd-experiment) |
| Allocation | 1.27 size-specialized alloc for objects under 80 bytes, up to 30% cheaper on those, about 1% on alloc-heavy programs, about 60 KB of binary. | Marginal next to the JVM-versus-Go RSS gap. | VERIFIED |
| Memory model | Happens-before, documented at go.dev/ref/mem. No `volatile`. `sync.Mutex` is not reentrant. | A Java `synchronized` method that re-enters from the same thread deadlocks if mapped to `Mutex`. Atomics are the volatile stand-in and they are not the same. | RECALLED [memory model](https://go.dev/ref/mem) |
| Panics | `recover` works only in a deferred function. The runtime treats panic as exceptional, not as a control-flow value. | Mapping Java exceptions onto panic/recover loses checked-exception structure and costs a stack unwind. Not re-benchmarked here. | RECALLED |
| Tracebacks | For modules that say `go 1.27`, tracebacks include pprof goroutine labels. `tracebacklabels=0` turns that off. | Closer to a Java thread name, still not a stack of Java frames. | VERIFIED |
| Interpreters and JITs | The Go compiler is ahead-of-time. No JIT in the release notes. | Yaegi interprets a Go subset and is not a JVM. RECALLED [traefik/yaegi](https://github.com/traefik/yaegi). Nothing here executes Java bytecode except the projects in section 3. | RECALLED |

Net for a semantic runtime: 2025–2026 made Go’s GC, cgo, JSON, and cleanup cheaper and more Java-like at the edges. They did not add interface generic methods, variance, thread-locals, reentrant locks, runtime method synthesis, or a moving GC. Those are the features a Spring semantic layer would need.

## 5. Proving a translated service matches

| Tool | State seen this session | What it can prove | Tag |
|---|---|---|---|
| GoReplay | Docs at goreplay.org describe pcap capture and HTTP replay, including shadow to another host. OSS is HTTP; binary protocols and S3 are PRO. | Shadow or replay HTTP. Not Kafka, not SQL, not gRPC unless you terminate it. | EXCERPT [docs](https://goreplay.org/docs/), dated in the index 19 Nov 2026 |
| Diffy / OpenDiffy | A 2026 comparison says twitter/diffy is archived and opendiffy/diffy is published under CC BY-NC-ND, so not usable as ordinary open source. The licence file was not opened. | Response diff of shadowed HTTP. Twitter used the original at scale. No 2024–2026 rewrite result found. | EXCERPT [faun.dev](https://faun.dev/toolbox/diffy-vs-goreplay/) |
| github/scientist | Ruby library for running a candidate beside the original and comparing. RECALLED. Go ports exist; none were opened. | In-process experiment, not a whole-service proof. | RECALLED [github/scientist](https://github.com/github/scientist) |
| Envoy and Istio mirroring | Request mirroring is a core feature. RECALLED. | Live HTTP shadow with production traffic. The operator still has to decide what a diff means. | RECALLED |
| Speedscale | Vendor blog, 30 Nov 2026, compares itself with Keploy on masking captured traffic. Kubernetes-oriented, records outbound calls so they can be mocked. | Replay with mocks. Commercial. | EXCERPT [Speedscale](https://speedscale.com/blog/speedscale-vs-keploy-sensitive-traffic-replay/) |
| Keploy | Described in that same vendor post as record/replay with a sanitizer and `secret.yaml`. Own site not opened. | Open-source capture. | EXCERPT via Speedscale |
| Hoverfly, WireMock | Not re-opened. Both record and stub HTTP. | Contract and stub replay, not a production shadow. | RECALLED |
| Testcontainers | Not re-opened. | A harness can boot the Java service and the Go service against the same database and diff responses. That is a test you write, not a product. | RECALLED |
| Database and Kafka diffs | No tool was opened that is the accepted way to diff two services’ Postgres state or two consumer groups. | A real equivalence harness has to add this. HTTP replay alone cannot see it. | Gap |

Published uses tied to a rewrite: Insider One’s Scala-to-Go port treated real traffic as the test and required byte-for-byte agreement before a piece was done (section 1). croit forwarded production requests from the old process to the new one, domain by domain, and did not name a diff tool. No paper or engineering post was found that took a Spring Boot service through GoReplay, Diffy, or Speedscale and published an agreement rate.

## 6. Commercial modernization, 2024–2026

Everyone sells upgrades, decompositions, or mainframe exits. Nobody’s product is Spring Boot to Go.

| Seller | What they sell | Money | Java to Go? | Tag |
|---|---|---|---|---|
| AWS Transform | Agents for Windows, VMware, and mainframe at no charge. Custom transformation is paid. The pricing page’s own example is a Java language upgrade of about 17,000 lines, about 72 agent-minutes, $2.52. | That example is $0.035 per agent minute. Amazon Q Developer Java upgrades are the older channel; a secondary write-up says the Q IDE plugins end 30 Apr 2027. | No. Java version, SDK, and framework moves. Marketing page claims an internal Amazon result of 10,000+ apps from Java 8 or 11 to 17, 4,500 developer-years, $260M a year. | EXCERPT [pricing](https://aws.amazon.com/transform/pricing/), [transform marketing](https://aws.amazon.com/q/developer/transform/). End date is secondary [better-design.com](https://better-design.com/blog/amazon-q-developer) |
| IBM watsonx Code Assistant | Java version upgrades and WebSphere to Liberty. Marketing line: transform 80% of legacy Java automatically. | Standard plan from about USD 3,000 a month, about 3,000 task prompts, unlimited users; then about USD 2 per extra 20 prompts. On-premises is “talk to us.” | No. | EXCERPT [pricing](https://www.ibm.com/products/watsonx-code-assistant/pricing), [Java use case](https://www.ibm.com/products/watsonx-code-assistant/java-modernization) |
| Moderne | OpenRewrite at enterprise scale: framework upgrades, security fixes. A Fortune 50 retailer case (8 Oct 2026) is 3,500+ repos to Spring Boot 3 and 4,000+ to Java 17, about 20 million lines, staying on Spring. | Series B $30M on 11 Feb 2025, led by Acrew. TechCrunch says about $20M raised before that. PitchBook lists a $15M Series A (7 Feb 2023) and a $4.7M seed. | No. OpenRewrite is also what Allegro and Amazon’s Java upgrade tooling sit on. | EXCERPT [TechCrunch](https://techcrunch.com/2025/02/11/moderne-raises-30m-to-solve-technical-debt-across-complex-codebases/), [Moderne](https://www.moderne.ai/press/moderne-secures-30m-to-drive-billions-in-enterprise-code-modernization-savings), [retailer case](https://moderne.ai/case-study/global-retailer-accelerates-spring-boot-migrations-at-massive-scale) |
| vFunction | Architectural observability and splitting Java monoliths into services. Still Java. | Seed $12.2M announced Feb 2021; Series A $26M on 22 Feb 2022; aggregators say $38.2M total. Latest named event is the AWS ISV programme, Mar 2025, not new equity. | No. | EXCERPT [VentureBeat](https://venturebeat.com/ai/vfunction-exits-stealth-to-transform-monolithic-enterprise-apps-into-cloud-native-microservices), [PitchBook](https://pitchbook.com/profiles/company/183517-30) |
| Mechanical Orchard | Imogen rewrites mainframe behaviour into cloud code and checks it against production data. July 2026 release integrates AWS Transform. Customers described as banks, insurers, retailers. | Series A $24M, 7 Feb 2024, Emergence. Series B $50M, 6 Aug 2024, GV. TechCrunch: $74M total at the Series B. The about page later says more than $84M. | No. COBOL and mainframe, not Spring to Go. Thoughtworks has a partnership. | VERIFIED-by-excerpt [TechCrunch](https://techcrunch.com/2024/08/07/mechanical-orchard-led-by-ex-pivotal-ceo-scores-50-million-round-led-by-alphabets-gv/), [Series B post](https://www.mechanical-orchard.com/insights/mechanical-orchard-secures-50-million-to-safely-transition-large-organizations-off-risky-legacy-software), [about](https://www.mechanical-orchard.com/about-us) |
| Grit | AI migrations, originally JavaScript and TypeScript dependency and framework upgrades. $7M seed, Founders Fund and Abstract. | Acquired by Honeycomb on 10 Apr 2025. Standalone product to be folded into instrumentation. | No. | EXCERPT [Honeycomb](https://www.honeycomb.io/blog/honeycomb-acquires-grit-and-expands-leadership-team-to-accelerate-customer-value-and-enterprise), [X](https://x.com/gritdotio/status/1910390071145930994) |
| Thoughtworks CodeConcise and AI/works | CodeConcise is an internal knowledge-graph-plus-LLM reader for legacy code, shown at XConf Europe 2025. AI/works launched 20 Jan 2026: specs from legacy code, then agentic regeneration. A Sept 2026 article describes JCL batch to Python and Db2 to Postgres, with Mechanical Orchard, claimed as five months against an 18-month plan. | Services, not a priced SKU. | No Java-to-Go offer found. | EXCERPT [AI/works launch](https://www.thoughtworks.com/about-us/news/2026/ai-works-heralds-new-era-of-agile-and-next-generation-software-development), [AWS article](https://www.thoughtworks.com/insights/articles/thoughtworks-combines-ai-works-with-aws-transform-to-modernize-legacy-systems-for-the-ai-era) |
| Google, Microsoft | No Java-to-Go product found. GitHub Copilot “app modernization” appears in secondary comparisons as Java and .NET upgrades. Microsoft’s docs were not opened. | — | No. | Gap |

Market-size figures are for application-modernization **services**, and the analysts do not agree. They are not a Java-to-Go software market.

| Source | 2025 | 2026 | Later | CAGR |
|---|---|---|---|---|
| Future Market Insights, page updated 2 Dec 2026 | $21.90B | $24.35B | $68.90B by 2036 | 11.0% |
| MarketsandMarkets, listed 29 Oct 2025 | $22.67B | — | $51.45B by 2031 | 14.6% |
| Worldmetrics citing Grand View, 3 Dec 2026 | — | $28.3B | $83.5B by 2033 | 16.7% |

EXCERPT [FMI](https://www.futuremarketinsights.com/reports/application-modernization-services-market), [MarketsandMarkets listing](https://www.marketresearch.com/MarketsandMarkets-v3719/Application-Modernization-Services-Service-Type-42725241/), [Worldmetrics](https://worldmetrics.org/code-modernization-industry-statistics/). Mechanical Orchard’s own “$66 billion” addressable market and “71% of the Fortune 500 still on mainframes” are their Series A wording, not one of these series.

## Gaps

Searched and not found, or found and rejected:

* A named company that rewrote a production Spring Boot system to Go and published memory, CPU, and cost with a method. croit is Kotlin and a dev-cluster measurement. AmEx is a 2019 bake-off of one new service.
* A sourced Go-to-Java reversal. A pythonlib.ru article claiming Uber moved payments from Go to Java and Netflix moved recommendations from Python to Java 21 has no primary source and contradicts Uber’s own posts. Rejected.
* The johal.in cluster (April–May 2026): Spotify moving 100,427 Java 17 services to Go 1.25, an Uber 500k-line billing rewrite, “Acme Retail,” and a tool called `go/java-interop`. Invented precision, anonymous or impossible protagonists. Rejected. Same treatment for codism.io’s “38 enterprise migrations” and The Editorial’s Spring-versus-Quarkus tables.
* A global census of Spring Boot applications. Datadog’s 71% is the best production share, and it is a customer sample.
* A current TechEmpower round opened and compared. Not fetched.
* gillius.org opened directly. Only via HighCircl’s summary.
* Whether `GOEXPERIMENT=nogreenteagc` still exists in Go 1.27.
* Absolute cgo nanoseconds after the 1.26 change.
* TeaVM, Graal wasm, wazero, jnigi, and yaegi re-opened this session.
* A Go JVM other than jacobin and the toy jvm.go.
* Anyone running a Spring context inside a Go process without a real JVM or a Graal native image.
* A Java-to-Go startup or SKU at AWS, Google, Microsoft, IBM, Moderne, vFunction, Mechanical Orchard, Grit, or Thoughtworks. “Morph” did not resolve to a product.
* Pricing for vFunction, Mechanical Orchard, or Moderne beyond funding rounds.
* An accepted tool, with a published rewrite result, for diffing database state or Kafka consumer output between a Java service and a Go port.
