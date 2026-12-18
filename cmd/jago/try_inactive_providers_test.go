// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// Spring applies an auto-configuration's class-level conditions before
// it registers anything from it, so one whose condition is false on the
// packaged class path is never loaded and cannot be an unsupported
// provider. A listener registered through spring.factories is
// instantiated directly: the same condition on it means nothing, so it
// stays refused. A condition the jar alone cannot decide (a property
// with no reference configuration) keeps the provider refused. Spring
// Boot 3 and later never read spring.factories' EnableAutoConfiguration
// key, so a provider listed only there is not registered either. The
// JVM boot is the witness for all of them.
func TestTryInactiveProvidersAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	const absent = `@org.springframework.boot.autoconfigure.condition.ConditionalOnClass(name="absent.Type")`
	lib := fixtureModule(t, fixture, "public-gated.jar", map[string]string{
		"lib/Gated.java": "package lib;\n" + absent + `
@org.springframework.boot.autoconfigure.AutoConfiguration public class Gated {
  public Gated() { System.out.println("GATED_RAN"); }
}`,
		"lib/Open.java": `package lib;
@org.springframework.boot.autoconfigure.AutoConfiguration public class Open {
  public Open() { System.out.println("OPEN_RAN"); }
}`,
		"lib/ByProperty.java": `package lib;
@org.springframework.boot.autoconfigure.condition.ConditionalOnProperty(name="lib.on", havingValue="true")
@org.springframework.boot.autoconfigure.AutoConfiguration public class ByProperty {
  public ByProperty() { System.out.println("BY_PROPERTY_RAN"); }
}`,
		"lib/Legacy.java": `package lib;
@org.springframework.context.annotation.Configuration public class Legacy {
  public Legacy() { System.out.println("LEGACY_RAN"); }
}`,
		"lib/Listener.java": "package lib;\n" + absent + `
public class Listener implements org.springframework.context.ApplicationListener<org.springframework.context.event.ContextRefreshedEvent> {
  public Listener() { System.out.println("LISTENER_RAN"); }
  public void onApplicationEvent(org.springframework.context.event.ContextRefreshedEvent e) {}
}`,
	}, map[string]string{
		"META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": "lib.Gated\nlib.Open\nlib.ByProperty\n",
		"META-INF/spring.factories": "org.springframework.context.ApplicationListener=lib.Listener\n" +
			"org.springframework.boot.autoconfigure.EnableAutoConfiguration=lib.Legacy\n",
	})
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + bootDumpMain + "}",
		"example/Api.java": "package example; import org.springframework.web.bind.annotation.*; " +
			`@RestController public class Api { @GetMapping("/gated") public String get() { return "ok"; } }`,
	}, nil, map[string]string{"BOOT-INF/lib/public-gated.jar": lib})
	jvm, err := fixture.boot(t, jar, "example.App", []string{lib})
	if err != nil || strings.Contains(jvm, "GATED_RAN") || !strings.Contains(jvm, "OPEN_RAN") ||
		strings.Contains(jvm, "BY_PROPERTY_RAN") || !strings.Contains(jvm, "LISTENER_RAN") || strings.Contains(jvm, "LEGACY_RAN") {
		t.Fatalf("the JVM did not register the providers as this test assumes: %v\n%s", err, jvm)
	}
	// The reference configuration here is the one the JVM above started
	// with: nothing outside the jar.
	rep, err := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{}})
	t.Log("\n" + renderTry(rep))
	checkUnconfirmed(t, rep, err, "unsupported provider lib.Open")
	for provider, why := range map[string]string{
		"lib.Gated":      "its class condition is false on this class path",
		"lib.ByProperty": "lib.on is not set in the reference configuration",
		"lib.Legacy":     "Boot 4 does not read spring.factories' EnableAutoConfiguration key",
	} {
		if strings.Contains(rep.Diagnostic, "unsupported provider "+provider) {
			t.Errorf("%s was refused, but Spring never registers it: %s", provider, why)
		}
	}
	if !strings.Contains(rep.Diagnostic, "unsupported provider lib.Listener") {
		t.Error("a spring.factories listener was admitted for a class condition Spring does not apply to it")
	}
	// Without a reference configuration the property condition is not
	// decided, so the provider stays refused.
	rep, err = assess(tryOptions{Path: jar, NoReference: true})
	checkUnconfirmed(t, rep, err, "unsupported provider lib.ByProperty")
	if strings.Contains(rep.Diagnostic, "unsupported provider lib.Gated") {
		t.Error("a class condition the class path decides needs no reference configuration")
	}
}
