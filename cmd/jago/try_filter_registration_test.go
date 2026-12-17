// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"path/filepath"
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
}`

const filterImports = `package example;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.*;
import jakarta.servlet.*;
import jakarta.servlet.http.*;
import java.io.IOException;
import java.util.*;
`

// filterAPI serves three routes: two under the registration's pattern
// and one outside it. /x/boom fails with sendError, which Tomcat answers
// by dispatching to /error.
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

func TestTryFilterRegistrationAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	run := func(t *testing.T, registration string) (jvm []string, rep *tryReport) {
		t.Helper()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": requestsWitness("/x/ok", "/other", "/x/boom"),
			"example/Api.java": filterAPI,
			"example/Web.java": filterImports + "@Configuration public class Web {\n" + registration + "\n}\n" + filterGate,
		}, nil, filterJars(fixture))
		out, err := fixture.boot(t, jar, "example.App", nil)
		if err != nil {
			t.Fatalf("JVM boot: %v\n%s", err, out)
		}
		rep, err = assess(tryOptions{Path: jar})
		t.Log("\n" + renderTry(rep))
		if err != nil || rep.Status != "complete" {
			t.Fatalf("report: %v %s", err, rep.Status)
		}
		return filterLines(out), rep
	}
	// Every route is answered with the filter's code in its closure: the
	// registration decides where the filter runs, and the model reads
	// it as every route and every dispatch the registration might select.
	closed := func(t *testing.T, rep *tryReport) {
		t.Helper()
		if len(rep.Operations) != 3 {
			t.Fatalf("want 3 operations, got %d", len(rep.Operations))
		}
		for _, op := range rep.Operations {
			if op.Verdict != verdictBlocked || !hasBlockerAt(op, "example/Gate") {
				t.Errorf("%s: want blocked at example/Gate, got %s", op.Name, op.Verdict)
			}
		}
		if text := renderTry(rep); strings.Contains(text, "unmodeled Spring web contract") ||
			strings.Contains(text, "FilterRegistrationBean") && strings.Contains(text, "dynamic registration") {
			t.Errorf("the registration was reported as unmodeled:\n%s", text)
		}
	}
	t.Run("ordinary", func(t *testing.T) {
		t.Parallel()
		jvm, rep := run(t, `  @Bean FilterRegistrationBean<Gate> filter() { return new FilterRegistrationBean<>(new Gate()); }`)
		// The round-3 fault: the filter runs once, for REQUEST, and not
		// again for the error dispatch.
		want := []string{
			"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
			"INVOKED=filter REQUEST /other", "REQ /other 200",
			"INVOKED=filter REQUEST /x/boom", "REQ /x/boom 418",
		}
		if got := strings.Join(jvm, "\n"); got != strings.Join(want, "\n") {
			t.Fatalf("JVM witness:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
		}
		closed(t, rep)
	})
	t.Run("order_patterns_dispatcher_types", func(t *testing.T) {
		t.Parallel()
		jvm, rep := run(t, `  @Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setOrder(5);
    reg.setUrlPatterns(Arrays.asList("/x/*", "/error"));
    reg.setDispatcherTypes(EnumSet.of(DispatcherType.REQUEST, DispatcherType.ERROR));
    return reg;
  }`)
		// The patterns keep /other out; ERROR adds the dispatch to /error.
		want := []string{
			"INVOKED=filter REQUEST /x/ok", "REQ /x/ok 200",
			"REQ /other 200",
			"INVOKED=filter REQUEST /x/boom", "INVOKED=filter ERROR /error", "REQ /x/boom 418",
		}
		if got := strings.Join(jvm, "\n"); got != strings.Join(want, "\n") {
			t.Fatalf("JVM witness:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
		}
		closed(t, rep)
	})
	t.Run("error_dispatch_only", func(t *testing.T) {
		t.Parallel()
		jvm, rep := run(t, `  @Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    reg.setDispatcherTypes(DispatcherType.ERROR);
    reg.addUrlPatterns("/error");
    return reg;
  }`)
		want := []string{
			"REQ /x/ok 200", "REQ /other 200",
			"INVOKED=filter ERROR /error", "REQ /x/boom 418",
		}
		if got := strings.Join(jvm, "\n"); got != strings.Join(want, "\n") {
			t.Fatalf("JVM witness:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
		}
		closed(t, rep)
	})
	// What the model does not decide stays named: a registration that
	// only some servlets see, or that can be switched off, or whose filter
	// is not allocated here.
	for name, registration := range map[string]struct{ call, text string }{
		"servlet_names": {`reg.setServletNames(Arrays.asList("dispatcherServlet"));`, "setServletNames"},
		"disabled":      {`reg.setEnabled(false);`, "setEnabled"},
		"mutates_state": {`System.setProperty("x", "y");`, "setProperty"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": requestsWitness("/x/ok", "/other", "/x/boom"),
				"example/Api.java": filterAPI,
				"example/Web.java": filterImports + `@Configuration public class Web {
  @Bean FilterRegistrationBean<Gate> filter() {
    FilterRegistrationBean<Gate> reg = new FilterRegistrationBean<>(new Gate());
    ` + registration.call + `
    return reg;
  }
}
` + filterGate,
			}, nil, filterJars(fixture))
			rep, err := assess(tryOptions{Path: jar})
			text := renderTry(rep)
			t.Log("\n" + text)
			if rep == nil || rep.Status != "incomplete" || !strings.Contains(text, registration.text) ||
				!strings.Contains(text, "example/Web.filter") {
				t.Fatalf("the refusal does not name %s on example.Web.filter: %v", registration.text, err)
			}
		})
	}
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
	boot := func(t *testing.T, controller string) (map[string]string, *tryReport) {
		t.Helper()
		sources := map[string]string{
			"example/App.java": requestsWitness("/x/ok", "/x/boom"),
			"example/Api.java": filterAPI,
		}
		if controller != "" {
			sources["example/Oops.java"] = controller
		}
		jar := fixture.jar(t, "example.App", sources, nil, jars())
		out, err := fixture.boot(t, jar, "example.App", nil)
		if err != nil {
			t.Fatalf("JVM boot: %v\n%s", err, out)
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
