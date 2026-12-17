// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"sort"
	"strings"
)

// Configuration properties are default-deny. Every property that the
// auto-configuration behind this pack binds (properties_table.go, from
// the spring-configuration-metadata.json of the Boot jars of each line)
// is in exactly one of three sets:
//
//   - honoured: the pack implements it and a recording from real Spring
//     (a recorder profile that sets it) shows the effect;
//   - harmless: it cannot change what a converted operation answers,
//     for the one-line reason given;
//   - refused: setting it to anything but Spring's default stops the
//     application from starting, naming the property.
//
// TestEveryBindablePropertyIsClassified fails when a property of either
// line is in none of them.
type propClass int

const (
	classHonoured propClass = iota + 1
	classHarmless
	classRefused
)

func (c propClass) String() string {
	switch c {
	case classHonoured:
		return "honoured"
	case classHarmless:
		return "harmless"
	}
	return "refused"
}

type bindableProperty struct {
	typ, def, deprecation string
}

// propRule classifies a property name: match is the exact name, or a
// prefix when it ends in ".".
type propRule struct {
	match string
	// lines restricts the rule to Boot lines ("3.5", "4.0"); empty for both.
	lines []string
	class propClass
	// why is the reason: for a harmless property, why it cannot change
	// an answer; for a refused one, what the pack does not implement;
	// for an honoured one, how it is held to Spring.
	why string
	// evidence is, for an honoured property, the recorder profile whose
	// properties file sets it, and baseline the profile that sets
	// nothing and answers the same requests: the recorded effect is that
	// they differ (TestHonouredPropertiesHaveEffect). For a spring.jackson
	// property the effect is in what the witness records of the
	// application's own mapper and what Jackson does with the inputs of
	// rt/json's property-effects.txt.
	evidence string
	baseline string
}

func (r *propRule) appliesTo(line string) bool {
	if len(r.lines) == 0 {
		return true
	}
	for _, l := range r.lines {
		if l == line {
			return true
		}
	}
	return false
}

var (
	both  []string
	boot3 = []string{"3.5"}
	boot4 = []string{"4.0", "4.1", "4.2"}
)

// propertyRules are tried in order; the first that matches decides.
var propertyRules = []propRule{
	// ---- honoured, each with a recording that shows its effect
	{match: "server.port", class: classHonoured, evidence: "listener", baseline: "listener", why: "where the server listens: the port (0: any free port). Held by whoever opens the listener, web.ListenAddress; recorded in the listener probes (testdata/fixtures/boot-*/listener/probes.txt)"},
	{match: "server.address", class: classHonoured, evidence: "listener", baseline: "listener", why: "which address the server listens on, none meaning every address. Held by whoever opens the listener, web.ListenAddress; recorded in the listener probes"},
	{match: "server.servlet.context-path", class: classHonoured, evidence: "pilot", baseline: "hp-base", why: "the context path; the bare path redirects, other paths are Tomcat's 404"},
	{match: "spring.mvc.problemdetails.enabled", class: classHonoured, evidence: "problem", baseline: "default", why: "ProblemDetailsExceptionHandler"},
	{match: "server.error.include-message", lines: boot3, class: classHonoured, evidence: "hp-error-message", baseline: "hp-base", why: "Boot's error body"},
	{match: "server.error.include-binding-errors", lines: boot3, class: classHonoured, evidence: "hp-error-binding", baseline: "hp-base", why: "Boot's error body"},
	{match: "server.error.include-exception", lines: boot3, class: classHonoured, evidence: "hp-error-exception", baseline: "hp-base", why: "Boot's error body"},
	{match: "server.error.include-path", lines: boot3, class: classHonoured, evidence: "hp-error-include-path", baseline: "hp-base", why: "Boot's error body"},
	{match: "server.error.path", lines: boot3, class: classHonoured, evidence: "hp-error-path", baseline: "hp-base", why: "where the error page is dispatched"},
	{match: "server.error.whitelabel.enabled", lines: boot3, class: classRefused, why: "without the whitelabel page an HTML error is the view \"error\", which Spring does not find (404, no body: recorded in the whitelabel profile); view resolution is not implemented"},
	{match: "spring.web.error.include-message", lines: boot4, class: classHonoured, evidence: "hp-error-message", baseline: "hp-base", why: "Boot's error body"},
	{match: "spring.web.error.include-binding-errors", lines: boot4, class: classHonoured, evidence: "hp-error-binding", baseline: "hp-base", why: "Boot's error body"},
	{match: "spring.web.error.include-exception", lines: boot4, class: classHonoured, evidence: "hp-error-exception", baseline: "hp-base", why: "Boot's error body"},
	{match: "spring.web.error.include-path", lines: boot4, class: classHonoured, evidence: "hp-error-include-path", baseline: "hp-base", why: "Boot's error body"},
	{match: "spring.web.error.path", lines: boot4, class: classHonoured, evidence: "hp-error-path", baseline: "hp-base", why: "where the error page is dispatched"},
	{match: "spring.web.error.whitelabel.enabled", lines: boot4, class: classRefused, why: "without the whitelabel page an HTML error is the view \"error\", which Spring does not find (404, no body: recorded in the whitelabel profile); view resolution is not implemented"},
	{match: "server.max-http-request-header-size", class: classHonoured, evidence: "headerlimit", baseline: "hp-base", why: "Tomcat's limit on the request line and headers, 400 past it"},
	{match: "server.servlet.session.timeout", class: classHonoured, evidence: "session-timeout", baseline: "session", why: "getMaxInactiveInterval, and the session's expiry (recorded: the interval; the expiry is Tomcat's StandardSession.isValid, tested with a clock)"},
	{match: "server.servlet.session.cookie.name", class: classHonoured, evidence: "session-name", baseline: "session", why: "the session cookie's name"},
	{match: "server.servlet.session.cookie.domain", class: classHonoured, evidence: "session-domain", baseline: "session", why: "the session cookie's Domain"},
	{match: "server.servlet.session.cookie.path", class: classHonoured, evidence: "session-path", baseline: "session", why: "the session cookie's Path"},
	{match: "server.servlet.session.cookie.secure", class: classHonoured, evidence: "session-secure", baseline: "session", why: "the session cookie's Secure"},
	{match: "server.servlet.session.cookie.http-only", class: classHonoured, evidence: "session-httponly", baseline: "session", why: "the session cookie's HttpOnly"},
	{match: "server.servlet.session.cookie.max-age", class: classHonoured, evidence: "session-maxage", baseline: "session", why: "the session cookie's Max-Age and Expires"},
	{match: "server.servlet.session.cookie.partitioned", lines: boot3, class: classHonoured, evidence: "session-partitioned", baseline: "session", why: "Partitioned on Tomcat 10.1 (Tomcat 11 of Boot 4.0 writes none; Boot 4.1 and 4.2 write it again: recorded on each line)"},
	{match: "server.servlet.session.cookie.partitioned", lines: []string{"4.0"}, class: classHarmless, why: "Tomcat 11 of Boot 4.0 writes no Partitioned attribute (recorded: session-partitioned answers as session); the Boot 4.1 and 4.2 lines, which do, are held to their recordings"},
	{match: "server.servlet.session.cookie.partitioned", lines: []string{"4.1", "4.2"}, class: classHonoured, evidence: "session-partitioned", baseline: "session", why: "Partitioned, which Tomcat 11.0.27 of Boot 4.1 and 4.2 writes again (Boot 4.0's Tomcat 11.0.15 did not)"},
	{match: "server.tomcat.use-relative-redirects", lines: []string{"4.2"}, class: classHonoured, evidence: "session-absolute", baseline: "session", why: "relative redirects are Boot 4.2's default: setting false makes sendRedirect absolute"},
	{match: "server.tomcat.use-relative-redirects", lines: []string{"3.5", "4.0", "4.1"}, class: classHonoured, evidence: "session-relative", baseline: "session", why: "sendRedirect leaves its location as given (true) or makes it absolute (false)"},

	// The JSON mapper's own configuration reaches the pack through the
	// witness, which reads the application's ObjectMapper after startup
	// and records every feature, the date format, the time zone, the
	// inclusion, the naming strategy and what each type's serializer and
	// deserializer is; rt/json refuses by name a setting it does not
	// implement (rt/json/README.md, "What fails loudly"). Each name below
	// has a recorder profile (jp-*) that sets it alone, beside the
	// baseline jp-base, over the inputs of rt/json's property-effects.txt.
	{match: "spring.jackson.date-format", class: classHonoured, evidence: "jp-date-format", baseline: "jp-base", why: "the mapper's date format, read through the witness"},
	{match: "spring.jackson.time-zone", class: classHonoured, evidence: "jp-time-zone", baseline: "jp-base", why: "the mapper's time zone, read through the witness"},
	{match: "spring.jackson.locale", class: classHonoured, evidence: "jp-locale", baseline: "jp-base", why: "the mapper's locale, read through the witness"},
	{match: "spring.jackson.default-property-inclusion", class: classHonoured, evidence: "jp-inclusion", baseline: "jp-base", why: "the default property inclusion, read through the witness"},
	{match: "spring.jackson.property-naming-strategy", class: classHonoured, evidence: "jp-naming", baseline: "jp-base", why: "the naming strategy, read through the witness"},
	{match: "spring.jackson.serialization", class: classHonoured, evidence: "jp-serialization", baseline: "jp-base", why: "SerializationFeature settings, read through the witness"},
	{match: "spring.jackson.deserialization", class: classHonoured, evidence: "jp-deserialization", baseline: "jp-base", why: "DeserializationFeature settings, read through the witness"},
	{match: "spring.jackson.mapper", class: classHonoured, evidence: "jp-mapper", baseline: "jp-base", why: "MapperFeature settings, read through the witness"},
	{match: "spring.jackson.visibility", class: classHonoured, evidence: "jp-visibility", baseline: "jp-base", why: "property visibility, read through the witness"},
	{match: "spring.jackson.default-leniency", class: classHonoured, evidence: "jp-leniency", baseline: "jp-base", why: "the default leniency, read through the witness"},
	{match: "spring.jackson.constructor-detector", lines: boot3, class: classHonoured, evidence: "jp-ctor", baseline: "jp-base", why: "how a constructor is chosen as a creator, read through the witness"},
	{match: "spring.jackson.constructor-detector", lines: boot4, class: classRefused, why: "Jackson 3's constructor detection: no effect of the setting was recorded (jp-ctor answers as jp-base)"},
	{match: "spring.jackson.datatype.enum", class: classHonoured, evidence: "jp-enum", baseline: "jp-base", why: "EnumFeature settings, read through the witness"},
	{match: "spring.jackson.datatype.json-node", class: classRefused, why: "JsonNodeFeature settings change how a JsonNode is written and read; JsonNode is not implemented, and no effect on the recorded types was seen (jp-json-node answers as jp-base)"},
	{match: "spring.jackson.generator", lines: boot3, class: classHonoured, evidence: "jp-generator", baseline: "jp-base", why: "JsonGenerator.Feature settings, read through the witness"},
	{match: "spring.jackson.parser", lines: boot3, class: classHonoured, evidence: "jp-parser", baseline: "jp-base", why: "JsonParser.Feature settings, read through the witness"},
	{match: "spring.jackson.datatype.datetime", lines: boot4, class: classHonoured, evidence: "jp-datetime", baseline: "jp-base", why: "DateTimeFeature settings, read through the witness"},
	{match: "spring.jackson.json.read", lines: boot4, class: classRefused, why: "JsonReadFeature settings change what the parser accepts, and the witness does not record them (jp-json-read: the dump is the baseline's)"},
	{match: "spring.jackson.json.write", lines: boot4, class: classRefused, why: "JsonWriteFeature settings change what is written, and the pack does not model them: a recorded case where Jackson reads what the pack could not"},
	{match: "spring.jackson.use-jackson2-defaults", lines: boot4, class: classHonoured, evidence: "jp-jackson2", baseline: "jp-base", why: "Jackson 2's defaults for the mapper, read through the witness"},
	{match: "spring.jackson.find-and-add-modules", lines: boot4, class: classRefused, why: "turning module discovery off is reproduced only if the recorded mapper shows it (jp-modules answers as jp-base on this class path)"},
	{match: "spring.jackson.xml.", lines: boot4, class: classHarmless, why: "configures the XML mapper, which no converted operation uses (XML is refused); the JSON mapper's witness is unchanged (recorded: jp-other-mappers)"},
	{match: "spring.jackson.cbor.", lines: boot4, class: classHarmless, why: "configures the CBOR mapper, which no converted operation uses; the JSON mapper's witness is unchanged (recorded: jp-other-mappers)"},
	{match: "spring.jackson.", class: classRefused, why: "a Jackson setting this pack has no recording of"},

	// ---- refused although they sound harmless: they change an answer
	{match: "server.compression.enabled", class: classRefused, why: "response compression (Tomcat gzips a response and adds Vary: accept-encoding; recorded in the compress profile) is not implemented"},
	{match: "server.compression.", class: classHarmless, why: "inert while server.compression.enabled, which is refused, is false"},
	{match: "server.servlet.encoding.", class: classRefused, why: "a response and request character encoding other than UTF-8, or forcing it (recorded in the latin profile), is not implemented"},
	{match: "spring.servlet.encoding.", class: classRefused, why: "a response and request character encoding other than UTF-8, or forcing it, is not implemented"},
	{match: "spring.http.encoding.", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "server.tomcat.max-http-form-post-size", class: classRefused, why: "Tomcat's limit on a form body (2MB by default) is reproduced only at its default"},
	{match: "server.tomcat.max-swallow-size", class: classRefused, why: "Tomcat's limit on a body a handler leaves unread is reproduced only at its default"},
	{match: "server.tomcat.max-parameter-count", class: classRefused, why: "Tomcat's limit on request parameters is reproduced only at its default"},
	{match: "server.tomcat.max-http-response-header-size", class: classRefused, why: "Tomcat's limit on response headers is reproduced only at its default"},
	{match: "server.tomcat.uri-encoding", class: classRefused, why: "request paths and queries are decoded as UTF-8"},
	{match: "server.tomcat.relaxed-", class: classRefused, why: "Tomcat's rules for which characters a request target may carry are reproduced only at their default"},
	{match: "server.tomcat.redirect-context-root", class: classRefused, why: "the redirect of the bare context path is reproduced only when it is on"},
	{match: "server.tomcat.remoteip.", class: classRefused, why: "the remote address, scheme and port a proxy's headers would set are not implemented"},
	{match: "server.tomcat.max-part-", class: classHarmless, why: "limits of multipart parsing; multipart requests are refused (answered 501 or proxied)"},
	{match: "server.tomcat.accesslog.", class: classHarmless, why: "writes an access log; no response changes"},
	{match: "server.tomcat.threads.", class: classRefused, why: "thread pool sizing: how many requests the container serves at once, and how many threads it creates at start (recorded: min-spare=100000 stops Spring with an OutOfMemoryError that depends on the machine); Go's server has no such pool"},
	{match: "server.tomcat.mbeanregistry.", class: classHarmless, why: "JMX registration of the container"},
	{match: "server.tomcat.resource.", class: classHarmless, why: "cache of Tomcat's static resource lookups; static resources are not served"},
	{match: "server.tomcat.accept-count", class: classRefused, why: "length of the connection backlog: what a client sees when the container is full (recorded with the threads and connections settings)"},
	{match: "server.tomcat.max-connections", class: classRefused, why: "how many connections the container accepts at once: recorded, max-connections=1 left a second connection unanswered while the first sat idle on keep-alive"},
	{match: "server.tomcat.connection-timeout", class: classRefused, why: "Tomcat drops a connection that is silent while a request is read; the generated server's connections have no such timeout, and the proxy forwards a stalled service's silence as it comes"},
	{match: "server.tomcat.keep-alive-timeout", class: classRefused, why: "Tomcat drops an idle keep-alive connection after this; the generated server's connections have no such timeout"},
	{match: "server.tomcat.max-keep-alive-requests", class: classRefused, why: "Tomcat ends a connection after this many requests (Connection: close on the last); the generated server's connections have no such limit"},
	{match: "server.tomcat.processor-cache", class: classHarmless, why: "reuse of request processors"},
	{match: "server.tomcat.background-processor-delay", class: classHarmless, why: "the container's housekeeping interval"},
	{match: "server.tomcat.use-apr", class: classRefused, why: "native connector selection: \"always\" stops Spring when the APR library is not installed (recorded: harmless-3-r1), so only the values that start anywhere (never, when-available) are accepted"},
	{match: "server.tomcat.basedir", class: classHarmless, why: "the container's scratch directory"},
	{match: "server.tomcat.additional-tld-skip-patterns", class: classHarmless, why: "JSP tag library scanning"},
	{match: "server.tomcat.", class: classRefused, why: "a Tomcat setting this pack does not reproduce"},
	{match: "server.jetty.", class: classRefused, why: "configures Jetty; this pack reproduces Tomcat"},
	{match: "server.undertow.", class: classRefused, why: "configures Undertow; this pack reproduces Tomcat"},
	{match: "server.netty.", class: classRefused, why: "configures Netty, the reactive server; this pack reproduces Tomcat"},
	{match: "server.reactive.", class: classRefused, why: "configures the reactive web stack; this pack reproduces Spring MVC"},
	{match: "server.ssl.", class: classRefused, why: "TLS is not terminated by the generated server"},
	{match: "server.http2.", class: classRefused, why: "HTTP/2 is not negotiated by the generated server"},
	{match: "server.server-header", class: classRefused, why: "the Server response header is not written"},
	{match: "server.forward-headers-strategy", class: classRefused, why: "X-Forwarded-* headers are honoured only for the framework strategy off (the native strategy is implemented in Config.ForwardHeaders but not recorded)"},
	{match: "server.use-forward-headers", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "server.servlet.path", class: classRefused, why: "the dispatcher servlet is mapped at /"},
	{match: "server.servlet.session.cookie.same-site", class: classRefused, why: "the SameSite attribute of the session cookie (recorded in the session-samesite profile) is not implemented"},
	{match: "server.servlet.session.cookie.comment", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "server.servlet.session.tracking-modes", class: classRefused, why: "only the cookie tracking mode is implemented (URL rewriting and SSL session ids are not)"},
	{match: "server.servlet.session.persistent", class: classRefused, why: "sessions are not persisted across restarts"},
	{match: "server.servlet.session.store-dir", class: classRefused, why: "sessions are not persisted across restarts"},
	{match: "server.servlet.session.", class: classRefused, why: "a session setting this pack does not reproduce"},
	{match: "server.servlet.context-parameters", class: classRefused, why: "servlet context parameters are not modelled"},
	{match: "server.servlet.register-default-servlet", class: classRefused, why: "Tomcat's default servlet would serve static files"},
	{match: "server.servlet.jsp.", class: classHarmless, why: "configures the JSP servlet; view resolution, which JSPs need, is refused"},
	{match: "server.servlet.application-display-name", class: classHarmless, why: "the servlet context's display name"},
	{match: "server.shutdown", class: classHarmless, why: "how the process stops, not what it answers"},
	{match: "server.connection-timeout", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "server.max-http-header-size", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it; server.max-http-request-header-size replaced it"},
	{match: "server.max-http-post-size", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "server.error.include-stacktrace", lines: boot3, class: classRefused, why: "a stack trace in Boot's error body is not implemented"},
	{match: "server.error.", class: classHarmless, why: "Boot 4 no longer binds server.error.* (deprecation level error): the binder ignores it"},
	{match: "server.", class: classRefused, why: "a server setting this pack does not reproduce"},

	{match: "spring.mvc.converters.preferred-json-mapper", class: classRefused, why: "only Jackson is implemented"},
	{match: "spring.http.converters.preferred-json-mapper", class: classRefused, why: "only Jackson is implemented"},
	{match: "spring.http.converters.string-encoding-charset", class: classRefused, why: "String bodies are written as UTF-8"},
	{match: "spring.http.client.factory", class: classRefused, why: "selects the HTTP client library; Spring stops at startup when the library is not on the class path (recorded: HTTP_COMPONENTS, JETTY, REACTOR), which only the application's own class path decides, so only the JDK's own clients (simple, jdk) are accepted"},
	{match: "spring.http.reactiveclient.connector", class: classRefused, why: "selects the reactive client library; Spring stops at startup when it is not on the class path (recorded: REACTOR, JETTY, HTTP_COMPONENTS), so only jdk is accepted"},
	{match: "spring.http.client.", class: classHarmless, why: "configures outgoing HTTP clients, which no converted operation can create without a model entry"},
	{match: "spring.http.reactiveclient.", class: classHarmless, why: "configures outgoing reactive HTTP clients"},
	{match: "spring.http.codecs.", class: classHarmless, why: "configures the reactive codecs; a Spring MVC application does not use them"},
	{match: "spring.http.log-request-details", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.http.", class: classRefused, why: "an HTTP setting this pack does not reproduce"},
	{match: "spring.mvc.problemdetails.", class: classRefused, why: "a problem-details setting this pack does not reproduce"},
	{match: "spring.mvc.async.request-timeout", class: classHarmless, why: "applies to asynchronous handler results, which are refused by name (DeferredResult, Callable, ...)"},
	{match: "spring.mvc.log-resolved-exception", class: classHarmless, why: "logs a resolved exception; the response is the same"},
	{match: "spring.mvc.log-request-details", class: classHarmless, why: "logs request details; the response is the same"},
	{match: "spring.mvc.publish-request-handled-events", class: classHarmless, why: "publishes an application event after a request; the response is the same"},
	{match: "spring.mvc.servlet.load-on-startup", class: classHarmless, why: "when the dispatcher servlet is initialised"},
	{match: "spring.mvc.servlet.path", class: classRefused, why: "the dispatcher servlet is mapped at /"},
	{match: "spring.mvc.view.", class: classHarmless, why: "prefix and suffix of view names; views are refused (a handler that returns one stays on Java)"},
	{match: "spring.mvc.format.", class: classHarmless, why: "default date and time formats of parameters without @DateTimeFormat, which are refused by name (java.time parameter without @DateTimeFormat)"},
	{match: "spring.mvc.date-format", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.favicon.", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.ignore-default-model-on-redirect", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.formcontent.putfilter.", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.locale", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.locale-resolver", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.throw-exception-if-no-handler-found", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.mvc.pathmatch.", class: classRefused, why: "only path_pattern_parser and ant_path_matcher are implemented"},
	{match: "spring.mvc.contentnegotiation.", class: classRefused, why: "content negotiation by parameter, default types and media type mappings are not implemented"},
	{match: "spring.mvc.dispatch-options-request", class: classRefused, why: "OPTIONS is dispatched to the handlers, as Spring does by default"},
	{match: "spring.mvc.dispatch-trace-request", class: classRefused, why: "TRACE is refused by the container, as by default"},
	{match: "spring.mvc.hiddenmethod.", class: classRefused, why: "the hidden HTTP method filter is not implemented"},
	{match: "spring.mvc.formcontent.", class: classRefused, why: "the form content filter (parameters of PUT, PATCH and DELETE bodies) is reproduced only as on by default"},
	{match: "spring.mvc.static-path-pattern", class: classRefused, why: "static resources are not served"},
	{match: "spring.mvc.webjars-path-pattern", class: classRefused, why: "static resources are not served"},
	{match: "spring.mvc.message-codes-resolver-format", class: classRefused, why: "the format of binding error codes is reproduced only as the default"},
	{match: "spring.mvc.apiversion.", class: classRefused, why: "API versioning is not implemented"},
	{match: "spring.mvc.", class: classRefused, why: "a Spring MVC setting this pack does not reproduce"},
	{match: "spring.web.error.include-stacktrace", lines: boot4, class: classRefused, why: "a stack trace in Boot's error body is not implemented"},
	{match: "spring.web.error.", lines: boot3, class: classHarmless, why: "Boot 3 does not bind spring.web.error.*: the binder ignores it"},
	{match: "spring.web.locale", class: classRefused, why: "locale resolution beyond Accept-Language is not implemented"},
	{match: "spring.web.resources.", class: classRefused, why: "static resources are not served (every unmapped path is a 404)"},
	{match: "spring.web.", class: classRefused, why: "a web setting this pack does not reproduce"},
	{match: "spring.resources.", class: classHarmless, why: "removed (deprecation level error): Boot's binder ignores it"},
	{match: "spring.servlet.multipart.", class: classHarmless, why: "multipart requests are refused (a multipart request to a converted handler is answered 501 or proxied), whatever the limits"},
	{match: "spring.validation.", class: classRefused, why: "adapting constraint violations of Spring MVC's built-in method validation, which is refused"},
	{match: "spring.mandatory-file-encoding", class: classRefused, why: "Spring stops at startup unless the JVM's default charset is the one named (recorded: US-ASCII, ISO-8859-1, UTF-16 stop it on a UTF-8 JVM); a Go process has no file.encoding to check, so only UTF-8 is accepted"},
}

// stillRead are properties whose metadata says deprecation level error
// and which Boot's code still reads by name (a condition reads the
// environment directly, not through the binder), found by the harmless
// profile starting the application with them set (the failure is in
// the recorder's log). They change what Spring does, so they are
// refused.
var stillRead = map[string]string{
	"spring.mvc.converters.preferred-json-mapper": "Boot's OnPreferredJsonMapperCondition still reads it (the application fails to start with a value that is not a JSON mapper); only Jackson is implemented",
}

// metaFor is Boot's metadata for a property name: its own entry, or the
// entry of the nearest property above it (a map's entry, a nested key
// of a property bound as a map).
func metaFor(line, name string) (bindableProperty, bool) {
	for n := name; ; {
		if m, ok := bindable[line][n]; ok {
			return m, true
		}
		i := strings.LastIndexByte(n, '.')
		if i < 0 {
			return bindableProperty{}, false
		}
		n = n[:i]
	}
}

// classify is the class of a property on a Boot line, from Boot's own
// metadata and the rules above. Deprecation level error comes first: the
// property (or the map it is an entry of) is no longer bound, so Boot's
// binder ignores it whatever a rule says it once did, and setting it
// changes nothing (the harmless-removed recording shows it). A property
// the line's Boot never bound is ignored too.
// harmlessShown are the lines whose harmless properties were set to every
// value in the recordings (harmless_test.go, six rounds).
var harmlessShown = map[string]bool{"3.5": true, "4.0": true, "4.1": true, "4.2": true}

func classify(line, name string) (propClass, string) {
	meta, known := metaFor(line, name)
	if why, ok := stillRead[name]; ok {
		return classRefused, why
	}
	if known && meta.deprecation == "error" {
		return classHarmless, "removed on this Boot line (deprecation level error): its binder ignores it"
	}
	for i := range propertyRules {
		r := &propertyRules[i]
		if !r.appliesTo(line) {
			continue
		}
		if r.match == name || strings.HasPrefix(name, r.match+".") || (strings.HasSuffix(r.match, ".") && strings.HasPrefix(name, r.match)) ||
			(!strings.HasSuffix(r.match, ".") && strings.HasSuffix(r.match, "-") && strings.HasPrefix(name, r.match)) {
			if r.class == classHarmless && !harmlessShown[line] {
				// No recording shows this property leaves startup and answers alone on
				// this line (the rounds of values were recorded on 3.5 and 4.0): it is
				// refused except at its default, not assumed.
				return classRefused, "no recording on Boot " + line + " shows it harmless for every value (" + r.why + ")"
			}
			return r.class, r.why
		}
	}
	if known {
		return classRefused, "unclassified"
	}
	return classHarmless, "not bound on this Boot line: its binder ignores it"
}

// canonicalKey is the kebab-case name of a property as the binder
// compares: lower case, underscores and camel case as hyphens.
func canonicalKey(k string) string {
	var b strings.Builder
	for i, r := range k {
		switch {
		case r >= 'A' && r <= 'Z':
			if i > 0 && k[i-1] != '.' && k[i-1] != '-' && k[i-1] != '_' && !(k[i-1] >= 'A' && k[i-1] <= 'Z') {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
		case r == '_':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isOwnedProperty(name string) bool {
	for _, p := range ownedPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// sameValue compares a configured value with a default, as the binder
// would see them for the types involved: case, hyphens and underscores
// are ignored.
func sameValue(a, b string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		return strings.NewReplacer("-", "", "_", "").Replace(s)
	}
	return norm(a) == norm(b)
}

// PropertySource is the configuration the pack checks: rt/config's
// Environment satisfies it. Keys may be nil; then only the properties
// the Boot jars declare are looked up, and a map-valued property whose
// keys the application invents (spring.mvc.contentnegotiation.media-types.x)
// is not seen.
type PropertySource struct {
	Get  func(key string) (string, bool)
	Keys func() []string
}

// checkProperties refuses, by name, every property under a prefix the
// pack owns that is not honoured and not harmless, unless it is set to
// Spring's default.
func checkProperties(line string, src *PropertySource) error {
	seen := map[string]string{}
	for name := range bindable[line] {
		if v, ok := src.Get(name); ok {
			seen[name] = v
		}
	}
	for i := range propertyRules {
		// A rule's own name, for a property the jars of this recorder do
		// not carry (a server module that is not on its class path).
		if r := &propertyRules[i]; !strings.HasSuffix(r.match, ".") && !strings.HasSuffix(r.match, "-") && r.appliesTo(line) {
			if v, ok := src.Get(r.match); ok {
				seen[r.match] = v
			}
		}
	}
	if src.Keys != nil {
		for _, k := range src.Keys() {
			name := canonicalKey(k)
			if !isOwnedProperty(name) {
				continue
			}
			if v, ok := src.Get(k); ok {
				seen[name] = v
			} else if v, ok := src.Get(name); ok {
				seen[name] = v
			}
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		class, why := classify(line, name)
		if class != classRefused {
			continue
		}
		if meta, ok := bindable[line][name]; ok && meta.def != "" && sameValue(seen[name], meta.def) {
			continue
		}
		if ok := refusedAtValue(name, seen[name]); ok {
			continue
		}
		return fmt.Errorf("web: not implemented: %s=%s: %s", name, seen[name], why)
	}
	return nil
}

// refusedAtValue lists values of a refused property that are Spring's
// default although the metadata records no default for it.
func refusedAtValue(name, value string) bool {
	switch name {
	case "spring.mvc.pathmatch.matching-strategy":
		norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "-", "_"))
		return norm == "path_pattern_parser" || norm == "ant_path_matcher"
	case "server.servlet.path", "spring.mvc.servlet.path":
		return value == "/"
	case "spring.http.client.factory":
		v := strings.ToLower(strings.TrimSpace(value))
		return v == "simple" || v == "jdk"
	case "spring.http.reactiveclient.connector":
		return strings.EqualFold(strings.TrimSpace(value), "jdk")
	case "server.tomcat.use-apr":
		v := strings.ToLower(strings.TrimSpace(value))
		return v == "never" || v == "when-available" || v == "when_available"
	case "spring.mandatory-file-encoding":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "utf-8", "utf8", "unicode-1-1-utf-8":
			return true
		}
	case "server.forward-headers-strategy":
		return strings.EqualFold(value, "none")
	case "spring.jackson.find-and-add-modules":
		return strings.EqualFold(strings.TrimSpace(value), "true")
	case "spring.jackson.constructor-detector":
		return strings.EqualFold(strings.TrimSpace(value), "default")
	case "server.servlet.session.tracking-modes":
		return strings.EqualFold(strings.TrimSpace(value), "cookie")
	case "server.servlet.session.persistent":
		return strings.EqualFold(strings.TrimSpace(value), "false")
	case "server.servlet.encoding.charset", "spring.servlet.encoding.charset":
		return strings.EqualFold(value, "UTF-8")
	case "server.servlet.encoding.enabled", "spring.servlet.encoding.enabled":
		return strings.EqualFold(value, "true")
	case "server.servlet.encoding.force", "server.servlet.encoding.force-response", "spring.servlet.encoding.force", "spring.servlet.encoding.force-response":
		// Unset is the default; "false" is what unset means for a
		// response (force-request defaults to true).
		return strings.EqualFold(value, "false")
	case "server.servlet.encoding.force-request", "spring.servlet.encoding.force-request":
		return strings.EqualFold(value, "true")
	}
	return false
}
