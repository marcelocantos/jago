// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/spring"
)

// 🎯T35: a condition the wiring table answers is applied to registration and
// to class-level operations. Every decided case here has a JVM witness: the
// same application boots under Spring and the registered routes are compared
// with what jago reports.

const condApp = `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`

const condAlways = `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Always { @GetMapping("/always") public String get() { return "always"; } }`

const condCustom = `package example;
import org.springframework.context.annotation.*;
import org.springframework.core.type.AnnotatedTypeMetadata;
public class OnFixture implements Condition {
  public boolean matches(ConditionContext context, AnnotatedTypeMetadata metadata) { return true; }
}`

const condFeature = `package example;
import java.lang.annotation.*;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.TYPE) @ConditionalOnProperty("fixture.on")
@interface Feature {}`

const condOnOldServlet = `package example;
import java.lang.annotation.*;
import org.springframework.boot.autoconfigure.condition.*;
import org.springframework.boot.system.JavaVersion;
@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.TYPE)
@ConditionalOnClass(name = "javax.servlet.Filter") @ConditionalOnJava(JavaVersion.SEVENTEEN)
@interface OnOldServlet {}`

// condNested is a Boot nested condition of the given kind with one member
// per class name, each gated by @ConditionalOnClass.
func condNested(kind string, classes ...string) string {
	src := `package example;
import org.springframework.boot.autoconfigure.condition.*;
import org.springframework.context.annotation.ConfigurationCondition.ConfigurationPhase;
public class OnNested extends ` + kind + ` {
  public OnNested() { super(ConfigurationPhase.PARSE_CONFIGURATION); }
`
	for i, c := range classes {
		src += fmt.Sprintf("  @ConditionalOnClass(name = %s) static class M%d {}\n", c, i)
	}
	return src + "}"
}

func condGated(annotations string) string {
	return `package example;
import org.springframework.boot.autoconfigure.condition.*;
import org.springframework.boot.system.JavaVersion;
import org.springframework.context.annotation.*;
import org.springframework.web.bind.annotation.*;
` + annotations + `
@RestController public class Gated { @GetMapping("/gated") public String get() { return "gated"; } }`
}

func condBoot(t *testing.T, fixture springFixture, sources map[string]string, resources map[string]string) (string, string) {
	t.Helper()
	files := map[string][]byte{}
	for name, body := range resources {
		files["BOOT-INF/classes/"+name] = []byte(body)
	}
	all := map[string]string{"example/App.java": condApp, "example/Always.java": condAlways}
	for name, body := range sources {
		all[name] = body
	}
	jar := fixture.jar(t, "example.App", all, files, nil)
	jvm, err := fixture.boot(t, jar, "example.App", nil)
	if err != nil || !strings.Contains(jvm, "GET [/always]") {
		t.Fatalf("JVM did not boot the fixture: %v\n%s", err, jvm)
	}
	return jar, jvm
}

func TestTryClassConditionsAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	const (
		active  = "active"
		omitted = "omitted"
		unknown = "unknown"
		// decided: the condition is answered, and the operation is still
		// subject to the closure (which has no support for this annotation).
		decided = "decided"
	)
	for _, tc := range []struct {
		name       string
		annotation string
		extra      map[string]string
		resources  map[string]string
		registered bool   // what the JVM does
		jago       string // active, omitted or a named unknown
		text       []string
	}{
		{name: "property_match", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, registered: true, jago: active},
		{name: "property_false_value", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=false\n"}, jago: omitted},
		{name: "property_missing", annotation: `@ConditionalOnProperty("fixture.on")`, jago: omitted},
		{name: "property_missing_matches", annotation: `@ConditionalOnProperty(name = "fixture.on", matchIfMissing = true)`,
			registered: true, jago: active},
		{name: "property_having_value", annotation: `@ConditionalOnProperty(prefix = "fixture", name = "mode", havingValue = "fast")`,
			resources: map[string]string{"application.properties": "fixture.mode=FAST\n"}, registered: true, jago: active},
		{name: "property_other_value", annotation: `@ConditionalOnProperty(prefix = "fixture", name = "mode", havingValue = "fast")`,
			resources: map[string]string{"application.properties": "fixture.mode=slow\n"}, jago: omitted},
		{name: "property_every_name", annotation: `@ConditionalOnProperty(prefix = "fixture", name = {"a", "b"})`,
			resources: map[string]string{"application.properties": "fixture.a=1\n"}, jago: omitted},
		{name: "property_yaml", annotation: `@ConditionalOnProperty("fixture.enabled")`,
			resources: map[string]string{"application.yml": "fixture:\n  enabled: true\n"}, registered: true, jago: active},
		{name: "property_yaml_false", annotation: `@ConditionalOnProperty("fixture.enabled")`,
			resources: map[string]string{"application.yml": "fixture:\n  enabled: false\n"}, jago: omitted},
		// YAML 1.1 reads the key on as the boolean true, so fixture.on is not set.
		// rt/config.Load reads it the same way.
		{name: "yaml_key_is_a_boolean", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.yml": "fixture:\n  on: true\n"}, jago: omitted},
		// YAML 1.1 reads off as the boolean false; jago's loader agrees.
		{name: "yaml_off_is_false", annotation: `@ConditionalOnProperty("fixture.enabled")`,
			resources: map[string]string{"application.yml": "fixture:\n  enabled: off\n"}, jago: omitted},
		{name: "boolean_property_false", annotation: `@ConditionalOnBooleanProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=false\n"}, jago: omitted},
		{name: "composed_annotation", annotation: `@Feature`, extra: map[string]string{"example/Feature.java": condFeature},
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, registered: true, jago: active},
		{name: "composed_annotation_off", annotation: `@Feature`, extra: map[string]string{"example/Feature.java": condFeature},
			resources: map[string]string{"application.properties": "fixture.on=FALSE\n"}, jago: omitted},
		{name: "class_present", annotation: `@ConditionalOnClass(name = "org.springframework.web.servlet.DispatcherServlet")`, registered: true, jago: active},
		{name: "class_absent", annotation: `@ConditionalOnClass(name = "no.such.Thing")`, jago: omitted},
		{name: "missing_class_absent", annotation: `@ConditionalOnMissingClass("no.such.Thing")`, registered: true, jago: active},
		{name: "missing_class_present", annotation: `@ConditionalOnMissingClass("org.springframework.web.servlet.DispatcherServlet")`, jago: omitted},
		{name: "resource_present", annotation: `@ConditionalOnResource(resources = "classpath:flag.txt")`,
			resources: map[string]string{"flag.txt": "x"}, registered: true, jago: active},
		{name: "resource_absent", annotation: `@ConditionalOnResource(resources = "classpath:flag.txt")`, jago: omitted},
		{name: "not_war", annotation: `@ConditionalOnNotWarDeployment`, registered: true, jago: decided},
		{name: "war", annotation: `@ConditionalOnWarDeployment`, jago: omitted},
		// A false condition decides the conjunction even beside one jago cannot answer.
		{name: "false_beside_custom", annotation: `@ConditionalOnProperty("fixture.on") @Conditional(OnFixture.class)`,
			extra: map[string]string{"example/OnFixture.java": condCustom}, jago: omitted},
		// A custom condition class has no Go implementation: it stays named.
		{name: "custom_condition", annotation: `@Conditional(OnFixture.class)`,
			extra: map[string]string{"example/OnFixture.java": condCustom}, registered: true, jago: unknown,
			text: []string{"example.OnFixture"}},
		{name: "custom_beside_true", annotation: `@ConditionalOnProperty("fixture.on") @Conditional(OnFixture.class)`,
			extra:     map[string]string{"example/OnFixture.java": condCustom},
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, registered: true, jago: unknown,
			text: []string{"example.OnFixture"}},
		{name: "on_bean_stays_named", annotation: `@ConditionalOnBean(type = "no.such.Bean")`, jago: unknown,
			text: []string{"ConditionalOnBean"}},
		// What a property file, an import, a placeholder or a spelling does is
		// rt/config.Load's to decide, against the reference configuration.
		{name: "profile_file", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application-default.properties": "fixture.on=true\n"}, registered: true, jago: active},
		{name: "placeholder_value", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=${FIXTURE_ON:true}\n"}, registered: true, jago: active},
		{name: "relaxed_key_spelling", annotation: `@ConditionalOnProperty("fixture.some-flag")`,
			resources: map[string]string{"application.properties": "fixture.someFlag=true\n"}, registered: true, jago: active},
		{name: "empty_value", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=\n"}, registered: true, jago: active},
		{name: "config_import_absent_file", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "spring.config.import=optional:file:./extra.properties\n"}, jago: omitted},
		// The JVM running a different Java is not the packaged configuration.
		{name: "java_version", annotation: `@ConditionalOnJava(JavaVersion.SEVENTEEN)`, registered: true, jago: unknown,
			text: []string{"ConditionalOnJava"}},
		// javax.servlet has never been the JDK's: on a Boot 3 or 4 class path
		// it is absent, decided.
		{name: "javax_servlet_absent", annotation: `@ConditionalOnClass(name = "javax.servlet.Filter")`, jago: omitted},
		{name: "javax_servlet_missing", annotation: `@ConditionalOnMissingClass("javax.servlet.Filter")`, registered: true, jago: active},
		// javax packages that look like the JDK's but are not on Java 21.
		{name: "javax_xml_rpc_absent", annotation: `@ConditionalOnClass(name = "javax.xml.rpc.Service")`, jago: omitted},
		{name: "javax_security_auth_message_absent", annotation: `@ConditionalOnClass(name = "javax.security.auth.message.AuthException")`, jago: omitted},
		{name: "javax_jdk_present", annotation: `@ConditionalOnClass(name = "javax.sound.sampled.AudioSystem")`, registered: true, jago: active},
		// A guard's note stays on that guard inside a composed annotation.
		{name: "composed_false_beside_java_version", annotation: `@OnOldServlet`,
			extra: map[string]string{"example/OnOldServlet.java": condOnOldServlet}, jago: omitted},
		// A nested condition the class path decides false is false.
		{name: "nested_any_false", annotation: `@Conditional(OnNested.class)`,
			extra: map[string]string{"example/OnNested.java": condNested("AnyNestedCondition", `"no.such.A"`, `"no.such.B"`)}, jago: omitted},
		{name: "nested_all_false", annotation: `@Conditional(OnNested.class)`,
			extra: map[string]string{"example/OnNested.java": condNested("AllNestedConditions", `"org.springframework.web.servlet.DispatcherServlet"`, `"no.such.B"`)}, jago: omitted},
		{name: "nested_none_false", annotation: `@Conditional(OnNested.class)`,
			extra: map[string]string{"example/OnNested.java": condNested("NoneNestedConditions", `"no.such.A"`, `"org.springframework.web.servlet.DispatcherServlet"`)}, jago: omitted},
		{name: "nested_all_true", annotation: `@Conditional(OnNested.class)`,
			extra:      map[string]string{"example/OnNested.java": condNested("AllNestedConditions", `"org.springframework.web.servlet.DispatcherServlet"`, `"org.springframework.web.bind.annotation.RestController"`)},
			registered: true, jago: active},
		// A member the runtime decides leaves an AnyNestedCondition undecided.
		{name: "nested_any_runtime", annotation: `@Conditional(OnNested.class)`,
			extra: map[string]string{"example/OnNested.java": condNested("AnyNestedCondition", `"no.such.A"`, `"javax.xml.bind.JAXBContext"`)},
			jago:  unknown, text: []string{"javax.xml.bind.JAXBContext"}},
		// No jndi.properties and no java.naming.factory.initial: no JNDI
		// provider can exist, so the condition is false.
		{name: "jndi_no_provider", annotation: `@ConditionalOnJndi`, jago: omitted},
		// A condition the runtime decides does not stop a false one beside
		// it from deciding the conjunction.
		{name: "false_beside_java_version", annotation: `@ConditionalOnClass(name = "no.such.Thing") @ConditionalOnJava(JavaVersion.SEVENTEEN)`, jago: omitted},
		{name: "true_beside_java_version", annotation: `@ConditionalOnClass(name = "org.springframework.web.servlet.DispatcherServlet") @ConditionalOnJava(JavaVersion.SEVENTEEN)`,
			registered: true, jago: unknown, text: []string{"ConditionalOnJava"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := map[string]string{"example/Gated.java": condGated(tc.annotation)}
			for name, body := range tc.extra {
				sources[name] = body
			}
			jar, jvm := condBoot(t, fixture, sources, tc.resources)
			if got := strings.Contains(jvm, "GET [/gated]"); got != tc.registered {
				t.Fatalf("witness: JVM registered /gated = %v, the case says %v\n%s", got, tc.registered, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			t.Log("\n" + renderTry(rep))
			var gated *operationView
			for i, op := range rep.Operations {
				if op.Name == "GET /gated" {
					gated = &rep.Operations[i]
				}
			}
			var details []string
			for _, u := range rep.Unknowns {
				if u.Kind == "configuration-dependent" {
					details = append(details, u.Detail)
					if strings.Contains(u.Detail, "class @Conditional.") {
						t.Fatalf("the condition collapsed to the bare word: %s", u.Detail)
					}
				}
			}
			switch tc.jago {
			case active:
				if err != nil || rep.Status != "complete" || gated == nil || !gated.WouldConvert || len(details) != 0 {
					t.Fatalf("want an active /gated with no condition unknown, got err=%v gated=%+v unknowns=%v", err, gated, details)
				}
			case decided:
				if err != nil || gated == nil || gated.ConfigurationDependent || len(details) != 0 {
					t.Fatalf("want /gated decided, got err=%v gated=%+v unknowns=%v", err, gated, details)
				}
			case omitted:
				if gated != nil {
					t.Fatalf("the JVM does not register /gated and jago reported it: %+v", gated)
				}
				if err != nil || rep.Status != "complete" || len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /always" {
					t.Fatalf("want only GET /always, got err=%v ops=%v", err, rep.Operations)
				}
			case unknown:
				if gated == nil || gated.WouldConvert || !gated.ConfigurationDependent {
					t.Fatalf("want /gated named as configuration dependent, got %+v", gated)
				}
				all := strings.Join(details, "\n")
				for _, want := range tc.text {
					if !strings.Contains(all, want) {
						t.Fatalf("the unknown does not name %q:\n%s", want, all)
					}
				}
			}
		})
	}
}

const condRemote = `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/remote") public String get() { return "remote"; } }`

func condConfig(annotations string) string {
	return `package example;
import org.springframework.boot.autoconfigure.condition.*;
import org.springframework.context.annotation.*;
` + annotations + `
@Configuration public class Settings {}`
}

// A class-level condition gates the scan, import and property source the
// class declares (🎯T35 acceptance 4).
func TestTryConditionalRegistrationAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	for _, tc := range []struct {
		name       string
		annotation string
		extra      map[string]string
		resources  map[string]string
		registered bool   // /remote under the JVM
		jago       string // complete, or the text a refusal must carry
	}{
		{name: "scan_active", annotation: `@ConditionalOnProperty("fixture.on") @ComponentScan("remote")`,
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, registered: true, jago: "complete"},
		{name: "scan_inactive", annotation: `@ConditionalOnProperty("fixture.on") @ComponentScan("remote")`,
			resources: map[string]string{"application.properties": "fixture.on=false\n"}, jago: "complete"},
		{name: "import_active", annotation: `@ConditionalOnProperty("fixture.on") @Import(remote.Api.class)`,
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, registered: true, jago: "complete"},
		{name: "import_inactive", annotation: `@ConditionalOnProperty("fixture.on") @Import(remote.Api.class)`, jago: "complete"},
		{name: "class_gate_active", annotation: `@ConditionalOnClass(name = "org.springframework.web.servlet.DispatcherServlet") @ComponentScan("remote")`,
			registered: true, jago: "complete"},
		{name: "class_gate_inactive", annotation: `@ConditionalOnClass(name = "no.such.Thing") @ComponentScan("remote")`, jago: "complete"},
		{name: "custom_condition_scan", annotation: `@Conditional(OnFixture.class) @ComponentScan("remote")`,
			extra: map[string]string{"example/OnFixture.java": condCustom}, registered: true, jago: "example.OnFixture"},
		{name: "bean_condition_import", annotation: `@ConditionalOnBean(type = "no.such.Bean") @Import(remote.Api.class)`,
			jago: "ConditionalOnBean"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := map[string]string{"example/Settings.java": condConfig(tc.annotation), "remote/Api.java": condRemote}
			for name, body := range tc.extra {
				sources[name] = body
			}
			jar, jvm := condBoot(t, fixture, sources, tc.resources)
			if got := strings.Contains(jvm, "GET [/remote]"); got != tc.registered && tc.name != "bean_condition_import" {
				t.Fatalf("witness: JVM registered /remote = %v, the case says %v\n%s", got, tc.registered, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			t.Log("\n" + renderTry(rep))
			if tc.jago != "complete" {
				if err == nil || rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, tc.jago) {
					t.Fatalf("want a refusal naming %q, got err=%v\n%s", tc.jago, err, rep.Diagnostic)
				}
				if strings.Contains(rep.Diagnostic, "conditional or dependent registration via") && !strings.Contains(rep.Diagnostic, tc.jago) {
					t.Fatalf("the refusal does not name the condition:\n%s", rep.Diagnostic)
				}
				return
			}
			var names []string
			for _, op := range rep.Operations {
				names = append(names, op.Name)
				if !op.WouldConvert {
					t.Fatalf("%s is registered but not convertible: %+v", op.Name, op)
				}
			}
			want := []string{"GET /always"}
			if tc.registered {
				want = []string{"GET /always", "GET /remote"}
			}
			if err != nil || rep.Status != "complete" || fmt.Sprint(sortedCopy(names)) != fmt.Sprint(want) {
				t.Fatalf("want %v, got err=%v ops=%v\n%s", want, err, names, rep.Diagnostic)
			}
		})
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// @PropertySource(ignoreResourceNotFound = true) skips a missing resource
// and reads a present one.
func TestTryPropertySourceAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	const message = `package example;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.web.bind.annotation.*;
@RestController public class Message {
  @Value("${fixture.message:none}") String message;
  @GetMapping("/message") public String get() { return message; }
}`
	for _, tc := range []struct {
		name       string
		annotation string
		resources  map[string]string
		boots      bool     // the JVM boots
		sources    []string // packaged sources jago reports
		refusal    string   // or the text of the refusal
		message    string   // the JVM's /message, when asked
	}{
		{name: "missing_ignored", annotation: `@PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = true)`,
			boots: true},
		{name: "present_ignored_flag", annotation: `@PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = true)`,
			resources: map[string]string{"optional.properties": "fixture.message=hi\n"}, boots: true,
			sources: []string{"classpath:optional.properties"}},
		{name: "missing_not_ignored", annotation: `@PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = false)`,
			refusal: "resource is missing or ambiguous"},
		{name: "missing_default", annotation: `@PropertySource("classpath:optional.properties")`,
			refusal: "resource is missing or ambiguous"},
		{name: "present_changes_registration", annotation: `@PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = true)`,
			resources: map[string]string{"optional.properties": "management.server.port=9\nfixture.message=hi\n"}, boots: true,
			refusal: "contains configuration that may change registration"},
		{name: "other_attribute_stays_refused", annotation: `@PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = true, encoding = "UTF-8")`,
			resources: map[string]string{"optional.properties": "fixture.message=hi\n"}, boots: true,
			refusal: "uses unsupported attribute encoding"},
		// The condition gates the property source, so a missing key is not read.
		{name: "conditional_active", annotation: `@ConditionalOnProperty("fixture.on") @PropertySource("classpath:optional.properties")`,
			resources: map[string]string{"application.properties": "fixture.on=true\n", "optional.properties": "fixture.message=hi\n"},
			boots:     true, sources: []string{"classpath:optional.properties"}, message: "hi"},
		{name: "conditional_inactive", annotation: `@ConditionalOnProperty("fixture.on") @PropertySource("classpath:optional.properties")`,
			resources: map[string]string{"application.properties": "fixture.on=false\n", "optional.properties": "fixture.message=hi\n"},
			boots:     true, message: "none"},
		{name: "conditional_missing_ignored", annotation: `@ConditionalOnProperty("fixture.on") @PropertySource(value = "classpath:optional.properties", ignoreResourceNotFound = true)`,
			resources: map[string]string{"application.properties": "fixture.on=true\n"}, boots: true, message: "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string][]byte{}
			for name, body := range tc.resources {
				files["BOOT-INF/classes/"+name] = []byte(body)
			}
			main := strings.Replace(bootDumpMain, `System.out.println("MAP done");`, `
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var req = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "/message")).build();
      var result = java.net.http.HttpClient.newHttpClient().send(req, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("RESULT=" + result.statusCode() + " " + result.body());
`, 1)
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + main + `}`,
				"example/Always.java":   condAlways,
				"example/Message.java":  message,
				"example/Settings.java": condConfig(tc.annotation),
			}, files, nil)
			jvm, jerr := fixture.boot(t, jar, "example.App", nil)
			if booted := jerr == nil && strings.Contains(jvm, "GET [/message]"); booted != tc.boots {
				t.Fatalf("witness: JVM boots = %v, the case says %v: %v\n%s", booted, tc.boots, jerr, jvm)
			}
			if tc.message != "" && !strings.Contains(jvm, "RESULT=200 "+tc.message+"\n") {
				t.Fatalf("witness: JVM /message is not %q:\n%s", tc.message, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			t.Log("\n" + renderTry(rep))
			if tc.refusal != "" {
				if err == nil || rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, tc.refusal) {
					t.Fatalf("want a refusal naming %q, got err=%v\n%s", tc.refusal, err, rep.Diagnostic)
				}
				return
			}
			if err != nil || rep.Status != "complete" || fmt.Sprint(rep.PackagedPropertySources) != fmt.Sprint(tc.sources) {
				t.Fatalf("want a complete report with sources %v, got err=%v sources=%v\n%s", tc.sources, err, rep.PackagedPropertySources, rep.Diagnostic)
			}
		})
	}
}

// condArgsApp is the witness application with the command-line arguments the
// reference configuration gives, passed to the JVM through FIXTURE_ARGS.
var condArgsApp = func() string {
	app := strings.Replace(condApp, "org.springframework.boot.SpringApplication.run(App.class,", "org.springframework.boot.SpringApplication.run(App.class, withFixtureArgs(", 1)
	app = strings.Replace(app, `HibernateJpaAutoConfiguration")) {`, `HibernateJpaAutoConfiguration"))) {`, 1)
	return strings.TrimSuffix(app, "}") + `
  static String[] withFixtureArgs(String... base) {
    var all = new java.util.ArrayList<String>(java.util.List.of(base));
    String extra = System.getenv("FIXTURE_ARGS");
    if (extra != null) for (String a : extra.split(" ")) if (!a.isEmpty()) all.add(a);
    return all.toArray(new String[0]);
  }
}`
}()

func condBootEnv(t *testing.T, fixture springFixture, sources, resources map[string]string, env []string) (string, string) {
	t.Helper()
	files := map[string][]byte{}
	for name, body := range resources {
		files["BOOT-INF/classes/"+name] = []byte(body)
	}
	all := map[string]string{"example/App.java": condArgsApp, "example/Always.java": condAlways}
	for name, body := range sources {
		all[name] = body
	}
	jar := fixture.jar(t, "example.App", all, files, nil)
	jvm, err := fixture.bootEnv(t, jar, "example.App", nil, env)
	if err != nil || !strings.Contains(jvm, "GET [/always]") {
		t.Fatalf("JVM did not boot the fixture: %v\n%s", err, jvm)
	}
	return jar, jvm
}

// The environment, the command line and SPRING_APPLICATION_JSON can flip a
// class-level @ConditionalOnProperty either way. With the configuration the
// application starts with given, rt/config.Load decides; with none, nothing
// is decided and the run states one configuration gap.
func TestTryConditionsAgainstReferenceAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	on := `@ConditionalOnProperty("fixture.on")`
	mode := `@ConditionalOnProperty(prefix = "fixture", name = "mode", havingValue = "fast")`
	for _, tc := range []struct {
		name       string
		annotation string
		resources  map[string]string
		args, env  []string // what the application starts with
		registered bool
	}{
		{name: "environment_replaces_packaged", annotation: on, resources: map[string]string{"application.properties": "fixture.on=false\n"},
			env: []string{"FIXTURE_ON=true"}, registered: true},
		{name: "environment_turns_packaged_off", annotation: on, resources: map[string]string{"application.properties": "fixture.on=true\n"},
			env: []string{"FIXTURE_ON=false"}},
		{name: "environment_sets_absent", annotation: on, env: []string{"FIXTURE_ON=true"}, registered: true},
		{name: "environment_leaves_packaged", annotation: on, resources: map[string]string{"application.properties": "fixture.on=true\n"},
			env: []string{"UNRELATED=1"}, registered: true},
		{name: "argument_replaces_packaged", annotation: on, resources: map[string]string{"application.properties": "fixture.on=false\n"},
			args: []string{"--fixture.on=true"}, registered: true},
		{name: "argument_turns_packaged_off", annotation: on, resources: map[string]string{"application.properties": "fixture.on=true\n"},
			args: []string{"--fixture.on=false"}},
		{name: "argument_beats_environment", annotation: on, env: []string{"FIXTURE_ON=true"}, args: []string{"--fixture.on=false"}},
		{name: "application_json", annotation: on, env: []string{`SPRING_APPLICATION_JSON={"fixture":{"on":true}}`}, registered: true},
		{name: "environment_having_value", annotation: mode, resources: map[string]string{"application.properties": "fixture.mode=slow\n"},
			env: []string{"FIXTURE_MODE=fast"}, registered: true},
		{name: "environment_other_value", annotation: mode, resources: map[string]string{"application.properties": "fixture.mode=fast\n"},
			env: []string{"FIXTURE_MODE=slow"}},
		{name: "environment_kebab_name", annotation: `@ConditionalOnProperty("fixture.some-flag")`, env: []string{"FIXTURE_SOMEFLAG=true"}, registered: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := map[string]string{"example/Gated.java": condGated(tc.annotation)}
			jar, jvm := condBootEnv(t, fixture, sources, tc.resources, append(append([]string(nil), tc.env...), "FIXTURE_ARGS="+strings.Join(tc.args, " ")))
			if got := strings.Contains(jvm, "GET [/gated]"); got != tc.registered {
				t.Fatalf("witness: JVM registered /gated = %v, the case says %v\n%s", got, tc.registered, jvm)
			}
			// With the reference configuration the application started with, jago agrees.
			rep, err := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Args: tc.args, Environ: tc.env}})
			var gated *operationView
			for i, op := range rep.Operations {
				if op.Name == "GET /gated" {
					gated = &rep.Operations[i]
				}
			}
			if tc.registered {
				if err != nil || rep.Status != "complete" || gated == nil || !gated.WouldConvert || len(rep.Unknowns) != 0 {
					t.Fatalf("want an active /gated, got err=%v gated=%+v\n%s", err, gated, renderTry(rep))
				}
			} else if gated != nil || err != nil || len(rep.Operations) != 1 {
				t.Fatalf("want /gated omitted, got err=%v ops=%v\n%s", err, rep.Operations, renderTry(rep))
			}
			// With none, jago decides nothing: the operation stays, unconfirmed, and one
			// run-level gap names the property under its own heading.
			rep, err = assess(tryOptions{Path: jar, NoReference: true})
			gaps := configurationGaps(rep)
			if err == nil || rep.Status != "incomplete" || len(gaps) != 1 {
				t.Fatalf("want one configuration gap, got err=%v gaps=%v\n%s", err, rep.Gaps, renderTry(rep))
			}
			for _, want := range []string{"1 class have conditions on", "--config-env", "--config-arg", "--config-dir"} {
				if !strings.Contains(gaps[0].Reason, want) {
					t.Errorf("the gap does not say %q: %s", want, gaps[0].Reason)
				}
			}
			gated = nil
			for i, op := range rep.Operations {
				if op.Name == "GET /gated" {
					gated = &rep.Operations[i]
				}
			}
			if gated == nil || gated.Verdict != verdictUnconfirmed || gated.Closes || gated.ConfigurationDependent {
				t.Fatalf("want /gated kept and unconfirmed with nothing said on the operation, got %+v", gated)
			}
			if len(rep.Unknowns) != 0 {
				t.Fatalf("a property decided nowhere is stated once, not per operation: %+v", rep.Unknowns)
			}
		})
	}
	// A conditional registration reads the same reference.
	for _, tc := range []struct {
		name       string
		annotation string
		env        []string
		registered bool
	}{
		{name: "scan_environment_on", annotation: `@ConditionalOnProperty("fixture.on") @ComponentScan("remote")`, env: []string{"FIXTURE_ON=true"}, registered: true},
		{name: "scan_environment_off", annotation: `@ConditionalOnProperty("fixture.on") @ComponentScan("remote")`, env: []string{"FIXTURE_ON=false"}},
		{name: "import_environment_on", annotation: `@ConditionalOnProperty("fixture.on") @Import(remote.Api.class)`, env: []string{"FIXTURE_ON=true"}, registered: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sources := map[string]string{"example/Settings.java": condConfig(tc.annotation), "remote/Api.java": condRemote}
			jar, jvm := condBootEnv(t, fixture, sources, map[string]string{"application.properties": "fixture.on=" + fmt.Sprint(!tc.registered) + "\n"},
				append(append([]string(nil), tc.env...), "FIXTURE_ARGS="))
			if got := strings.Contains(jvm, "GET [/remote]"); got != tc.registered {
				t.Fatalf("witness: JVM registered /remote = %v, the case says %v\n%s", got, tc.registered, jvm)
			}
			rep, err := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{Environ: tc.env}})
			var names []string
			for _, op := range rep.Operations {
				names = append(names, op.Name)
			}
			want := "[GET /always]"
			if tc.registered {
				want = "[GET /always GET /remote]"
			}
			if err != nil || rep.Status != "complete" || fmt.Sprint(sortedCopy(names)) != want {
				t.Fatalf("want %s, got err=%v ops=%v\n%s", want, err, names, rep.Diagnostic)
			}
			rep, err = assess(tryOptions{Path: jar, NoReference: true})
			if err == nil || rep.Status != "incomplete" || len(configurationGaps(rep)) != 1 || rep.Totals.WouldConvert != 0 {
				t.Fatalf("with no reference the registration is not decided: err=%v status=%s\n%s", err, rep.Status, renderTry(rep))
			}
		})
	}
}

// A reference configuration that does not load decides no condition:
// the class stays unknown and names why, never active by default.
func TestTryConditionWithFailedReferenceStaysUnknown(t *testing.T) {
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java":    condApp,
		"example/Always.java": condAlways,
		"example/Gated.java":  condGated(`@ConditionalOnProperty("fixture.on")`),
	}, map[string][]byte{"BOOT-INF/classes/application.properties": []byte("fixture.on=true\n")}, nil)
	app, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app, Reference: &spring.ReferenceConfig{Environ: []string{`JAVA_TOOL_OPTIONS=-Dfixture.on="false"`}}}
	c := ix.ClassCondition("example/Gated")
	if c.Outcome != spring.ConditionUnknown || !strings.Contains(c.Why, "fixture.on") || !strings.Contains(c.Why, "JAVA_TOOL_OPTIONS") {
		t.Fatalf("want unknown naming fixture.on and the reference failure, got %+v", c)
	}
	rep, _ := assess(tryOptions{Path: jar, Reference: ix.Reference})
	for _, op := range rep.Operations {
		if op.Name == "GET /gated" && op.Verdict == verdictConvertible {
			t.Fatalf("GET /gated credited under a reference that did not load:\n%s", renderTry(rep))
		}
	}
}

// A condition's reason names the property, never the value the
// reference configuration gives it: --config-env values are not echoed.
func TestTryConditionReasonDoesNotEchoReferenceValues(t *testing.T) {
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java":    condApp,
		"example/Always.java": condAlways,
		"example/Gated.java":  condGated(`@ConditionalOnProperty(prefix = "fixture", name = "mode", havingValue = "fast")`),
	}, nil, nil)
	app, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"s3cr3t-value", "FALSE"} {
		ix := &spring.Index{App: app, Reference: &spring.ReferenceConfig{Environ: []string{"FIXTURE_MODE=" + value}}}
		c := ix.ClassCondition("example/Gated")
		if c.Outcome != spring.ConditionInactive || strings.Contains(c.Why, value) || !strings.Contains(c.Why, "fixture.mode") {
			t.Fatalf("want inactive naming fixture.mode without its value %q, got %+v", value, c)
		}
	}
}

// A JNDI provider named in the reference configuration is the runtime's:
// the condition stays unknown, and says why.
func TestTryJndiConditionWithAFactoryStaysUnknown(t *testing.T) {
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java":    condApp,
		"example/Always.java": condAlways,
		"example/Gated.java":  condGated(`@ConditionalOnJndi`),
	}, nil, nil)
	app, err := appjar.Load(jar, nil)
	if err != nil {
		t.Fatal(err)
	}
	ix := &spring.Index{App: app, Reference: &spring.ReferenceConfig{SystemProperties: []string{"java.naming.factory.initial=example.Factory"}}}
	if c := ix.ClassCondition("example/Gated"); c.Outcome != spring.ConditionUnknown || !strings.Contains(c.Why, "JNDI") {
		t.Fatalf("want unknown naming JNDI, got %+v", c)
	}
	ix = &spring.Index{App: app, Reference: &spring.ReferenceConfig{}}
	if c := ix.ClassCondition("example/Gated"); c.Outcome != spring.ConditionInactive {
		t.Fatalf("with no provider anywhere, want inactive, got %+v", c)
	}
}
