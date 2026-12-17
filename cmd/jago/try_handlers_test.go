// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestTryHandlerRegistrationAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	const controller = `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/ok") public String get() { return "ok"; } }`
	const blocker = `if (Boolean.getBoolean("jago.fixture.load")) System.loadLibrary("jago_assessment_fixture");`
	const advice = `package example;
import org.springframework.web.bind.annotation.*;
@ControllerAdvice(%s)
public class Advice {
  @ModelAttribute public void hook() {
    System.out.println("INVOKED=advice");
    %s
  }
}`
	const interceptor = `package example;
import jakarta.servlet.http.*;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.HandlerInterceptor;
@Component public class Gate implements HandlerInterceptor {
  @Override public boolean preHandle(HttpServletRequest req, HttpServletResponse res, Object handler) {
    System.out.println("INVOKED=interceptor");
    %s
    return true;
  }
}`
	cases := []struct {
		name                                              string
		sources                                           map[string]string
		resources                                         map[string][]byte
		request, jvm, absent, route, method, blocker, gap string
		analyzes, ignores                                 string
	}{
		{name: "generic interface", sources: map[string]string{
			"example/Gen.java": `package example;
import org.springframework.web.bind.annotation.*;
public interface Gen<T> { @GetMapping("/gen") T get(); }`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api implements Gen<String> {
  public String get() {` + blocker + `return "specialized"; }
  public Integer get(int n) { return n; }
}`,
		}, request: "/gen", jvm: "RESULT=200 specialized", route: "GET /gen", method: "get()Ljava/lang/String;", blocker: "example/Api"},
		{name: "generic parameter and inherited bridge", sources: map[string]string{
			"example/Gen.java": `package example;
import org.springframework.web.bind.annotation.*;
public interface Gen<T> { @GetMapping("/gen") String get(@RequestParam("q") T q); }`,
			"example/Base.java": `package example;
public class Base implements Gen<String> {
  public String get(String q) {` + blocker + `return "parameter="+q; }
}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api extends Base { public String get(Integer q) {return "overload";} }`,
		}, request: "/gen?q=value", jvm: "RESULT=200 parameter=value", route: "GET /gen", method: "get(Ljava/lang/String;)Ljava/lang/String;", blocker: "example/Base"},
		{name: "annotated static handler", sources: map[string]string{
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/ok") public static String get() {return "ok";} }`,
		}, request: "/ok", jvm: "RESULT=200 ok", gap: "concrete handler"},
		{name: "alternate mapping annotation", sources: map[string]string{
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.service.annotation.GetExchange;
@RestController public class Api { @GetExchange("/ok") public String get() { return "ok"; } }`,
		}, request: "/ok", jvm: "RESULT=200 ok", gap: "HttpExchange"},
		{name: "unknown MVC override", sources: map[string]string{
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
 @Override public void configureDefaultServletHandling(DefaultServletHandlerConfigurer configurer) {
  System.out.println("INVOKED=default-servlet");
 }
}`,
		}, request: "/ok", jvm: "INVOKED=default-servlet", gap: "configureDefaultServletHandling"},

		{name: "resource handler", sources: map[string]string{
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
 public void addResourceHandlers(ResourceHandlerRegistry registry) {
  registry.addResourceHandler("/hidden/**").addResourceLocations("classpath:/hidden/");
 }
}`,
		}, resources: map[string][]byte{"BOOT-INF/classes/hidden/probe.txt": []byte("registered resource")}, request: "/hidden/probe.txt", jvm: "RESULT=200 registered resource", gap: "addResourceHandlers"},
		{name: "advice outside package", sources: map[string]string{"example/Advice.java": fmt.Sprintf(advice, `basePackages = "example.sub"`, blocker)},
			request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=advice", route: "GET /ok"},
		{name: "advice package match", sources: map[string]string{"example/Advice.java": fmt.Sprintf(advice, `value = "example"`, blocker)},
			request: "/ok", jvm: "INVOKED=advice", route: "GET /ok", blocker: "example/Advice"},
		{name: "advice assignable miss", sources: map[string]string{"example/Advice.java": fmt.Sprintf(advice, `assignableTypes = Runnable.class`, blocker)},
			request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=advice", route: "GET /ok"},
		{name: "advice base package class", sources: map[string]string{"example/Advice.java": fmt.Sprintf(advice, `basePackageClasses = Api.class`, blocker)},
			request: "/ok", jvm: "INVOKED=advice", route: "GET /ok", blocker: "example/Advice"},

		{name: "advice annotation selector OR", sources: map[string]string{"example/Advice.java": fmt.Sprintf(advice, `basePackages = "outside", assignableTypes = Runnable.class, annotations = RestController.class`, blocker)},
			request: "/ok", jvm: "INVOKED=advice", route: "GET /ok", blocker: "example/Advice"},
		{name: "bare interceptor", sources: map[string]string{"example/Gate.java": fmt.Sprintf(interceptor, blocker)},
			request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=interceptor", route: "GET /ok"},
		{name: "installed interceptor", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
  public void addInterceptors(InterceptorRegistry registry) { registry.addInterceptor(new Gate()); }
}`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
		{name: "uninstalled peer", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
import org.springframework.web.servlet.HandlerInterceptor;
import jakarta.servlet.http.*;
@Component public class Web implements WebMvcConfigurer {
  public void addInterceptors(InterceptorRegistry registry) { registry.addInterceptor(new Only()); }
}
class Only implements HandlerInterceptor {
  @Override public boolean preHandle(HttpServletRequest req, HttpServletResponse res, Object handler) {
    System.out.println("INVOKED=only");
    return true;
  }
}`,
		}, request: "/ok", jvm: "INVOKED=only", absent: "INVOKED=interceptor", route: "GET /ok", analyzes: "example/Only", ignores: "example/Gate"},

		{name: "mapped interceptor bean", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.context.annotation.*;
import org.springframework.web.servlet.handler.MappedInterceptor;
@Configuration public class Web {
  @Bean MappedInterceptor mapped() { return new MappedInterceptor(new String[]{"/ok"}, new Gate()); }
}`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			witness := strings.Replace(bootDumpMain, `System.out.println("MAP done");`, fmt.Sprintf(`
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var request = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "%s")).build();
      var response = java.net.http.HttpClient.newHttpClient().send(request, java.net.http.HttpResponse.BodyHandlers.ofString());
      System.out.println("RESULT=" + response.statusCode() + " " + response.body());
`, tc.request), 1)
			tc.sources["example/App.java"] = `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {` + witness + `}`
			if _, ok := tc.sources["example/Api.java"]; !ok {
				tc.sources["example/Api.java"] = controller
			}
			jar := fixture.jar(t, "example.App", tc.sources, tc.resources, nil)
			jvm, jerr := fixture.boot(t, jar, "example.App", nil)
			if jerr != nil || !strings.Contains(jvm, tc.jvm) || tc.absent != "" && strings.Contains(jvm, tc.absent) {
				t.Fatalf("JVM result: %v\n%s", jerr, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			if tc.gap != "" {
				checkUnconfirmed(t, rep, err, tc.gap)
				return
			}
			if err != nil || len(rep.Operations) != 1 {
				t.Fatalf("expected one operation: %v\n%s", err, renderTry(rep))
			}
			op := rep.Operations[0]
			if op.Name != tc.route || tc.method != "" && op.Method != tc.method {
				t.Fatalf("unexpected handler: %+v", op)
			}
			if tc.analyzes != "" {
				seen := false
				for _, b := range op.Blockers {
					if b.Class == tc.ignores {
						t.Fatalf("uninstalled interceptor entered the closure: %+v", b)
					}
					seen = seen || b.Class == tc.analyzes
				}
				if !seen {
					t.Fatalf("installed interceptor was not inspected: %+v", op)
				}
			} else if tc.blocker != "" {
				if op.Verdict != verdictBlocked || !hasBlockerAt(op, tc.blocker) {
					t.Fatalf("expected hook code from %s: %+v", tc.blocker, op)
				}
			} else if op.Verdict != verdictConvertible {
				t.Fatalf("uninstalled or out-of-scope code blocked handler: %+v", op)
			}
		})
	}
}
