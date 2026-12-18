// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

func TestTryRESTConfigurationAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	t.Run("ContextPath", func(t *testing.T) {
		t.Parallel()
		checkPackagedContextPath(t, fixture)
	})
	t.Run("NestedProvider", func(t *testing.T) {
		t.Parallel()
		checkNestedProviders(t, fixture)
	})
	t.Run("TransactionalCDI", func(t *testing.T) {
		t.Parallel()
		checkTransactionalCDIMetadata(t, fixture)
	})
}

func checkPackagedContextPath(t *testing.T, fixture springFixture) {
	t.Helper()
	for _, tc := range []struct {
		name, context, profile string
		resources              map[string][]byte
		args, env              []string // what the JVM is started with: also the reference configuration
		refusal                bool
	}{
		{
			name: "Properties", context: "/v2",
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.servlet.context-path=/v2/\n")},
		},
		{
			name: "YAML", context: "/v2",
			resources: map[string][]byte{"BOOT-INF/classes/application.yaml": []byte("server:\n  servlet:\n    context-path: /v2\n")},
		},
		{
			name: "ProfileFile", context: "/override", profile: "test",
			resources: map[string][]byte{
				"BOOT-INF/classes/application.properties":      []byte("server.servlet.context-path=/v2\n"),
				"BOOT-INF/classes/application-test.properties": []byte("server.servlet.context-path=/override\n"),
			},
		},
		{
			name: "ProfileDocument", context: "/override", profile: "test",
			resources: map[string][]byte{"BOOT-INF/classes/application.yml": []byte(
				"server.servlet.context-path: /v2\n---\nspring.config.activate.on-profile: test\nserver.servlet.context-path: /override\n")},
		},
		{
			name: "ExternalImport", context: "/v2", refusal: true,
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte(
				"server.servlet.context-path=/v2\nspring.config.import=optional:file:./outside.properties\n")},
		},
		{
			name: "Placeholder", context: "/v2",
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte(
				"server.servlet.context-path=${public.prefix:/v2}\n")},
		},
		{
			// A packaged value that outside configuration replaces.
			name: "EnvironmentReplacesPackaged", context: "/env", env: []string{"SERVER_SERVLET_CONTEXT_PATH=/env"},
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.servlet.context-path=/v2\n")},
		},
		{
			// No packaged value, and outside configuration sets one.
			name: "EnvironmentSetsAbsent", context: "/env", env: []string{"SERVER_SERVLET_CONTEXT_PATH=/env"},
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte("greeting=hello\n")},
		},
		{
			name: "CommandLineSetsAbsent", context: "/cli", args: []string{"--server.servlet.context-path=/cli"},
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte("greeting=hello\n")},
		},
		{
			name: "ApplicationJSONSetsAbsent", context: "/json", env: []string{`SPRING_APPLICATION_JSON={"server":{"servlet":{"context-path":"/json"}}}`},
			resources: map[string][]byte{"BOOT-INF/classes/application.properties": []byte("greeting=hello\n")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			main := strings.Replace(bootDumpMain, "System.out.println(\"MAP done\");", `
      var server = ((org.springframework.boot.web.server.context.WebServerApplicationContext) ctx).getWebServer();
      var connector = ((org.springframework.boot.tomcat.TomcatWebServer) server).getTomcat().getConnector();
      var protocol = (org.apache.coyote.AbstractProtocol<?>) connector.getProtocolHandler();
      System.out.println("BOUND=" + protocol.getAddress().getHostAddress());
      var http = java.net.http.HttpClient.newHttpClient();
      for (String path : new String[]{"/local", "`+tc.context+`/local", "`+tc.context+`/"}) {
        var request = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + server.getPort() + path)).GET().build();
        var response = http.send(request, java.net.http.HttpResponse.BodyHandlers.ofString());
        System.out.println("HTTP " + path + " " + response.statusCode() + (response.statusCode() == 200 ? " " + response.body() : ""));
      }`, 1)
			reference := &spring.ReferenceConfig{Args: []string{"--server.port=0"}, Environ: tc.env}
			if tc.profile != "" {
				main = strings.Replace(main, `"--server.port=0",`, `"--server.port=0", "--spring.profiles.active=`+tc.profile+`",`, 1)
				reference.Args = append(reference.Args, "--spring.profiles.active="+tc.profile)
			}
			for _, arg := range tc.args {
				main = strings.Replace(main, `"--server.port=0",`, `"--server.port=0", "`+arg+`",`, 1)
				reference.Args = append(reference.Args, arg)
			}
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": "package example;\n" +
					"@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + main + "}",
				"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("/local") public String get() { return "local"; }
  @GetMapping("/") public String root() { return "root"; }
}`,
			}, tc.resources, nil)
			jvm, jerr := fixture.bootEnv(t, jar, "example.App", nil, tc.env)
			if jerr != nil || !strings.Contains(jvm, "BOUND=127.0.0.1\n") || !strings.Contains(jvm, "CONTEXT="+tc.context+"\n") ||
				!strings.Contains(jvm, "HTTP /local 404\n") ||
				!strings.Contains(jvm, "HTTP "+tc.context+"/local 200 local\n") ||
				!strings.Contains(jvm, "HTTP "+tc.context+"/ 200 root\n") {
				t.Fatalf("JVM: %v\n%s", jerr, jvm)
			}
			rep, err := assess(tryOptions{Path: jar, Reference: reference})
			if tc.refusal {
				checkUnconfirmed(t, rep, err, "context-path")
				return
			}
			if err != nil || rep.Status != "complete" || rep.Totals.WouldConvert != 2 ||
				rep.Operations[0].Name != "GET "+tc.context+"/" || rep.Operations[1].Name != "GET "+tc.context+"/local" {
				t.Fatalf("want the two JVM routes with positive verdicts, got %v and %+v, gaps %v", err, rep.Operations, rep.Gaps)
			}
		})
	}
}

func checkNestedProviders(t *testing.T, fixture springFixture) {
	t.Helper()
	for _, tc := range []struct {
		name, provider string
		refusal        bool
	}{
		{"OneDottedBoundary", "org.springdoc.Provider$Container.Nested", false},
		{"TwoDottedBoundaries", "org.springdoc.Provider.Container.Nested", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkNestedAutoConfiguration(t, fixture, tc.provider, tc.refusal)
		})
	}
}

func checkNestedAutoConfiguration(t *testing.T, fixture springFixture, provider string, refusal bool) {
	t.Helper()
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	fixture.compile(t, classes, map[string]string{
		"org/springdoc/Provider.java": `package org.springdoc;
public class Provider {
  public static class Container {
    @org.springframework.boot.autoconfigure.AutoConfiguration
    public static class Nested {
      public Nested() { System.out.println("NESTED_PROVIDER"); }
    }
  }
}`,
	})
	lib := filepath.Join(dir, "nested-provider.jar")
	files := map[string]string{"META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": provider + "\n"}
	for _, name := range []string{"Provider", "Provider$Container", "Provider$Container$Nested"} {
		name = "org/springdoc/" + name + ".class"
		body, err := os.ReadFile(filepath.Join(classes, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(body)
	}
	if err := writeZip(lib, files); err != nil {
		t.Fatal(err)
	}
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n" +
			"@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + bootDumpMain + "}",
		"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "local"; } }`,
	}, nil, map[string]string{"BOOT-INF/lib/" + filepath.Base(lib): lib})
	jvm, jerr := fixture.boot(t, jar, "example.App", []string{lib})
	rep, err := assess(tryOptions{Path: jar})
	if refusal {
		if jerr == nil || !strings.Contains(jvm, "Unable to read meta-data for class "+provider) {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		checkUnconfirmed(t, rep, err, provider)
		return
	}
	if jerr != nil || !strings.Contains(jvm, "MAP {GET [/local]}") || !strings.Contains(jvm, "NESTED_PROVIDER") {
		t.Fatalf("JVM: %v\n%s", jerr, jvm)
	}
	if err != nil || rep.Status != "complete" || rep.Totals.WouldConvert != 1 {
		t.Fatalf("want GET /local convertible after resolving Boot's nested provider, got %v and %+v, gaps %v", err, rep.Operations, rep.Gaps)
	}
}

func checkTransactionalCDIMetadata(t *testing.T, fixture springFixture) {
	t.Helper()
	// Use the same Jakarta Transactions artifact on both the witness
	// classpath and the assessment classpath.
	var libs map[string]string
	for _, file := range filepath.SplitList(fixture.cp) {
		if name := filepath.Base(file); strings.HasPrefix(name, "jakarta.transaction-api-") {
			libs = map[string]string{"BOOT-INF/lib/" + name: file}
			break
		}
	}
	if libs == nil {
		t.Fatal("the PetClinic fixture lacks its Jakarta Transactions dependency")
	}
	for _, cdiPresent := range []bool{false, true} {
		name := "Absent"
		if cdiPresent {
			name = "Present"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			main := strings.Replace(bootDumpMain, "System.out.println(\"MAP done\");", `
      for (String name : new String[]{"jakarta.interceptor.InterceptorBinding", "jakarta.enterprise.util.Nonbinding"}) {
        try { Class.forName(name); System.out.println("CDI present " + name); }
        catch (ClassNotFoundException absent) { System.out.println("CDI absent " + name); }
      }`, 1)
			sources := map[string]string{
				"example/App.java": "package example;\n" +
					"@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + main + "}",
				"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController @jakarta.transaction.Transactional public class Api {
  @GetMapping("/local") public String get() { return "local"; }
}`,
			}
			if cdiPresent {
				sources["jakarta/interceptor/InterceptorBinding.java"] = `package jakarta.interceptor;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.ANNOTATION_TYPE)
public @interface InterceptorBinding {}`
				sources["jakarta/enterprise/util/Nonbinding.java"] = `package jakarta.enterprise.util;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.METHOD)
public @interface Nonbinding {}`
			}
			jar := fixture.jar(t, "example.App", sources, nil, libs)
			jvm, jerr := fixture.boot(t, jar, "example.App", nil)
			if jerr != nil || !strings.Contains(jvm, "MAP {GET [/local]} -> example.Api#get") ||
				!strings.Contains(jvm, "CDI "+strings.ToLower(name)+" jakarta.interceptor.InterceptorBinding") ||
				!strings.Contains(jvm, "CDI "+strings.ToLower(name)+" jakarta.enterprise.util.Nonbinding") {
				t.Fatalf("JVM: %v\n%s", jerr, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			if err != nil || rep.Status != "complete" || len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /local" ||
				rep.Operations[0].Verdict == verdictUnconfirmed {
				t.Fatalf("want a verdict on the JVM mapping with CDI metadata %s, got %v and %+v, gaps %v", name, err, rep.Operations, rep.Gaps)
			}
		})
	}
}
