// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"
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
		// YAML 1.1 reads the key on as the boolean true, so the key is not the one asked for.
		{name: "yaml_key_is_a_boolean", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.yml": "fixture:\n  on: true\n"}, jago: unknown,
			text: []string{"fixture.on"}},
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
		// Only the packaged base configuration is the reference. Anything that
		// can supply the property from elsewhere in the packaged files leaves
		// the decision to a boot, and the text names why.
		{name: "profile_file", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application-default.properties": "fixture.on=true\n"}, registered: true, jago: unknown,
			text: []string{"application-default.properties"}},
		{name: "placeholder_value", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "fixture.on=${FIXTURE_ON:true}\n"}, registered: true, jago: unknown,
			text: []string{"fixture.on"}},
		{name: "relaxed_key_spelling", annotation: `@ConditionalOnProperty("fixture.some-flag")`,
			resources: map[string]string{"application.properties": "fixture.someFlag=true\n"}, registered: true, jago: unknown,
			text: []string{"fixture.some-flag"}},
		{name: "config_import", annotation: `@ConditionalOnProperty("fixture.on")`,
			resources: map[string]string{"application.properties": "spring.config.import=optional:file:./extra.properties\n"}, jago: unknown,
			text: []string{"spring.config.import"}},
		// The JVM running a different Java is not the packaged configuration.
		{name: "java_version", annotation: `@ConditionalOnJava(JavaVersion.SEVENTEEN)`, registered: true, jago: unknown,
			text: []string{"ConditionalOnJava"}},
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
