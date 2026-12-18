# rt/telemetry: the OpenTelemetry starter's WebMvc6 server span (🎯T44)

The OpenTelemetry Spring Boot starter's `SpringWebMvc6InstrumentationAutoConfiguration`
registers `WebMvcTelemetryProducingFilter` on every servlet request. This
pack is the Go model of that filter and of the SDK behind it, so a
converted service keeps its server tracing and `jago try` no longer names the
provider as unsupported.

**Pinned to the starter 2.33.0 (filter jar `opentelemetry-spring-webmvc-6.0-2.33.0-alpha`,
SDK 1.67.0, Spring Boot 4.2).** `jago try` admits the provider only with those
jars; another version is named ("modeled only against starter 2.33.0"), because
the model is held to the JVM at that version only.

## What is modelled

| Starter behaviour | Where |
|---|---|
| span name `METHOD route` (`METHOD` alone when no mapping matched; `HTTP` for a method outside the standard set, with `http.request.method=_OTHER`, `http.request.method_original`) | `server.go` |
| kind SERVER; scope `io.opentelemetry.spring-webmvc-6.0` `2.33.0-alpha` | `telemetry.go` |
| `http.request.method`, `url.scheme`, `url.path`, `url.query` (only when a query is present), `user_agent.original`, `network.protocol.version`, `server.address/port`, `client.address`, `network.peer.address/port`, `http.response.status_code`, `http.route` (context path + the matched template; absent for 404/405/OPTIONS), `error.type` (the status string, for ≥ 500) | `server.go` |
| status ERROR for ≥ 500 and for an exception (no description); 4xx stays UNSET; an exception that escaped with status 200 is reported as 500 | `server.go`, `webotel` |
| exception event: the servlet container's wrapper `jakarta.servlet.ServletException: Request processing failed: <toString>` | `webotel` |
| `Forwarded` and `X-Forwarded-*` parsing, including the JVM's quirks (`Host` split at the first colon, IPv6 brackets) | `server.go` |
| W3C `traceparent`/`tracestate` (and `baggage`) extraction; sampler `parentbased_always_on` by default, so an unsampled parent is not recorded | `telemetry.go` |
| filter order `HIGHEST_PRECEDENCE+1` (-2147483647): outside the security chain, inside `CharacterEncodingFilter`; error dispatches are skipped (OncePerRequestFilter) | `webotel`, `rt/web/webjava` `Registration.Order` |
| resource: `service.name` (otel.service.name > service.name in otel.resource.attributes > spring.application.name > `unknown_service:java`), `otel.resource.attributes`, `telemetry.distro.*` | `settings.go` |
| OTLP/HTTP protobuf export through a batch span processor | `telemetry.go` |
| switches: `otel.sdk.disabled`, `otel.instrumentation.spring-webmvc.enabled`, `otel.instrumentation.common.default-enabled` | `settings.go` |

Properties are read only through `rt/config` (`env.Get`, `env.Sub`) in the
generated service and through `ix.Property`/`ix.PropertyTree` in `jago try`.

## What is refused, by name

Every property under `otel.` that is not in `properties.go`'s table stops the
service from starting ("telemetry: not implemented: otel.…") and is named by
`jago try` before the build. Notably: samplers other than always_on/off,
traceidratio and the parentbased forms; exporters other than `otlp` and `none`;
propagators other than tracecontext, baggage and none (no b3, jaeger, xray);
OTLP over gRPC; captured request/response headers; span limits; the
experimental and javaagent properties. Metrics and logs settings are harmless
(they cannot change a server span) and are accepted.

## Tolerated differences from the JVM recording

`oracle.Tolerated` is the list; nothing else may differ.

| Field | Reason |
|---|---|
| duration | wall clock |
| trace id (new trace), span id | random on both sides |
| `network.peer.port` | the client's ephemeral port; compared as a positive integer |
| `exception.stacktrace` | the JVM's frames have no counterpart; compared as present |
| resource `host.*`, `os.*`, `process.*` | the machine and process the recording was made on |
| resource `telemetry.sdk.language`, `telemetry.sdk.version` | the SDK is the Go one, by design |
| resource `service.instance.id` | random UUID on both sides |

## Oracle

`testdata/Witness.java` is a Spring Boot application with the public starter
on its class path and an in-process exporter. `cmd/jago` `TestServerSpansAgainstJVM`
(needs `JAGO_OTEL_FIXTURE_CLASSPATH`, the resolved starter fixture class path)
boots it under 12 property profiles and sends ~60 raw requests (200, 404, 405,
500 thrown, 503, 418, path variable, query string, incoming `traceparent`,
forwarded headers, filters ahead of and behind the telemetry filter) and
compares the exported spans with `testdata/jvm-server-spans.json`;
`JAGO_RECORD_OTEL=1` re-records it. `rt/web/webotel`
`TestServerSpansAgainstRecording` replays the recording against a real
`web.App` with no JVM, so it runs in every gate.

## Not covered

* The span's context is not exposed to application code (no `Span.current()`
  equivalent, no MDC trace ids); an application reading it is not modelled.
* Tomcat-level rejections (malformed escapes, encoded slashes) produce no span
  on the JVM, and none here, but the Go server's own rejection set is `rt/web`'s.
* A handler that sets a non-200 status and then throws: the JVM's value is
  unrecorded, the model reports 500.
* Other instrumentations of the starter (JDBC, RestTemplate, WebFlux, …) are
  other providers, still named unsupported.
