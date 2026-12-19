// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// Use the actual starter, with all exporters off. The library-shaped
// logging configuration stands in for a supplier the archive cannot
// positively account for.
func TestTryTelemetryProvidersAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture, libs := publicStarterFixture(t, "JAGO_OTEL_FIXTURE_CLASSPATH", "opentelemetry-")
	logging := fixtureModule(t, fixture, "public-logging.jar", map[string]string{
		"logging/PublicLogging.java": `package logging;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.context.annotation.Bean;
@AutoConfiguration public class PublicLogging {
  @Bean String publicLoggingConfiguration() { System.out.println("PUBLIC_LOGGING"); return "local logging"; }
}`,
	}, map[string]string{
		"META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": "logging.PublicLogging\n",
	})
	libs["BOOT-INF/lib/public-logging.jar"] = logging
	// A Boot servlet jar packages the servlet API in its embedded
	// container. The class-level conditions jago decides read the packaged
	// class path, so this jar must hold what the JVM below loads.
	for _, file := range filepath.SplitList(fixture.cp) {
		if strings.HasPrefix(filepath.Base(file), "tomcat-embed-core-") {
			libs["BOOT-INF/lib/"+filepath.Base(file)] = file
		}
	}
	main := strings.Replace(bootDumpMain, `"--server.port=0",`, `
        "--server.port=0", "--otel.traces.exporter=none",
        "--otel.metrics.exporter=none", "--otel.logs.exporter=none",`, 1)
	main = strings.Replace(main, `System.out.println("MAP done");`, `
      var telemetry = ctx.getBean(io.opentelemetry.api.OpenTelemetry.class);
      var span = telemetry.getTracer("public-fixture").spanBuilder("startup").startSpan();
      try { System.out.println("OTEL_BEAN=" + telemetry.getClass().getName()); } finally { span.end(); }
      for (String provider : new String[] {
          "io.opentelemetry.instrumentation.spring.autoconfigure.internal.instrumentation.webmvc.SpringWebMvc5InstrumentationAutoConfiguration",
          "io.opentelemetry.instrumentation.spring.autoconfigure.internal.instrumentation.webmvc.SpringWebMvc6InstrumentationAutoConfiguration",
          "io.opentelemetry.instrumentation.spring.autoconfigure.internal.instrumentation.webflux.SpringWebfluxInstrumentationAutoConfiguration"}) {
        System.out.println("OTEL_PROVIDER " + provider + "=" + ctx.containsBean(provider));
      }
`, 1)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + main + "}",
		"example/Api.java": "package example; import org.springframework.web.bind.annotation.*; " +
			`@RestController public class Api { @GetMapping("/telemetry") public String get() { return "ok"; } }`,
	}, nil, libs)
	jvm, err := fixture.boot(t, jar, "example.App", []string{logging})
	if err != nil || !strings.Contains(jvm, "PUBLIC_LOGGING") || !strings.Contains(jvm, "OTEL_BEAN=") ||
		!strings.Contains(jvm, "OpenTelemetry Spring Boot starter (2.33.0) has been started") ||
		!strings.Contains(jvm, "GET [/telemetry]") {
		t.Fatalf("starter or logging provider was not exercised: %v\n%s", err, jvm)
	}
	rep, err := assess(tryOptions{Path: jar})
	t.Log("\n" + renderTry(rep))
	checkUnconfirmed(t, rep, err, "unsupported provider logging.PublicLogging")
	// The JVM registers only the WebMvc6 provider: WebMvc5 needs
	// javax.servlet.Filter and WebFlux needs WebClient, and neither is
	// packaged, so neither can change a route. WebMvc6 registers a servlet
	// filter that traces every request; rt/telemetry models that filter
	// against the JVM's exported spans (TestServerSpansAgainstJVM), so jago
	// try no longer names it. What it names is what the model does not
	// cover: the planted provider here, and in the tests below a version
	// or a setting the model does not hold.
	const pkg = "io.opentelemetry.instrumentation.spring.autoconfigure.internal.instrumentation."
	routing := map[string]bool{}
	for _, provider := range []string{
		pkg + "webmvc.SpringWebMvc5InstrumentationAutoConfiguration",
		pkg + "webmvc.SpringWebMvc6InstrumentationAutoConfiguration",
		pkg + "webflux.SpringWebfluxInstrumentationAutoConfiguration",
	} {
		switch {
		case strings.Contains(jvm, "OTEL_PROVIDER "+provider+"=true"):
			routing[provider] = true
		case !strings.Contains(jvm, "OTEL_PROVIDER "+provider+"=false"):
			t.Fatalf("the JVM did not say whether %s was registered\n%s", provider, jvm)
		}
	}
	if len(routing) != 1 || !routing[pkg+"webmvc.SpringWebMvc6InstrumentationAutoConfiguration"] {
		t.Fatalf("want only the WebMvc6 provider registered on a Boot 4 servlet class path, the JVM registered %v", routing)
	}
	named := map[string]bool{}
	for _, m := range regexp.MustCompile(`unsupported provider (\S+)`).FindAllStringSubmatch(rep.Diagnostic, -1) {
		named[strings.TrimRight(m[1], ";,.)")] = true
	}
	for provider := range named {
		if strings.HasPrefix(provider, "io.opentelemetry.") {
			t.Errorf("starter provider still refused, though the model covers it or the JVM did not register it: %s", provider)
		}
	}
	if !named["logging.PublicLogging"] {
		t.Error("the planted unknown provider was admitted")
	}
	if len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /telemetry" {
		t.Fatalf("the report lost the operation: %+v", rep.Operations)
	}
}

// otelServletFixture is a Boot servlet jar with the public starter and
// no other provider: what a service that only traces its requests is.
// Each test below changes one thing about it.
func otelServletFixture(t *testing.T, rename map[string]string) string {
	t.Helper()
	fixture, libs := publicStarterFixture(t, "JAGO_OTEL_FIXTURE_CLASSPATH", "opentelemetry-")
	for _, file := range filepath.SplitList(fixture.cp) {
		if strings.HasPrefix(filepath.Base(file), "tomcat-embed-core-") {
			libs["BOOT-INF/lib/"+filepath.Base(file)] = file
		}
	}
	for from, to := range rename {
		for name, file := range libs {
			if strings.HasPrefix(filepath.Base(name), from) {
				delete(libs, name)
				libs["BOOT-INF/lib/"+to] = file
			}
		}
	}
	return fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + bootDumpMain + "}",
		"example/Api.java": "package example; import org.springframework.web.bind.annotation.*; " +
			`@RestController public class Api { @GetMapping("/telemetry") public String get() { return "ok"; } }`,
	}, nil, libs)
}

// A service whose only starter is OpenTelemetry's, with the settings the
// model covers, is not left unconfirmed by it: rt/telemetry makes the
// server spans the JVM's WebMvc6 filter makes. A setting the model does
// not cover, or a version it was not recorded against, is named in its
// place.
func TestTryTelemetryServerSpansAreModeled(t *testing.T) {
	jar := otelServletFixture(t, nil)
	run := func(t *testing.T, jar string, args ...string) *tryReport {
		t.Helper()
		rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: args}})
		t.Log("\n" + renderTry(rep))
		return rep
	}
	t.Run("modeled", func(t *testing.T) {
		rep := run(t, jar, "--otel.service.name=api", "--otel.resource.attributes=deployment.environment=prod",
			"--otel.exporter.otlp.endpoint=http://collector:4318", "--otel.traces.sampler=parentbased_traceidratio",
			"--otel.traces.sampler.arg=0.25", "--otel.metrics.exporter=none")
		if rep.Status != "complete" || strings.Contains(rep.Diagnostic, "opentelemetry") || len(rep.Operations) != 1 || rep.Operations[0].Verdict == "unconfirmed" {
			t.Fatalf("status=%s verdict=%+v\n%s", rep.Status, rep.Operations, rep.Diagnostic)
		}
	})
	t.Run("switched off", func(t *testing.T) {
		rep := run(t, jar, "--otel.sdk.disabled=true", "--otel.instrumentation.spring-webmvc.enabled=false")
		if rep.Status != "complete" {
			t.Fatalf("status=%s\n%s", rep.Status, rep.Diagnostic)
		}
	})
	for _, c := range []struct{ name, arg, named string }{
		{"sampler", "--otel.traces.sampler=jaeger_remote", "otel.traces.sampler=jaeger_remote: this sampler is not implemented"},
		{"exporter", "--otel.traces.exporter=zipkin", "otel.traces.exporter=zipkin: only the otlp and none span exporters are implemented"},
		{"propagator", "--otel.propagators=b3", "otel.propagators=b3: only the tracecontext and baggage propagators are implemented"},
		{"protocol", "--otel.exporter.otlp.protocol=grpc", "otel.exporter.otlp.protocol=grpc: only http/protobuf is implemented"},
		{"capture headers", "--otel.instrumentation.http.server.capture-request-headers=X-Id", "otel.instrumentation.http.server.capture-request-headers is set"},
	} {
		t.Run("refuses "+c.name, func(t *testing.T) {
			rep := run(t, jar, c.arg)
			if rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, "unsupported OpenTelemetry setting") || !strings.Contains(rep.Diagnostic, c.named) {
				t.Fatalf("status=%s\n%s", rep.Status, rep.Diagnostic)
			}
			if strings.Contains(rep.Diagnostic, "unsupported provider io.opentelemetry") {
				t.Fatalf("the provider was named, not the setting:\n%s", rep.Diagnostic)
			}
		})
	}
	t.Run("refuses environment spelling", func(t *testing.T) {
		// Spring relaxes OTEL_INSTRUMENTATION_HTTP_SERVER_CAPTURE_RESPONSE_HEADERS
		// to the property the starter reads.
		rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Environ: []string{"OTEL_INSTRUMENTATION_HTTP_SERVER_CAPTURE_RESPONSE_HEADERS=X-Id"}}})
		if rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, "unsupported OpenTelemetry setting otel.instrumentation.http.server.capture.response.headers is set") {
			t.Fatalf("status=%s\n%s", rep.Status, rep.Diagnostic)
		}
	})
	t.Run("no reference configuration", func(t *testing.T) {
		rep, _ := assess(tryOptions{Path: jar, NoReference: true})
		if rep.Status != "incomplete" || !strings.Contains(renderTry(rep), "otel.*") {
			t.Fatalf("status=%s\n%s", rep.Status, renderTry(rep))
		}
	})
	t.Run("another version", func(t *testing.T) {
		other := otelServletFixture(t, map[string]string{"opentelemetry-spring-webmvc-6.0-": "opentelemetry-spring-webmvc-6.0-2.32.0-alpha.jar"})
		rep := run(t, other)
		if rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, "modeled only against starter 2.33.0") {
			t.Fatalf("status=%s\n%s", rep.Status, rep.Diagnostic)
		}
	})
}
