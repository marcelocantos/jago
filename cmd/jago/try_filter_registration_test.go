// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// requestsWitness is moduleWitness for several requests: each one is
// sent in turn after the mappings are dumped, and its status is printed
// as "REQ <path> <status>". The filters and controllers print their own
// lines while the request is served.
func requestsWitness(requests ...string) string {
	var send strings.Builder
	for i, request := range requests {
		fmt.Fprintf(&send, `
      var req%[1]d = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "%[2]s")).build();
      var result%[1]d = java.net.http.HttpClient.newHttpClient().send(req%[1]d, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("REQ %[2]s " + result%[1]d.statusCode());
      System.out.println("BODY %[2]s " + result%[1]d.body().replaceAll("\"timestamp\":[^,]*,", ""));
`, i, request)
	}
	main := strings.Replace(bootDumpMain, `System.out.println("MAP done");`,
		`String port = ctx.getEnvironment().getProperty("local.server.port");`+send.String(), 1)
	return "package example;\nimport org.springframework.boot.autoconfigure.SpringBootApplication;\n" +
		"import org.springframework.context.annotation.*;\n@SpringBootApplication public class App {" + main + "}"
}

// filterJars are the Boot web-server jars a FilterRegistrationBean
// needs on the nested class path.
func filterJars(fixture springFixture) map[string]string {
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
	return extra
}

const filterGate = `
class Gate implements Filter {
  public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain) throws IOException, ServletException {
    System.out.println("INVOKED=filter " + req.getDispatcherType() + " " + ((HttpServletRequest) req).getRequestURI());
    if (Boolean.getBoolean("fixture.native")) System.loadLibrary("example_filter");
    chain.doFilter(req, res);
  }
}
class OnceGate extends org.springframework.web.filter.OncePerRequestFilter {
  protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain) throws IOException, ServletException {
    System.out.println("INVOKED=filter " + req.getDispatcherType() + " " + req.getRequestURI());
    if (Boolean.getBoolean("fixture.native")) System.loadLibrary("example_filter");
    chain.doFilter(req, res);
  }
}`

const filterImports = `package example;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.*;
import jakarta.servlet.*;
import jakarta.servlet.http.*;
import java.io.IOException;
import java.util.*;
`

// filterAPI serves three routes: two under /x and one outside it.
// /x/boom fails with sendError, which Tomcat answers by dispatching to
// /error.
const filterAPI = `package example;
import org.springframework.web.bind.annotation.*;
import jakarta.servlet.http.HttpServletResponse;
@RestController public class Api {
  @GetMapping("/x/ok") public String ok() { return "ok"; }
  @GetMapping("/other") public String other() { return "other"; }
  @GetMapping("/x/boom") public String boom(HttpServletResponse res) throws java.io.IOException { res.sendError(418, "teapot"); return null; }
}`

func filterLines(jvm string) []string {
	var out []string
	for _, line := range strings.Split(jvm, "\n") {
		if strings.HasPrefix(line, "INVOKED=") || strings.HasPrefix(line, "REQ ") {
			out = append(out, line)
		}
	}
	return out
}

// A registration is decided as the registration rt/web runs: the filter
// belongs to the closure of the operations its patterns and dispatcher
// types select, the JVM witness says where it ran, and what the model
// cannot represent is refused by name.
func TestTryFilterRegistrationAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	const (
		all  = "/x/ok /other /x/boom"
		xs   = "/x/ok /x/boom"
		none = ""
	)
	cases := []struct {
		name, registration string
		filter             string   // the filter class, default example/Gate
		jvm                []string // the filter's invocations and each request's status
		gate               string   // the operations whose closure holds the filter
		exact              bool     // the filter runs for REQUEST alone: the closure is exactly where it ran
	}{
		{name: "ordinary", registration: `@Bean FilterRegistrationBean<Gate> filter() { return new FilterRegistrationBean<>(new Gate()); }`,
			// The round-3 fault: the filter runs once, for REQUEST, and not
			// again for the error dispatch.
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"INVOKED=filter REQUEST /other", "REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418"},
			gate: all, exact: true},
		{name: "request_patterns", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setOrder(5);
    reg.setUrlPatterns(List.of("/x/*"));
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418"},
			gate: xs, exact: true},
		{name: "exact_patterns", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setUrlPatterns(Arrays.asList("/other", "/x/ok"));
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"INVOKED=filter REQUEST /other", "REQ /other 200",
				"REQ /x/boom 418"},
			gate: "/x/ok /other", exact: true},
		{name: "suffix_pattern", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setUrlPatterns(Collections.singletonList("*.json"));
    return reg;
  }`,
			jvm:  []string{"REQ /x/ok 200", "REQ /other 200", "REQ /x/boom 418"},
			gate: none, exact: true},
		// setUrlPatterns replaces what addUrlPatterns added; the other way
		// round keeps both.
		{name: "add_then_set", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.addUrlPatterns("/other");
    reg.setUrlPatterns(List.of("/x/*"));
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418"},
			gate: xs, exact: true},
		{name: "set_then_add", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setUrlPatterns(List.of("/x/*"));
    reg.addUrlPatterns("/other");
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"INVOKED=filter REQUEST /other", "REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418"},
			gate: all, exact: true},
		// Any dispatcher type besides REQUEST can follow any request
		// (an error dispatch follows a failure, wherever it was), so the
		// filter is in every closure: a superset of where the JVM ran it.
		{name: "order_patterns_dispatcher_types", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setOrder(5);
    reg.setUrlPatterns(Arrays.asList("/x/*", "/error"));
    reg.setDispatcherTypes(EnumSet.of(DispatcherType.REQUEST, DispatcherType.ERROR));
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "INVOKED=filter ERROR /error", "REQ /x/boom 418"},
			gate: all},
		{name: "error_dispatch_only", registration: `@Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setDispatcherTypes(DispatcherType.ERROR);
    reg.addUrlPatterns("/error");
    return reg;
  }`,
			jvm: []string{
				"REQ /x/ok 200", "REQ /other 200",
				"INVOKED=filter ERROR /error", "REQ /x/boom 418"},
			gate: all},
		// With no dispatcher types a OncePerRequestFilter is registered for
		// every one (and skips the error dispatch itself).
		{name: "once_per_request_default_types", filter: "example/OnceGate", registration: `@Bean FilterRegistrationBean<OnceGate> filter() {
    FilterRegistrationBean<OnceGate> reg = new FilterRegistrationBean<>(new OnceGate());
    reg.setUrlPatterns(List.of("/x/*"));
    return reg;
  }`,
			jvm: []string{
				"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
				"REQ /other 200",
				"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418"},
			gate: all},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": requestsWitness("/x/ok", "/other", "/x/boom"),
				"example/Api.java": filterAPI,
				"example/Web.java": filterImports + "@Configuration public class Web {\n  " + tc.registration + "\n}\n" + filterGate,
			}, nil, filterJars(fixture))
			out, err := fixture.boot(t, jar, "example.App", nil)
			if err != nil {
				t.Fatalf("JVM boot: %v\n%s", err, out)
			}
			jvm := filterLines(out)
			if got, want := strings.Join(jvm, "\n"), strings.Join(tc.jvm, "\n"); got != want {
				t.Fatalf("JVM witness:\n%s\nwant:\n%s", got, want)
			}
			rep, err := assess(tryOptions{Path: jar})
			t.Log("\n" + renderTry(rep))
			if err != nil || rep.Status != "complete" || len(rep.Operations) != 3 {
				t.Fatalf("report: %v %s", err, rep.Status)
			}
			if text := renderTry(rep); strings.Contains(text, "unmodeled Spring web contract") {
				t.Errorf("the registration was reported as unmodeled:\n%s", text)
			}
			filter := tc.filter
			if filter == "" {
				filter = "example/Gate"
			}
			ranOnRequest := map[string]bool{}
			for _, line := range jvm {
				if rest, ok := strings.CutPrefix(line, "INVOKED=filter REQUEST "); ok {
					ranOnRequest["GET "+rest] = true
				}
			}
			inClosure := map[string]bool{}
			for _, op := range rep.Operations {
				inClosure[op.Name] = hasBlockerAt(op, filter)
			}
			for op := range ranOnRequest {
				if !inClosure[op] {
					t.Errorf("the filter ran for %s on the JVM, and is not in its closure", op)
				}
			}
			for _, path := range strings.Fields(all) {
				op := "GET " + path
				want := slices.Contains(strings.Fields(tc.gate), path)
				if inClosure[op] != want {
					t.Errorf("%s: filter in closure = %v, want %v", op, inClosure[op], want)
				}
				if tc.exact && ranOnRequest[op] != inClosure[op] {
					t.Errorf("%s: the registration is REQUEST-only, so the closure must be where it ran (ran %v)", op, ranOnRequest[op])
				}
			}
		})
	}
	// What the model does not decide stays named: a registration that
	// only some servlets see, or that can be switched off, a value that
	// is read from somewhere, a call that can run code, a setter under a
	// branch, a registration Tomcat would not accept.
	for _, tc := range []struct{ name, signature, members, call, text string }{
		{name: "servlet_names", call: `reg.setServletNames(Arrays.asList("dispatcherServlet"));`, text: "setServletNames"},
		{name: "disabled", call: `reg.setEnabled(false);`, text: "setEnabled"},
		{name: "mutates_state", call: `System.setProperty("x", "y");`, text: "setProperty"},
		{name: "empty_dispatcher_types", call: `reg.setDispatcherTypes(EnumSet.noneOf(DispatcherType.class));`, text: "empty set"},
		{name: "pattern_is_not_a_mapping", call: `reg.setUrlPatterns(List.of("api/*"));`, text: "registration cannot be run"},
		{name: "patterns_from_a_parameter", signature: "List<String> patterns", call: `reg.setUrlPatterns(patterns);`, text: "setUrlPatterns takes patterns the model cannot read"},
		{name: "patterns_from_a_field", members: `private final List<String> patterns = new ArrayList<>(List.of("/x/*"));`, call: `reg.setUrlPatterns(this.patterns);`, text: "setUrlPatterns takes patterns the model cannot read"},
		{name: "types_copied_from_a_parameter", signature: "Set<DispatcherType> types", call: `reg.setDispatcherTypes(EnumSet.copyOf(types));`, text: "java/util/EnumSet.copyOf"},
		{name: "order_from_a_parameter", signature: "int order", call: `reg.setOrder(order);`, text: "setOrder takes a value the model cannot read"},
		{name: "helper_of_a_parameter", signature: "String prefix", call: `reg.setUrlPatterns(List.of(prefix));`, text: "with arguments the model cannot read"},
		// The wrapper returned after a join is not a known allocation, so
		// the method is refused as an unmodeled registration, by type.
		{name: "setter_under_a_branch", signature: "boolean on", call: `if (on) reg.setOrder(1);`, text: "unmodeled Spring web contract org/springframework/boot/web/servlet/FilterRegistrationBean"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": requestsWitness("/x/ok", "/other", "/x/boom"),
				"example/Api.java": filterAPI,
				"example/Web.java": filterImports + `@Configuration public class Web {
  ` + tc.members + `
  @Bean FilterRegistrationBean<Gate> filter(` + tc.signature + `) {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    ` + tc.call + `
    return reg;
  }
}
` + filterGate,
			}, nil, filterJars(fixture))
			rep, err := assess(tryOptions{Path: jar})
			text := renderTry(rep)
			t.Log("\n" + text)
			if rep == nil || rep.Status != "incomplete" || !strings.Contains(text, tc.text) ||
				!strings.Contains(text, "example/Web.filter") {
				t.Fatalf("the refusal does not name %q on example.Web.filter: %v", tc.text, err)
			}
		})
	}
	// Two registrations of one order run in the beans' registration
	// order, which the model does not decide.
	t.Run("same_order", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": requestsWitness("/x/ok", "/other", "/x/boom"),
			"example/Api.java": filterAPI,
			"example/Web.java": filterImports + `@Configuration public class Web {
  @Bean FilterRegistrationBean<Gate> first() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setOrder(3);
    return reg;
  }
  @Bean FilterRegistrationBean<OnceGate> second() {
    FilterRegistrationBean<OnceGate> reg = new FilterRegistrationBean<>(new OnceGate());
    reg.setOrder(3);
    return reg;
  }
}
` + filterGate,
		}, nil, filterJars(fixture))
		rep, _ := assess(tryOptions{Path: jar})
		text := renderTry(rep)
		if rep.Status != "incomplete" || !strings.Contains(text, "example/Web.first: @Bean FilterRegistrationBean has the same order (3) as example/Web.second") ||
			!strings.Contains(text, "example/Web.second: @Bean FilterRegistrationBean has the same order (3) as example/Web.first") {
			t.Fatalf("equal orders are not named:\n%s", text)
		}
	})
}

func TestTryErrorControllerAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	jars := func() map[string]string {
		extra := filterJars(fixture)
		for _, file := range filepath.SplitList(fixture.cp) {
			if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
				extra["BOOT-INF/lib/"+name] = file
			}
		}
		return extra
	}
	// bootOrAssess compiles the fixture, boots it on the JVM and assesses it;
	// a fixture whose Spring wiring would not boot is only assessed.
	bootOrAssess := func(t *testing.T, controller string, onJVM bool) (map[string]string, *tryReport) {
		t.Helper()
		sources := map[string]string{
			"example/App.java": requestsWitness("/x/ok", "/x/boom"),
			"example/Api.java": filterAPI,
		}
		if controller != "" {
			sources["example/Oops.java"] = controller
		}
		jar := fixture.jar(t, "example.App", sources, nil, jars())
		var out string
		if onJVM {
			var err error
			if out, err = fixture.boot(t, jar, "example.App", nil); err != nil {
				t.Fatalf("JVM boot: %v\n%s", err, out)
			}
		}
		lines := map[string]string{}
		for _, line := range strings.Split(out, "\n") {
			if rest, ok := strings.CutPrefix(line, "BODY "); ok {
				path, body, _ := strings.Cut(rest, " ")
				lines[path] = body
			}
			if rest, ok := strings.CutPrefix(line, "REQ "); ok {
				path, status, _ := strings.Cut(rest, " ")
				lines["status "+path] = status
			}
		}
		// A refusal is an incomplete report, which assess also returns as
		// an error.
		rep, _ := assess(tryOptions{Path: jar})
		t.Log("\n" + renderTry(rep))
		return lines, rep
	}
	boot := func(t *testing.T, controller string) (map[string]string, *tryReport) {
		t.Helper()
		return bootOrAssess(t, controller, true)
	}
	t.Run("boot_default", func(t *testing.T) {
		t.Parallel()
		jvm, rep := boot(t, "")
		// BasicErrorController answers sendError with the status, the
		// reason phrase and the path (rt/web renders the same body:
		// TestErrorBody* and the dispatch fixtures).
		if jvm["status /x/boom"] != "418" ||
			!strings.Contains(jvm["/x/boom"], `"status":418`) || !strings.Contains(jvm["/x/boom"], `"path":"/x/boom"`) {
			t.Fatalf("JVM witness: %v", jvm)
		}
		if rep.Status != "complete" || len(rep.Operations) != 3 || strings.Contains(renderTry(rep), "maps no /error handler") {
			t.Fatalf("the default error controller is Boot's own and needs no gap:\n%s", renderTry(rep))
		}
	})
	t.Run("mapped", func(t *testing.T) {
		t.Parallel()
		jvm, rep := boot(t, `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.web.bind.annotation.*;
import jakarta.servlet.http.HttpServletRequest;
@RestController public class Oops implements ErrorController {
  @RequestMapping("/error") public String error(HttpServletRequest req) {
    return "oops " + req.getAttribute("jakarta.servlet.error.status_code") + " " + req.getAttribute("jakarta.servlet.error.request_uri");
  }
}`)
		if jvm["status /x/boom"] != "418" || jvm["/x/boom"] != "oops 418 /x/boom" {
			t.Fatalf("JVM witness: %v", jvm)
		}
		text := renderTry(rep)
		if rep.Status != "complete" || strings.Contains(text, "ErrorController and maps no") {
			t.Fatalf("a controller that maps /error is decided:\n%s", text)
		}
	})
	t.Run("unmapped", func(t *testing.T) {
		t.Parallel()
		_, rep := boot(t, `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.stereotype.Component;
@Component public class Oops implements ErrorController {}`)
		if text := renderTry(rep); rep.Status == "complete" ||
			!strings.Contains(text, "example/Oops") || !strings.Contains(text, "implements ErrorController and maps no /error handler") {
			t.Fatalf("an ErrorController with no mapping must be named:\n%s", text)
		}
	})
	// A bean method's product is an ErrorController too: named when the
	// method shows a class that maps no /error, and when it shows none.
	t.Run("bean_unmapped", func(t *testing.T) {
		t.Parallel()
		_, rep := bootOrAssess(t, `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.context.annotation.*;
@Configuration public class Oops {
  @Bean ErrorController oops() { return new Plain(); }
}
class Plain implements ErrorController {}`, false)
		if text := renderTry(rep); rep.Status == "complete" ||
			!strings.Contains(text, "example/Oops.oops: @Bean implements ErrorController and maps no /error handler") {
			t.Fatalf("a bean ErrorController with no mapping must be named:\n%s", text)
		}
	})
	t.Run("bean_hidden", func(t *testing.T) {
		t.Parallel()
		_, rep := bootOrAssess(t, `package example;
import org.springframework.boot.webmvc.error.ErrorController;
import org.springframework.context.annotation.*;
@Configuration public class Oops {
  @Bean ErrorController oops(java.util.function.Supplier<ErrorController> made) { return made.get(); }
}`, false)
		if text := renderTry(rep); rep.Status == "complete" ||
			!strings.Contains(text, "example/Oops.oops: @Bean returns org/springframework/boot/webmvc/error/ErrorController, whose error mapping the method does not show") {
			t.Fatalf("a bean ErrorController the method does not show must be named:\n%s", text)
		}
	})
	t.Run("extends_basic", func(t *testing.T) {
		t.Parallel()
		_, rep := boot(t, `package example;
import org.springframework.boot.autoconfigure.web.ErrorProperties;
import org.springframework.boot.webmvc.autoconfigure.error.BasicErrorController;
import org.springframework.boot.webmvc.error.ErrorAttributes;
import org.springframework.web.bind.annotation.*;
@RestController public class Oops extends BasicErrorController {
  Oops(ErrorAttributes attributes) { super(attributes, new ErrorProperties()); }
}`)
		if text := renderTry(rep); rep.Status == "complete" || !strings.Contains(text, "BasicErrorController") {
			t.Fatalf("a subclass of BasicErrorController must be named:\n%s", text)
		}
	})
}
