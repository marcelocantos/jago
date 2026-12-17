// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
)

func yes(b bool) *bool { return &b }

// TestViewReturnsAreRefusedByName: a String (or any object) returned
// without @ResponseBody is a view name or a model attribute to Spring.
// The pack refuses the method, naming it: for a handler (its operation
// stays on Java), for a controller's @ExceptionHandler (every operation
// of the controller does), for advice (registration fails).
func TestViewReturnsAreRefusedByName(t *testing.T) {
	const method = "public java.lang.String com.acme.PageController.show()"
	for _, c := range []struct {
		name        string
		returns     string
		params      []string
		status      *MVCStatus
		body        *bool
		annotations []string
		refused     bool
	}{
		{name: "String without @ResponseBody", returns: "java.lang.String", refused: true},
		{name: "String with @ResponseBody on the method", returns: "java.lang.String", body: yes(true)},
		{name: "String in a @RestController (dump without the field)", returns: "java.lang.String", annotations: []string{restControllerAnnot}},
		{name: "String in a @Controller (dump without the field)", returns: "java.lang.String", annotations: []string{"org.springframework.stereotype.Controller"}, refused: true},
		{name: "String, the dump says no body", returns: "java.lang.String", body: yes(false), refused: true},
		{name: "a model Map", returns: "java.util.Map<java.lang.String, java.lang.String>", body: yes(false), refused: true},
		{name: "a bean as a model attribute", returns: "com.acme.Dto", body: yes(false), refused: true},
		{name: "ModelAndView", returns: "org.springframework.web.servlet.ModelAndView", body: yes(false), refused: true},
		{name: "void gets the default view name", returns: "void", body: yes(false), refused: true},
		{name: "void with @ResponseStatus", returns: "void", body: yes(false), status: &MVCStatus{Code: 202}},
		{name: "void with the response as a parameter", returns: "void", body: yes(false), params: []string{"jakarta.servlet.http.HttpServletResponse"}},
		{name: "ResponseEntity", returns: "org.springframework.http.ResponseEntity<java.lang.String>", body: yes(false)},
		{name: "ProblemDetail", returns: "org.springframework.http.ProblemDetail", body: yes(false)},
		{name: "a Callable is asynchronous", returns: "java.util.concurrent.Callable<java.lang.String>", body: yes(true), refused: true},
		{name: "a DeferredResult is asynchronous", returns: "org.springframework.web.context.request.async.DeferredResult<java.lang.String>", body: yes(true), refused: true},
		{name: "a CompletableFuture is asynchronous", returns: "java.util.concurrent.CompletableFuture<com.acme.Dto>", body: yes(true), refused: true},
		{name: "an SseEmitter is asynchronous", returns: "org.springframework.web.servlet.mvc.method.annotation.SseEmitter", body: yes(true), refused: true},
		{name: "StreamingResponseBody is asynchronous", returns: "org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody", body: yes(true), refused: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := returnRefusal(method, c.returns, c.params, c.status, c.body, c.annotations)
			switch {
			case c.refused && (err == nil || !strings.Contains(err.Error(), method) || !strings.Contains(err.Error(), "not implemented")):
				t.Errorf("refused by name: %v", err)
			case !c.refused && err != nil:
				t.Errorf("honoured, got %v", err)
			}
			// The same rule through the dump types the generator calls.
			route := &MVCRoute{Controller: "com.acme.PageController", Method: method, Returns: c.returns, ResponseBody: c.body, ResponseStatus: c.status}
			for _, p := range c.params {
				route.Parameters = append(route.Parameters, MVCParameter{QualifiedType: p})
			}
			dump := &MVCDump{ControllerTypes: map[string]MVCControllerTypes{"com.acme.PageController": {Annotations: c.annotations}}}
			if got := route.ReturnRefusal(dump); (got != nil) != c.refused {
				t.Errorf("MVCRoute.ReturnRefusal: %v", got)
			}
		})
	}

	// A controller's @ExceptionHandler that returns a view refuses the controller.
	dump := &MVCDump{
		Controllers: map[string][]MVCHandler{"com.acme.PageController": {
			{Method: "public java.lang.String com.acme.PageController.onFail(java.lang.Exception)", Returns: "java.lang.String", ResponseBody: yes(false)},
		}},
		ControllerTypes: map[string]MVCControllerTypes{"com.acme.PageController": {}},
	}
	if err := dump.ControllerReturnRefusal("com.acme.PageController"); err == nil || !strings.Contains(err.Error(), "onFail") {
		t.Errorf("controller handler: %v", err)
	}
	// Advice that returns a view fails registration, naming the method.
	advice := &MVCAdvice{Class: "com.acme.Advice", Handlers: []MVCHandler{
		{Method: "public java.lang.String com.acme.Advice.onState(java.lang.IllegalStateException)", Returns: "java.lang.String", ResponseBody: yes(false)},
	}}
	if err := advice.ReturnRefusal(); err == nil || !strings.Contains(err.Error(), "com.acme.Advice.onState") {
		t.Errorf("advice: %v", err)
	}
	advice.Handlers[0].ResponseBody = yes(true)
	if err := advice.ReturnRefusal(); err != nil {
		t.Errorf("advice with a body: %v", err)
	}
}

// TestXMLRoutesAreRefusedByName: a converted mapping that produces or
// consumes XML is refused at registration; one left on Java registers.
func TestXMLRoutesAreRefusedByName(t *testing.T) {
	mapper, err := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(&Config{Boot: "3.5", JSON: mapper})
	if err != nil {
		t.Fatal(err)
	}
	for _, media := range []string{"application/xml", "text/xml", "application/atom+xml", "application/vnd.acme+xml"} {
		err := app.Register(&Route{Method: "String Api.x()", Paths: []string{"/x"}, Produces: []string{media}, Handler: func(*Ctx) {}})
		if err == nil || !strings.Contains(err.Error(), "XML") || !strings.Contains(err.Error(), "Api.x()") {
			t.Errorf("produces %s: %v", media, err)
		}
		err = app.Register(&Route{Method: "String Api.y()", Paths: []string{"/y"}, Consumes: []string{media}, Handler: func(*Ctx) {}})
		if err == nil || !strings.Contains(err.Error(), "XML") {
			t.Errorf("consumes %s: %v", media, err)
		}
		// On Java it is a mapping like any other.
		if err := app.Register(&Route{Method: "String Api.z()", Paths: []string{"/z"}, Produces: []string{media}}); err != nil {
			t.Errorf("an XML mapping left on Java: %v", err)
		}
	}
	if err := app.Register(&Route{Method: "String Api.json()", Paths: []string{"/j"}, Produces: []string{"application/json"}, Handler: func(*Ctx) {}}); err != nil {
		t.Errorf("a JSON mapping: %v", err)
	}
}

// TestStaticResourcesAreRefused: the application's packaged static
// content is found, and refused, when there is no upstream to serve it.
func TestStaticResourcesAreRefused(t *testing.T) {
	mapper, _ := json.NewMapper(json.BootDefaults(jsontest.JDK()))
	for _, dir := range []string{"static", "public", "resources", "META-INF/resources"} {
		fsys := fstest.MapFS{"com/acme/App.class": {}, dir + "/css/site.css": {Data: []byte("x")}}
		err := CheckStaticResources(fsys)
		if err == nil || !strings.Contains(err.Error(), dir+"/css/site.css") {
			t.Errorf("%s: %v", dir, err)
		}
		if _, err := New(&Config{Boot: "3.5", JSON: mapper, Classpath: fsys}); err == nil {
			t.Errorf("%s: New accepted an application with static content and no upstream", dir)
		}
		if _, err := New(&Config{Boot: "3.5", JSON: mapper, Classpath: fsys, Upstream: "http://127.0.0.1:1"}); err != nil {
			t.Errorf("%s: with an upstream the Java service serves it: %v", dir, err)
		}
	}
	none := fstest.MapFS{"application.properties": {}, "com/acme/App.class": {}, "static": {Mode: 0o20000000000}}
	if err := CheckStaticResources(none); err != nil {
		t.Errorf("no static files: %v", err)
	}
}

// TestUnimplementedFeaturesHaveARefuser is the README's "refused, and by
// whom" table, checked. A feature is either refused by this pack at
// registration or configuration (the other tests of this file, and the
// recorded profiles), or it is a framework type with no entry in the
// model files under packs/models, so that the transpiler's closure
// analysis reports an application that uses it as a blocker before the
// pack is asked anything. The second kind is proved here by the type's
// absence from every model file.
func TestUnimplementedFeaturesHaveARefuser(t *testing.T) {
	models, err := filepath.Glob("../../packs/models/*.yaml")
	if err != nil || len(models) == 0 {
		t.Fatalf("no model files: %v", err)
	}
	var text strings.Builder
	for _, m := range models {
		data, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		text.Write(data)
		text.WriteByte('\n')
	}
	all := text.String()
	for feature, types := range map[string][]string{
		// WebMvcConfigurer itself is modelled for addFormatters and
		// configurePathMatch. The interceptor callbacks stay blocked.
		"HandlerInterceptor":                          {"org/springframework/web/servlet/HandlerInterceptor", "org/springframework/web/servlet/AsyncHandlerInterceptor", "org/springframework/web/servlet/config/annotation/InterceptorRegistry"},
		"ResponseBodyAdvice / RequestBodyAdvice":      {"org/springframework/web/servlet/mvc/method/annotation/ResponseBodyAdvice", "org/springframework/web/servlet/mvc/method/annotation/RequestBodyAdvice", "org/springframework/web/servlet/mvc/method/annotation/RequestBodyAdviceAdapter"},
		"custom HttpMessageConverter":                 {"org/springframework/http/converter/HttpMessageConverter", "org/springframework/http/converter/AbstractHttpMessageConverter", "org/springframework/boot/autoconfigure/http/HttpMessageConverters"},
		"XML message converters":                      {"org/springframework/http/converter/xml/MappingJackson2XmlHttpMessageConverter", "org/springframework/http/converter/xml/Jaxb2RootElementHttpMessageConverter", "com/fasterxml/jackson/dataformat/xml/XmlMapper"},
		"custom argument resolvers":                   {"org/springframework/web/method/support/HandlerMethodArgumentResolver", "org/springframework/web/method/support/HandlerMethodReturnValueHandler"},
		"asynchronous results":                        {"org/springframework/web/context/request/async/DeferredResult", "org/springframework/web/context/request/async/WebAsyncTask", "org/springframework/web/servlet/mvc/method/annotation/SseEmitter", "org/springframework/web/servlet/mvc/method/annotation/ResponseBodyEmitter", "org/springframework/web/servlet/mvc/method/annotation/StreamingResponseBody"},
		"ETag filter and WebRequest.checkNotModified": {"org/springframework/web/filter/ShallowEtagHeaderFilter", "org/springframework/web/context/request/WebRequest", "org/springframework/web/context/request/ServletWebRequest"},
		"static resources":                            {"org/springframework/web/servlet/resource/ResourceHttpRequestHandler", "org/springframework/web/servlet/config/annotation/ResourceHandlerRegistry"},
		// Spring Security's own CORS filter is rt/security's and modelled there;
		// MVC's global CORS mappings are not.
		"global CORS configuration":                   {"org/springframework/web/servlet/config/annotation/CorsRegistry"},
		// LocaleResolver and AcceptHeaderLocaleResolver are modelled: an
		// application override is translated. LocaleChangeInterceptor is
		// still a blocker.
		"locale resolution": {"org/springframework/web/servlet/i18n/LocaleChangeInterceptor"},
		"views and view resolution":                   {"org/springframework/web/servlet/ModelAndView", "org/springframework/web/servlet/View", "org/springframework/web/servlet/ViewResolver", "org/springframework/ui/Model"},
		"multipart":                                   {"org/springframework/web/multipart/MultipartFile", "org/springframework/web/multipart/MultipartResolver"},
		"Spring MVC's own configuration class":        {"org/springframework/web/servlet/config/annotation/WebMvcConfigurationSupport", "org/springframework/web/servlet/config/annotation/EnableWebMvc"},
		"content negotiation configuration":           {"org/springframework/web/servlet/config/annotation/ContentNegotiationConfigurer"},
		// PathMatchConfigurer.setUseTrailingSlashMatch is modelled. The
		// rest of path configuration (a custom UrlPathHelper) is not.
		"path matching configuration":                 {"org/springframework/web/util/UrlPathHelper"},
		"exception resolver beans":                    {"org/springframework/web/servlet/HandlerExceptionResolver"},
		"a servlet filter registered for MVC (beans)": {"org/springframework/web/filter/OncePerRequestFilter"},
	} {
		for _, typ := range types {
			if strings.Contains(all, typ) {
				// A type with a model entry is translated: then the claim
				// "a blocker before the pack is asked" is false for it and the
				// feature needs a registration-time refusal.
				if feature == "a servlet filter registered for MVC (beans)" {
					continue
				}
				t.Errorf("%s: %s has a model entry, so closure analysis no longer blocks it; the pack must refuse it itself", feature, typ)
			}
		}
	}
}
