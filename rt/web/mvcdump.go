// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	stdjson "encoding/json"
	"fmt"
	"os"
	"strings"
)

// MVCDump is what the witness records about an application's handler
// mappings and exception handlers (format 1; README.md, "For the
// witness"). The generator turns it into Route, Controller and Advice
// values; rt/web/webtest does the same at run time for the tests.
type MVCDump struct {
	Format int        `json:"format"`
	Routes []MVCRoute `json:"routes"`
	// Controllers are the @ExceptionHandler methods of each controller
	// class, most specific exception type first.
	Controllers map[string][]MVCHandler `json:"controllers"`
	// ControllerTypes lists, per controller class, the class with its
	// superclasses and interfaces, and its annotation types.
	ControllerTypes map[string]MVCControllerTypes `json:"controllerTypes"`
	Advice          []MVCAdvice                   `json:"advice"`
	// ExceptionTypes gives, for every exception type a handler names,
	// its superclasses, nearest first.
	ExceptionTypes map[string][]string `json:"exceptionTypes"`
	// MessageConverters are the converters Spring MVC reads and writes
	// bodies with, in order, with the media types each supports. Nil
	// when the dump predates the field.
	MessageConverters []MVCConverter `json:"messageConverters"`
}

// MVCConverter is an HttpMessageConverter of the application.
type MVCConverter struct {
	Class      string   `json:"class"`
	MediaTypes []string `json:"mediaTypes"`
	// CanWrite and CanRead are what the witness may record of the types
	// the application's handlers return and read (each key is the type as
	// the dump spells it in a route's returns and a parameter's type):
	// whether the converter can write or read it, and the media types it
	// then supports for it (getSupportedMediaTypes(type)). Absent, they
	// say nothing, and the converter is assumed to read and write any type
	// its media types allow.
	CanWrite map[string]MVCConverterType `json:"canWrite,omitempty"`
	CanRead  map[string]MVCConverterType `json:"canRead,omitempty"`
}

// MVCConverterType is a converter's answer for one type.
type MVCConverterType struct {
	Supported  bool     `json:"supported"`
	MediaTypes []string `json:"mediaTypes"`
}

// modelledConverters are the converters this pack models: the ones whose
// behaviour is part of what negotiation and writing do here. A String,
// a byte array and a JSON value are written as the pack writes them;
// the form converter reads parameters; a Resource or its region, which
// the pack has no handler to return, only exists in the list.
var modelledConverters = map[string]bool{
	"org.springframework.http.converter.ByteArrayHttpMessageConverter":                   true,
	"org.springframework.http.converter.StringHttpMessageConverter":                      true,
	"org.springframework.http.converter.ResourceHttpMessageConverter":                    true,
	"org.springframework.http.converter.ResourceRegionHttpMessageConverter":              true,
	"org.springframework.http.converter.support.AllEncompassingFormHttpMessageConverter": true,
	"org.springframework.http.converter.FormHttpMessageConverter":                        true,
	// Multipart bodies are refused by name where they reach a converted handler.
	"org.springframework.http.converter.multipart.MultipartHttpMessageConverter":  true,
	"org.springframework.http.converter.json.MappingJackson2HttpMessageConverter": true,
	"org.springframework.http.converter.json.JacksonJsonHttpMessageConverter":     true,
}

// ConverterRefusal is the check that the application's message
// converters are the ones this pack models. Spring negotiates among all
// of them: an Accept header that names the media types of a converter
// this pack does not have (XML above all: Jackson's XML mapper, JAXB,
// the Source converter, Atom and RSS feeds, Gson, Protobuf) is answered
// by that converter where it can write the handler's result, and by
// nothing here. Such an application's answers could differ, so it is
// refused by the converter's name, whatever its mappings. A dump that
// does not list the converters is not checked: the generator must
// supply it.
func (d *MVCDump) ConverterRefusal() error {
	if d.MessageConverters == nil {
		// Absence of the evidence is not evidence that the converters are
		// the modelled ones: a dump written before the witness recorded
		// them, or by a witness that does not, is refused.
		return fmt.Errorf("web: not implemented: the MVC dump does not list the application's message converters, so it cannot be shown that they are the ones this pack models (re-record the witness)")
	}
	for _, c := range d.MessageConverters {
		if !modelledConverters[c.Class] {
			return fmt.Errorf("web: not implemented: the message converter %s (media types %s): a request that accepts them would be answered by it, and not by this pack", c.Class, strings.Join(c.MediaTypes, ", "))
		}
	}
	return nil
}

// MVCControllerTypes is what advice selectors match a controller by.
type MVCControllerTypes struct {
	Assignable  []string `json:"assignable"`
	Annotations []string `json:"annotations"`
}

// MVCRoute is one RequestMappingInfo with its handler method.
type MVCRoute struct {
	Controller string `json:"controller"`
	// Method is Method.toGenericString().
	Method         string         `json:"method"`
	Paths          []string       `json:"paths"`
	Methods        []string       `json:"methods"`
	Params         []string       `json:"params"`
	Headers        []string       `json:"headers"`
	Consumes       []string       `json:"consumes"`
	Produces       []string       `json:"produces"`
	ResponseStatus *MVCStatus     `json:"responseStatus"`
	Parameters     []MVCParameter `json:"parameters"`
	// Returns is the generic return type.
	Returns string `json:"returns"`
	// ResponseBody says whether Spring writes the return value as a
	// body: @ResponseBody on the method or its class, directly or
	// through @RestController. Nil when the dump predates the field.
	ResponseBody *bool `json:"responseBody"`
	// Cors is the CorsConfiguration registered for the handler method
	// (@CrossOrigin, merged and defaulted), or null.
	Cors *MVCCors `json:"cors"`
	// MethodValidation says how Spring validates the arguments beyond a
	// @Valid body, and with which constraints.
	MethodValidation *MVCMethodValidation `json:"methodValidation"`
}

// MVCCors is a CorsConfiguration.
type MVCCors struct {
	AllowedOrigins        []string `json:"allowedOrigins"`
	AllowedOriginPatterns []string `json:"allowedOriginPatterns"`
	AllowedMethods        []string `json:"allowedMethods"`
	AllowedHeaders        []string `json:"allowedHeaders"`
	ExposedHeaders        []string `json:"exposedHeaders"`
	AllowCredentials      *bool    `json:"allowCredentials"`
	AllowPrivateNetwork   *bool    `json:"allowPrivateNetwork"`
	MaxAge                *int64   `json:"maxAge"`
}

// Config is the dump's configuration as a Route carries it.
func (c *MVCCors) Config() *Cors {
	if c == nil {
		return nil
	}
	return &Cors{
		AllowedOrigins: c.AllowedOrigins, AllowedOriginPatterns: c.AllowedOriginPatterns, AllowedMethods: c.AllowedMethods,
		AllowedHeaders: c.AllowedHeaders, ExposedHeaders: c.ExposedHeaders, AllowCredentials: c.AllowCredentials,
		AllowPrivateNetwork: c.AllowPrivateNetwork, MaxAge: c.MaxAge,
	}
}

// MVCMethodValidation is the method validation of one handler method.
type MVCMethodValidation struct {
	// Mode is "aop" when the controller is @Validated (directly or
	// through an interface) and proxied by the
	// MethodValidationPostProcessor, "builtin" for Spring MVC's own
	// method validation, "none" otherwise.
	Mode        string                `json:"mode"`
	Parameters  []MVCValidatedParam   `json:"parameters"`
	ReturnValue *MVCValidatedReturned `json:"returnValue"`
}

// MVCValidatedParam is one parameter's ParameterDescriptor.
type MVCValidatedParam struct {
	Index       int              `json:"index"`
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	Cascaded    bool             `json:"cascaded"`
	Constraints []ConstraintInfo `json:"constraints"`
}

// MVCValidatedReturned is the ReturnValueDescriptor.
type MVCValidatedReturned struct {
	Cascaded    bool             `json:"cascaded"`
	Constraints []ConstraintInfo `json:"constraints"`
}

// MVCStatus is a @ResponseStatus.
type MVCStatus struct {
	Code   int    `json:"code"`
	Reason string `json:"reason"`
}

// MVCParameter is one handler method parameter.
type MVCParameter struct {
	Name string `json:"name"`
	// Type is the generic type; QualifiedType is
	// ClassUtils.getQualifiedName of the raw type; TypeDescriptor is
	// TypeDescriptor.toString() and NestedTypeDescriptor the same for
	// the type argument of an Optional.
	Type                 string          `json:"type"`
	QualifiedType        string          `json:"qualifiedType"`
	TypeDescriptor       string          `json:"typeDescriptor"`
	NestedTypeDescriptor *string         `json:"nestedTypeDescriptor"`
	Annotations          []MVCAnnotation `json:"annotations"`
}

// MVCAnnotation is an annotation with its attribute values.
type MVCAnnotation struct {
	Type       string         `json:"type"`
	Attributes map[string]any `json:"attributes"`
}

// Annotation returns the parameter's annotation of a type, or nil.
func (p *MVCParameter) Annotation(class string) *MVCAnnotation {
	for i := range p.Annotations {
		if p.Annotations[i].Type == class {
			return &p.Annotations[i]
		}
	}
	return nil
}

// String returns a String attribute, "" when absent.
func (a *MVCAnnotation) String(name string) string {
	s, _ := a.Attributes[name].(string)
	return s
}

// Bool returns a boolean attribute.
func (a *MVCAnnotation) Bool(name string) bool {
	b, _ := a.Attributes[name].(bool)
	return b
}

// DefaultNone is ValueConstants.DEFAULT_NONE: the defaultValue of an
// annotation that gives none.
const DefaultNone = "\n\t\t\n\t\t\n\n\t\t\t\t\n"

// MVCHandler is one @ExceptionHandler method.
type MVCHandler struct {
	Method     string   `json:"method"`
	Exceptions []string `json:"exceptions"`
	// Parameters are the method's generic parameter types.
	Parameters     []string   `json:"parameters"`
	ResponseStatus *MVCStatus `json:"responseStatus"`
	Returns        string     `json:"returns"`
	// ResponseBody is as on MVCRoute, for the class the handler is
	// declared in (the controller or the advice).
	ResponseBody *bool `json:"responseBody"`
}

// MVCAdvice is one @ControllerAdvice bean.
type MVCAdvice struct {
	Class              string       `json:"class"`
	Order              int          `json:"order"`
	BasePackages       []string     `json:"basePackages"`
	BasePackageClasses []string     `json:"basePackageClasses"`
	AssignableTypes    []string     `json:"assignableTypes"`
	Annotations        []string     `json:"annotations"`
	Handlers           []MVCHandler `json:"handlers"`
}

// Packages are the packages the advice selects: basePackages and the
// packages of basePackageClasses.
func (a *MVCAdvice) Packages() []string {
	out := append([]string{}, a.BasePackages...)
	for _, c := range a.BasePackageClasses {
		if i := strings.LastIndexByte(c, '.'); i >= 0 {
			out = append(out, c[:i])
		}
	}
	return out
}

func loadDump(path string, into any, format *int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := stdjson.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if *format != 1 {
		return fmt.Errorf("%s: witness dump format %d is not supported (want 1)", path, *format)
	}
	return nil
}

// LoadMVCDump reads a dump file.
func LoadMVCDump(path string) (*MVCDump, error) {
	d := &MVCDump{}
	return d, loadDump(path, d, &d.Format)
}

// LoadValidationDump reads a dump file.
func LoadValidationDump(path string) (*ValidationDump, error) {
	d := &ValidationDump{}
	return d, loadDump(path, d, &d.Format)
}

// ---- what Spring does with a return value that is not a body

const (
	responseBodyAnnotation = "org.springframework.web.bind.annotation.ResponseBody"
	restControllerAnnot    = "org.springframework.web.bind.annotation.RestController"
	restAdviceAnnot        = "org.springframework.web.bind.annotation.RestControllerAdvice"
)

// entityReturns are the return types Spring's HttpEntityMethodProcessor
// writes (and the pack's writers cope with) without @ResponseBody.
var entityReturns = map[string]bool{
	"org.springframework.http.ResponseEntity": true,
	"org.springframework.http.HttpEntity":     true,
	"org.springframework.http.ProblemDetail":  true,
}

// asyncReturns are the return types with which Spring starts
// asynchronous handling: the request thread returns, and the response
// is written when the result is there. Not implemented, whatever
// @ResponseBody says.
var asyncReturns = map[string]bool{
	"java.util.concurrent.Callable":                                               true,
	"java.util.concurrent.CompletableFuture":                                      true,
	"java.util.concurrent.CompletionStage":                                        true,
	"java.util.concurrent.Future":                                                 true,
	"org.springframework.web.context.request.async.DeferredResult":                true,
	"org.springframework.web.context.request.async.WebAsyncTask":                  true,
	"org.springframework.util.concurrent.ListenableFuture":                        true,
	"org.springframework.web.servlet.mvc.method.annotation.ResponseBodyEmitter":   true,
	"org.springframework.web.servlet.mvc.method.annotation.SseEmitter":            true,
	"org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody": true,
	"reactor.core.publisher.Mono":                                                 true,
	"reactor.core.publisher.Flux":                                                 true,
	"org.reactivestreams.Publisher":                                               true,
	"kotlin.coroutines.Continuation":                                              true,
}

// returnRefusal decides whether the pack can honour a handler method's
// return value. Without @ResponseBody (on the method or its class)
// Spring does not write a String as a body: it resolves it as a view
// name (and any other object as a model attribute), and with a Boot
// application's default view resolver that is a forward or a redirect
// ("redirect:/x" answers 302) or a 404 from the static resource
// handler. This pack does not implement view resolution, so such a
// method is refused by name and its operation stays on Java: the
// message names the method.
//
// A void method with neither @ResponseBody nor @ResponseStatus nor a
// response parameter gets the default view name too.
func returnRefusal(method, returns string, parameters []string, status *MVCStatus, body *bool, classAnnotations []string) error {
	rawType := returns
	if i := strings.IndexByte(rawType, '<'); i >= 0 {
		rawType = rawType[:i]
	}
	if asyncReturns[rawType] {
		return fmt.Errorf("web: not implemented: asynchronous handling: %s returns %s", method, returns)
	}
	writes := false
	if body != nil {
		writes = *body
	} else {
		// A dump from before the field: only what the class says.
		for _, a := range classAnnotations {
			writes = writes || a == responseBodyAnnotation || a == restControllerAnnot || a == restAdviceAnnot
		}
	}
	if writes {
		return nil
	}
	raw := returns
	if i := strings.IndexByte(raw, '<'); i >= 0 {
		raw = raw[:i]
	}
	if entityReturns[raw] {
		return nil
	}
	if raw == "void" {
		if status != nil {
			return nil
		}
		for _, p := range parameters {
			if p == "jakarta.servlet.http.HttpServletResponse" || p == "javax.servlet.http.HttpServletResponse" || p == "jakarta.servlet.ServletResponse" {
				return nil
			}
		}
	}
	return fmt.Errorf("web: not implemented: view resolution: %s returns %s without @ResponseBody, which Spring resolves as a view name or a model attribute", method, returns)
}

// ReturnRefusal is the error that refuses this mapping, or nil when
// the pack can write what the method returns. The generator calls it
// before it registers a converted handler; an operation it refuses
// stays on Java.
func (r *MVCRoute) ReturnRefusal(d *MVCDump) error {
	var annotations []string
	if d != nil {
		annotations = d.ControllerTypes[r.Controller].Annotations
	}
	var params []string
	for i := range r.Parameters {
		params = append(params, r.Parameters[i].QualifiedType)
	}
	return returnRefusal(r.Method, r.Returns, params, r.ResponseStatus, r.ResponseBody, annotations)
}

// ReturnRefusal is the error that refuses this exception handler
// method. class is the controller or advice class that declares it;
// annotations are that class's annotation types (a controller's are in
// MVCDump.ControllerTypes; an advice's handler records responseBody).
func (h *MVCHandler) ReturnRefusal(class string, annotations []string) error {
	return returnRefusal(h.Method, h.Returns, h.Parameters, h.ResponseStatus, h.ResponseBody, annotations)
}

// ReturnRefusal is the error that refuses the advice bean: the first
// of its handlers whose return value is not written as a body. Advice
// applies to every operation of the controllers it selects, so an
// advice method the pack cannot honour fails registration, naming the
// method, rather than being left out.
func (a *MVCAdvice) ReturnRefusal() error {
	for i := range a.Handlers {
		if err := a.Handlers[i].ReturnRefusal(a.Class, nil); err != nil {
			return err
		}
	}
	return nil
}

// ReturnRefusals is the controller class's @ExceptionHandler methods'
// refusals: the controller's operations stay on Java.
func (d *MVCDump) ControllerReturnRefusal(class string) error {
	for i := range d.Controllers[class] {
		if err := d.Controllers[class][i].ReturnRefusal(class, d.ControllerTypes[class].Annotations); err != nil {
			return err
		}
	}
	return nil
}
