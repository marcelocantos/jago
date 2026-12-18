// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestTryHandlerRegistrationAgainstJVM(t *testing.T) {
	t.Parallel()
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
	const bodyAdvice = `package example;
import org.springframework.core.MethodParameter;
import org.springframework.http.MediaType;
import org.springframework.http.converter.HttpMessageConverter;
import org.springframework.http.server.*;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.mvc.method.annotation.ResponseBodyAdvice;
@ControllerAdvice(basePackages = "%s")
public class Advice implements ResponseBodyAdvice<Object> {
  public boolean supports(MethodParameter parameter, Class<? extends HttpMessageConverter<?>> converter) { return true; }
  public Object beforeBodyWrite(Object body, MethodParameter parameter, MediaType type,
      Class<? extends HttpMessageConverter<?>> converter, ServerHttpRequest request, ServerHttpResponse response) {
    System.out.println("INVOKED=body-advice");
    %s
    return body;
  }
}`
	const adapterBean = `package example;
import jakarta.servlet.http.*;
import org.springframework.context.annotation.*;
import org.springframework.core.Ordered;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.*;
@Configuration public class Web {
  @Bean %[1]s adapter() { return createAdapter(); }
  private static %[1]s createAdapter() { return new CustomAdapter(); }
}
class CustomAdapter implements HandlerAdapter, Ordered {
  public int getOrder() { return HIGHEST_PRECEDENCE; }
  public boolean supports(Object handler) { return handler instanceof HandlerMethod; }
  public ModelAndView handle(HttpServletRequest request, HttpServletResponse response, Object handler) throws Exception {
    response.getWriter().write("custom dispatch");
    return null;
  }
}`
	cases := []struct {
		name                                              string
		sources                                           map[string]string
		resources                                         map[string][]byte
		request, jvm, absent, route, method, blocker, gap string
		analyzes, ignores                                 string
		bootMVC                                           bool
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
		{name: "Boot MVC registrations install interceptor", sources: map[string]string{
			"example/Registrations.java": `package example;
import java.util.List;
import org.springframework.boot.webmvc.autoconfigure.WebMvcRegistrations;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
@Component public class Registrations implements WebMvcRegistrations {
  public RequestMappingHandlerMapping getRequestMappingHandlerMapping() {
    return new RequestMappingHandlerMapping() {
      @Override protected void extendInterceptors(List<Object> interceptors) { interceptors.add(new Gate()); }
    };
  }
}`,
			"example/Gate.java": strings.Replace(fmt.Sprintf(interceptor, blocker), "@Component public class", "public class", 1),
		}, request: "/ok", jvm: "INVOKED=interceptor", gap: "WebMvcRegistrations", bootMVC: true},
		{name: "adapter bean replaces handler dispatch", sources: map[string]string{
			"example/Web.java": fmt.Sprintf(adapterBean, "HandlerAdapter"),
		}, request: "/ok", jvm: "RESULT=200 custom dispatch", gap: "HandlerAdapter"},
		{name: "adapter bean hides framework type behind factory", sources: map[string]string{
			"example/Web.java": fmt.Sprintf(adapterBean, "Ordered"),
		}, request: "/ok", jvm: "RESULT=200 custom dispatch", gap: "HandlerAdapter"},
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
		{name: "body advice outside package", sources: map[string]string{"example/Advice.java": fmt.Sprintf(bodyAdvice, "example.other", blocker)},
			request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=body-advice", route: "GET /ok"},
		{name: "body advice package match", sources: map[string]string{"example/Advice.java": fmt.Sprintf(bodyAdvice, "example", blocker)},
			request: "/ok", jvm: "INVOKED=body-advice", route: "GET /ok", blocker: "example/Advice"},
		{name: "bare interceptor", sources: map[string]string{"example/Gate.java": fmt.Sprintf(interceptor, blocker)},
			request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=interceptor", route: "GET /ok"},
		{name: "bare interceptor bean", sources: map[string]string{
			"example/Gate.java": strings.Replace(fmt.Sprintf(interceptor, blocker), "@Component public class", "public class", 1),
			"example/Web.java": `package example;
import org.springframework.context.annotation.*;
import org.springframework.web.servlet.HandlerInterceptor;
@Configuration public class Web {
  @Bean HandlerInterceptor gate() { return new Gate(); }
}`,
		}, request: "/ok", jvm: "RESULT=200 ok", absent: "INVOKED=interceptor", route: "GET /ok"},
		{name: "installed interceptor bean", sources: map[string]string{
			"example/Gate.java": strings.Replace(fmt.Sprintf(interceptor, blocker), "@Component public class", "public class", 1),
			"example/Gates.java": `package example;
import org.springframework.context.annotation.*;
import org.springframework.web.servlet.HandlerInterceptor;
@Configuration public class Gates {
  @Bean HandlerInterceptor gate() { return new Gate(); }
}`,
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
  private final HandlerInterceptor gate;
  public Web(HandlerInterceptor gate) { this.gate = gate; }
  public void addInterceptors(InterceptorRegistry registry) { registry.addInterceptor(gate); }
}`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
		{name: "installed interceptor", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
  public void addInterceptors(InterceptorRegistry registry) { registry.addInterceptor(new Gate()); }
}`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
		// A reference held in a local variable names the interceptor as
		// well as an expression does.
		{name: "installed interceptor in a local", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.config.annotation.*;
@Component public class Web implements WebMvcConfigurer {
  public void addInterceptors(InterceptorRegistry registry) {
    HandlerInterceptor gate = new Gate();
    registry.addInterceptor(gate);
  }
}`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
		{name: "uninstalled peer of an interceptor in a local", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.*;
import org.springframework.web.servlet.HandlerInterceptor;
import jakarta.servlet.http.*;
@Component public class Web implements WebMvcConfigurer {
  public void addInterceptors(InterceptorRegistry registry) {
    HandlerInterceptor only = new Only();
    registry.addInterceptor(only);
  }
}
class Only implements HandlerInterceptor {
  @Override public boolean preHandle(HttpServletRequest req, HttpServletResponse res, Object handler) {
    System.out.println("INVOKED=only");
    return true;
  }
}`,
		}, request: "/ok", jvm: "INVOKED=only", absent: "INVOKED=interceptor", route: "GET /ok", analyzes: "example/Only", ignores: "example/Gate"},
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

		{name: "mapped interceptor exposed as ordinary interceptor", sources: map[string]string{
			"example/Gate.java": fmt.Sprintf(interceptor, blocker),
			"example/Web.java": `package example;
import org.springframework.context.annotation.*;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.handler.MappedInterceptor;
@Configuration public class Web {
  @Bean HandlerInterceptor mapped() { return new MappedInterceptor(new String[]{"/ok"}, new Gate()); }
}`,
			"example/Configurer.java": `package example;
import org.springframework.context.annotation.DependsOn;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;
@Component @DependsOn("mapped") public class Configurer implements WebMvcConfigurer {}
`,
		}, request: "/ok", jvm: "INVOKED=interceptor", route: "GET /ok", blocker: "example/Gate"},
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
			var libs map[string]string
			if tc.bootMVC {
				for _, file := range filepath.SplitList(fixture.cp) {
					if name := filepath.Base(file); strings.HasPrefix(name, "spring-boot-webmvc-") {
						libs = map[string]string{"BOOT-INF/lib/" + name: file}
						break
					}
				}
				if libs == nil {
					t.Fatal("the PetClinic fixture lacks its Spring Boot MVC dependency")
				}
			}
			jar := fixture.jar(t, "example.App", tc.sources, tc.resources, libs)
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
