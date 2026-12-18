// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Use the actual starter, with all exporters off. The library-shaped
// logging configuration stands in for a supplier the archive cannot
// positively account for.
func TestTryTelemetryProvidersAgainstJVM(t *testing.T) {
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
	// The starter's providers that only decorate clients, data sources,
	// aspects, meters and the SDK do not touch the application's routes.
	// The providers that register a servlet or reactive web filter do,
	// so they stay refused by name until that effect is modeled, but only
	// when Spring registers them: a provider whose class-level condition
	// is false on this class path (WebMvc5 needs javax.servlet.Filter,
	// WebFlux needs WebClient, and neither is packaged) is never loaded,
	// so it cannot change a route. The JVM's registered beans decide which.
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
		provider := strings.TrimRight(m[1], ";,.)")
		named[provider] = true
		if strings.HasPrefix(provider, "io.opentelemetry.") && !routing[provider] {
			t.Errorf("starter provider that the JVM did not register, or that leaves routes alone, still refused: %s", provider)
		}
	}
	for provider := range routing {
		if !named[provider] {
			t.Errorf("provider that registers a web filter was admitted: %s", provider)
		}
	}
	if !named["logging.PublicLogging"] {
		t.Error("the planted unknown provider was admitted")
	}
	if !strings.Contains(rep.Diagnostic, "opentelemetry-spring-boot-autoconfigure-2.33.0.jar!") ||
		len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /telemetry" {
		t.Fatal("the report did not retain the OpenTelemetry ownership evidence")
	}
}
