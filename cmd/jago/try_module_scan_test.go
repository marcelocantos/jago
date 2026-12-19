// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const moduleFixtureAPI = `package %s;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("%s") public String get() { return "%s"; }
}`

func fixtureModule(t *testing.T, fixture springFixture, name string, sources, resources map[string]string) string {
	t.Helper()
	return fixtureModuleDirs(t, fixture, name, sources, resources, true)
}

// fixtureModuleDirs builds a jar of the sources. With directories false the
// jar has no directory records, as a jar built by many tools has: a
// class-path scan that starts from a directory name does not find it.
func fixtureModuleDirs(t *testing.T, fixture springFixture, name string, sources, resources map[string]string, directories bool) string {
	t.Helper()
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	fixture.compile(t, classes, sources)
	files := make(map[string]string)
	for name, body := range resources {
		files[name] = body
	}
	err := filepath.WalkDir(classes, func(name string, entry os.DirEntry, err error) error {
		if err != nil || name == classes {
			return err
		}
		rel, err := filepath.Rel(classes, name)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if directories {
				files[filepath.ToSlash(rel)+"/"] = ""
			}
			return nil
		}
		body, err := os.ReadFile(name)
		if err == nil {
			files[filepath.ToSlash(rel)] = string(body)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, name)
	if err := writeZip(lib, files); err != nil {
		t.Fatal(err)
	}
	return lib
}

func moduleWitness(request, annotations string) string {
	main := strings.Replace(bootDumpMain, `System.out.println("MAP done");`, fmt.Sprintf(`
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var req = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "%s")).build();
      var result = java.net.http.HttpClient.newHttpClient().send(req, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("RESULT=" + result.statusCode() + " " + result.body());
`, request), 1)
	return "package example;\nimport org.springframework.boot.autoconfigure.SpringBootApplication;\n" +
		"import org.springframework.context.annotation.*;\n@SpringBootApplication " + annotations + " public class App {" + main + "}"
}

func TestTryModuleScanAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	t.Run("nested_module", func(t *testing.T) {
		t.Parallel()
		lib := fixtureModule(t, fixture, "feature.jar", map[string]string{
			"example/feature/Api.java": fmt.Sprintf(moduleFixtureAPI, "example.feature", "/module", "nested module"),
		}, nil)
		jar := fixture.jar(t, "example.App", map[string]string{"example/App.java": moduleWitness("/module", "")},
			nil, map[string]string{"BOOT-INF/lib/feature.jar": lib})
		checkModuleFixture(t, fixture, jar, []string{lib}, "/module", "RESULT=200 nested module", verdictConvertible)
	})
	t.Run("literal_import", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/imported", "@Import(remote.Api.class)"),
			"remote/Api.java":  fmt.Sprintf(moduleFixtureAPI, "remote", "/imported", "imported"),
		}, nil, nil)
		checkModuleFixture(t, fixture, jar, nil, "/imported", "RESULT=200 imported", verdictConvertible)
	})
	t.Run("literal_component_scan", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/scanned", `@ComponentScan("remote")`),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/outside", "outside the replacement scan"),
			"remote/Api.java":  fmt.Sprintf(moduleFixtureAPI, "remote", "/scanned", "scanned"),
		}, nil, nil)
		checkModuleFixture(t, fixture, jar, nil, "/scanned", "RESULT=200 scanned", verdictConvertible)
	})
	t.Run("packaged_property_source", func(t *testing.T) {
		t.Parallel()
		lib := fixtureModule(t, fixture, "settings.jar", map[string]string{
			"example/feature/Settings.java": `package example.feature;
import org.springframework.context.annotation.*;
@Configuration @PropertySource("classpath:feature.properties")
public class Settings {}`,
		}, map[string]string{"feature.properties": "fixture.message=from the nested jar\n"})
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/property", ""),
			"example/Api.java": `package example;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @Value("${fixture.message}") String message;
  @GetMapping("/property") public String get() { return message; }
}`,
		}, nil, map[string]string{"BOOT-INF/lib/settings.jar": lib})
		rep := checkModuleFixture(t, fixture, jar, []string{lib}, "/property", "RESULT=200 from the nested jar", verdictUnconfirmed)
		if !strings.Contains(renderTry(rep), "Packaged @PropertySource: classpath:feature.properties needs Go configuration binding") {
			t.Fatal("the report did not explain why property binding needs evidence")
		}
	})
	t.Run("filter_registration", func(t *testing.T) {
		t.Parallel()
		_, libs := fixture.classpath()
		extra := make(map[string]string)
		for _, file := range filepath.SplitList(fixture.cp) {
			name := filepath.Base(file)
			if strings.HasPrefix(name, "spring-boot-web-server-") || strings.HasPrefix(name, "spring-boot-servlet-") ||
				strings.HasPrefix(name, "tomcat-embed-core-") {
				if libs["BOOT-INF/lib/"+name] == "" {
					extra["BOOT-INF/lib/"+name] = file
				}
			}
		}
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/filtered", ""),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/filtered", "filtered"),
			"example/Web.java": `package example;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.*;
import jakarta.servlet.*;
import java.io.IOException;
@Configuration public class Web {
  @Bean FilterRegistrationBean<Gate> filter() { return new FilterRegistrationBean<>(new Gate()); }
}
class Gate implements Filter {
  public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain) throws IOException, ServletException {
    System.out.println("INVOKED=filter");
    if (Boolean.getBoolean("fixture.native")) System.loadLibrary("example_filter");
    chain.doFilter(req, res);
  }
}`,
		}, nil, extra)
		rep := checkModuleFixture(t, fixture, jar, nil, "/filtered", "INVOKED=filter", verdictBlocked)
		if !hasBlockerAt(rep.Operations[0], "example/Gate") {
			t.Fatal("installed filter did not enter the closure")
		}
	})
	t.Run("error_controller", func(t *testing.T) {
		t.Parallel()
		extra := make(map[string]string)
		for _, file := range filepath.SplitList(fixture.cp) {
			if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
				extra["BOOT-INF/lib/"+name] = file
			}
		}
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/error", ""),
			"example/Api.java": `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.web.bind.annotation.*;
@RestController public class Api implements ErrorController {
  @GetMapping("/error") public String get() { return "custom error"; }
}`,
		}, nil, extra)
		checkModuleFixture(t, fixture, jar, nil, "/error", "RESULT=200 custom error", "")
	})
	t.Run("exception_copies", func(t *testing.T) {
		// A rival copy is a class of the same name with a different body.
		// Boot loads the first jar of classpath.idx, so the answer follows
		// the order of the index, and jago has to name both copies.
		for _, tc := range []struct {
			name        string
			rival, flip bool
			want        string
		}{
			{name: "same", want: "first"},
			{name: "rival", rival: true, want: "first"},
			{name: "rival_reversed", rival: true, flip: true, want: "second"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				const problem = `package example;
public class Problem extends RuntimeException { public Problem() { super("%s"); } }`
				first := fixtureModule(t, fixture, "first.jar", map[string]string{"example/Problem.java": fmt.Sprintf(problem, "first")}, nil)
				second := first
				if tc.rival {
					second = fixtureModule(t, fixture, "second.jar", map[string]string{"example/Problem.java": fmt.Sprintf(problem, "second")}, nil)
				}
				index := "- \"BOOT-INF/lib/first.jar\"\n- \"BOOT-INF/lib/second.jar\"\n"
				path := []string{first, second}
				if tc.flip {
					index = "- \"BOOT-INF/lib/second.jar\"\n- \"BOOT-INF/lib/first.jar\"\n"
					path = []string{second, first}
				}
				appFixture := fixture
				appFixture.cp = path[0] + string(os.PathListSeparator) + fixture.cp
				jar := appFixture.jar(t, "example.App", map[string]string{
					"example/App.java": moduleWitness("/throws", ""),
					"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("/throws") public String get() { throw new Problem(); }
  @ExceptionHandler(Problem.class) public String handle(Problem err) { return ((Throwable) err).getMessage(); }
}`,
				}, map[string][]byte{"BOOT-INF/classpath.idx": []byte(index)},
					map[string]string{"BOOT-INF/lib/first.jar": first, "BOOT-INF/lib/second.jar": second})
				rep := checkModuleFixture(t, fixture, jar, path, "/throws", "RESULT=200 "+tc.want, "")
				text := renderTry(rep)
				if !tc.rival {
					if strings.Contains(text, "differing definitions") {
						t.Fatalf("byte-identical copies reported as a conflict:\n%s", text)
					}
					return
				}
				checkConflictNamed(t, text, "example/Problem", path[0], path[1], jarClassDigest(t, path[0], "example/Problem.class"), jarClassDigest(t, path[1], "example/Problem.class"))
			})
		}
	})
}

func checkModuleFixture(t *testing.T, fixture springFixture, jar string, libs []string, route, result, verdict string) *tryReport {
	t.Helper()
	jvm, bootErr := fixture.boot(t, jar, "example.App", libs)
	if bootErr != nil || !strings.Contains(jvm, result+"\n") || !strings.Contains(jvm, "GET ["+route+"]") {
		t.Fatalf("JVM mapping or request mismatch: %v\n%s", bootErr, jvm)
	}
	rep, err := assess(tryOptions{Path: jar})
	t.Log("\n" + renderTry(rep))
	if err != nil || rep.Status != "complete" || len(rep.Operations) != 1 || rep.Operations[0].Name != "GET "+route ||
		verdict == "" && rep.Operations[0].Verdict == verdictUnconfirmed || verdict != "" && rep.Operations[0].Verdict != verdict {
		t.Fatalf("want a decided GET %s, got %v", route, err)
	}
	return rep
}

func TestTryScanFiltersAgainstJVM(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	t.Run("named_filter", func(t *testing.T) {
		t.Parallel()
		lib := fixtureModule(t, fixture, "feature.jar", map[string]string{
			"example/feature/Gate.java": `package example.feature;
import jakarta.inject.Named;
import jakarta.servlet.*;
import java.io.IOException;
@Named public class Gate implements Filter {
  public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain) throws IOException, ServletException {
    System.out.println("INVOKED=named-filter");
    if (Boolean.getBoolean("fixture.native")) System.loadLibrary("fixture_gate");
    chain.doFilter(req, res);
  }
}`,
		}, nil)
		extra := map[string]string{"BOOT-INF/lib/feature.jar": lib}
		for _, file := range filepath.SplitList(fixture.cp) {
			if name := filepath.Base(file); strings.HasPrefix(name, "tomcat-embed-core-") || strings.HasPrefix(name, "jakarta.inject-api-") {
				extra["BOOT-INF/lib/"+name] = file
			}
		}
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/visible", ""),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/visible", "visible"),
		}, nil, extra)
		rep := checkModuleFixture(t, fixture, jar, []string{lib}, "/visible", "INVOKED=named-filter", verdictBlocked)
		if !hasBlockerAt(rep.Operations[0], "example/feature/Gate") {
			t.Fatal("Spring's installed filter did not enter the operation closure")
		}
	})
	t.Run("boot_excludes_auto_configuration", func(t *testing.T) {
		t.Parallel()
		lib := fixtureModule(t, fixture, "feature.jar", map[string]string{
			"example/feature/Hidden.java": `package example.feature;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.web.bind.annotation.*;
@AutoConfiguration @RestController public class Hidden {
  @GetMapping("/hidden") public String hidden() { return "hidden"; }
}`,
		}, nil)
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/hidden", ""),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/visible", "visible"),
		}, nil, map[string]string{"BOOT-INF/lib/feature.jar": lib})
		jvm, err := fixture.boot(t, jar, "example.App", []string{lib})
		if err != nil || !strings.Contains(jvm, "RESULT=404 ") || strings.Contains(jvm, "GET [/hidden]") || !strings.Contains(jvm, "GET [/visible]") {
			t.Fatalf("Spring's Boot scan did not exclude the auto-configuration: %v\n%s", err, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		t.Log("\n" + renderTry(rep))
		if err != nil || rep.Status != "complete" || len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /visible" || !rep.Operations[0].WouldConvert {
			t.Fatalf("want only the visible route, got %v", err)
		}
	})
	t.Run("custom_exclude_is_named", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/hidden", `@ComponentScan(excludeFilters = @ComponentScan.Filter(type = FilterType.CUSTOM, classes = Drop.class))`),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/visible", "visible"),
			"example/Hidden.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Hidden { @GetMapping("/hidden") public String hidden() { return "hidden"; } }`,
			"example/Drop.java": `package example;
import org.springframework.core.type.classreading.*;
import org.springframework.core.type.filter.TypeFilter;
public class Drop implements TypeFilter {
  public boolean match(MetadataReader reader, MetadataReaderFactory factory) {
    return reader.getClassMetadata().getClassName().equals("example.Hidden");
  }
}`,
		}, nil, nil)
		jvm, err := fixture.boot(t, jar, "example.App", nil)
		if err != nil || !strings.Contains(jvm, "RESULT=404 ") || !strings.Contains(jvm, "GET [/visible]") {
			t.Fatalf("custom Spring filter did not exclude /hidden: %v\n%s", err, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "example/Drop")
	})
	t.Run("literal_annotation_filters", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/visible", `@ComponentScan(useDefaultFilters = false,
  includeFilters = @ComponentScan.Filter(Select.class), excludeFilters = @ComponentScan.Filter(Skip.class))`),
			"example/Select.java": "package example; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Select {}",
			"example/Skip.java":   "package example; import java.lang.annotation.*; @Retention(RetentionPolicy.RUNTIME) public @interface Skip {}",
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@Select @RestController public class Api { @GetMapping("/visible") public String visible() { return "visible"; } }`,
			"example/Hidden.java": `package example;
import org.springframework.web.bind.annotation.*;
@Select @Skip @RestController public class Hidden { @GetMapping("/hidden") public String hidden() { return "hidden"; } }`,
			"example/DefaultOnly.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class DefaultOnly { @GetMapping("/default") public String hidden() { return "default"; } }`,
		}, nil, nil)
		jvm, err := fixture.boot(t, jar, "example.App", nil)
		if err != nil || !strings.Contains(jvm, "RESULT=200 visible") || strings.Contains(jvm, "GET [/hidden]") || strings.Contains(jvm, "GET [/default]") {
			t.Fatalf("Spring annotation filter result differs: %v\n%s", err, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || rep.Status != "complete" || len(rep.Operations) != 1 || rep.Operations[0].Name != "GET /visible" || !rep.Operations[0].WouldConvert {
			t.Fatalf("Jago disagrees with the JVM scan: %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("application_type_exclude_is_named", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/visible", ""),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/visible", "visible"),
			"example/Config.java": `package example;
import org.springframework.boot.context.TypeExcludeFilter;
import org.springframework.context.annotation.*;
@Configuration public class Config {
  @Bean TypeExcludeFilter appFilter() {
    System.out.println("REGISTERED=app-filter");
    return new Gate();
  }
}
class Gate extends TypeExcludeFilter {
  public boolean equals(Object other) { return other instanceof Gate; }
  public int hashCode() { return Gate.class.hashCode(); }
}`,
		}, nil, nil)
		jvm, err := fixture.boot(t, jar, "example.App", nil)
		if err != nil || !strings.Contains(jvm, "REGISTERED=app-filter") || !strings.Contains(jvm, "RESULT=200 visible") {
			t.Fatalf("Spring did not install the TypeExcludeFilter bean: %v\n%s", err, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "example/Gate")
	})
	// The bean method returns Object, so only the allocation, which the
	// class-file reader follows through the local variable, says what it
	// provides. (Spring itself refuses a bare TypeExcludeFilter, which has
	// no hashCode, so there is no JVM boot to compare: the test pins what
	// the analysis reads.)
	t.Run("application_type_exclude_through_a_local_is_named", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": moduleWitness("/visible", ""),
			"example/Api.java": fmt.Sprintf(moduleFixtureAPI, "example", "/visible", "visible"),
			"example/Config.java": `package example;
import org.springframework.boot.context.TypeExcludeFilter;
import org.springframework.context.annotation.*;
@Configuration public class Config {
  @Bean Object appFilter() {
    TypeExcludeFilter filter = new TypeExcludeFilter();
    System.out.println("REGISTERED=app-filter");
    return filter;
  }
}`,
		}, nil, nil)
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "example/Config.appFilter: @Bean provides a TypeExcludeFilter")
	})
}
