// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package webtest is the test support of rt/web: an adapter that does
// at run time, from the witness's dump, what the generator does at
// build time (README.md of rt/web, "For the generator"), so that the
// pack's tests register an application's mappings the way generated
// code does. Its subpackage recorder is the recorder application
// written by hand in the shape the translator emits.
//
// It is not part of a generated module.
package webtest

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/web"
)

// Method is a translated handler method: its bound arguments in, its
// Java return value out.
type Method func(c *web.Ctx, a []any) any

// Handler is a translated @ExceptionHandler method, given the exception
// its declared type matched.
type Handler func(c *web.Ctx, ex any) any

// World is the application around the dump: the translated methods and
// what the generator knows about the application's types.
type World struct {
	JDK *json.JDK
	// Type returns the JSON descriptor of a generic type name, or nil
	// when the witness did not describe it.
	Type func(java string) *json.Type
	// Validators are keyed by class name; ValidatorArgs is what built
	// them, for the constraints on handler method parameters.
	Validators    map[string]*web.Validator
	ValidatorArgs *web.ValidatorArgs
	// Enums are the constants of each enum class by name.
	Enums map[string]map[string]any
	// Arrays build a Java array of the named element type.
	Arrays map[string]func(elems []any) any
	// Methods and Handlers are keyed by class and method name:
	// "recorder.web.BindController.pathInt".
	Methods  map[string]Method
	Handlers map[string]Handler
	// InstanceOf is the Java runtime's instanceof for application and
	// JDK throwables; this package's own exceptions are tested first.
	InstanceOf func(ex any, class string) bool
	// Refused collects the mappings left on Java, with the reason.
	Refused map[string]error
}

// Key is the class and method name of a Method.toGenericString().
func Key(generic string) string {
	head, _, _ := strings.Cut(generic, "(")
	return head[strings.LastIndexByte(head, ' ')+1:]
}

func norm(java string) string { return strings.ReplaceAll(java, " ", "") }

func typeArg(generic string) string {
	i := strings.IndexByte(generic, '<')
	if i < 0 || !strings.HasSuffix(generic, ">") {
		return ""
	}
	return strings.TrimSpace(generic[i+1 : len(generic)-1])
}

func raw(generic string) string {
	if i := strings.IndexByte(generic, '<'); i >= 0 {
		return generic[:i]
	}
	return generic
}

func (w *World) instanceOf(ex any, class string) bool {
	return web.InstanceOf(ex, class) || (w.InstanceOf != nil && w.InstanceOf(ex, class))
}

// handlers turns @ExceptionHandler methods into entries, one per
// mapped exception type, the type farthest from Throwable first.
func (w *World) handlers(d *web.MVCDump, in []web.MVCHandler) []*web.ExceptionHandler {
	return w.handlersOf(d, in)
}

func (w *World) handlersOf(d *web.MVCDump, in []web.MVCHandler) []*web.ExceptionHandler {
	type entry struct {
		depth int
		h     *web.ExceptionHandler
	}
	var entries []entry
	for i := range in {
		h := &in[i]
		impl := w.Handlers[Key(h.Method)]
		if impl == nil {
			panic("webtest: no implementation of " + h.Method)
		}
		write, err := w.writer(h.Returns)
		if err != nil {
			panic(fmt.Sprintf("webtest: %s: %v", h.Method, err))
		}
		for _, class := range h.Exceptions {
			class := class
			entries = append(entries, entry{len(d.ExceptionTypes[class]), &web.ExceptionHandler{
				Matches: func(ex any) bool { return w.instanceOf(ex, class) },
				Handle: func(c *web.Ctx, x *web.Raised) {
					v := impl(c, x.Matched)
					if h.ResponseStatus != nil {
						c.ResponseStatus(h.ResponseStatus.Code, h.ResponseStatus.Reason)
					}
					write(c, v)
				},
			}})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].depth > entries[j].depth })
	out := make([]*web.ExceptionHandler, len(entries))
	for i, e := range entries {
		out[i] = e.h
	}
	return out
}

// Advice is AdviceChecked for a dump known to have nothing to refuse; it
// panics with the refusal otherwise.
func (w *World) Advice(d *web.MVCDump) []*web.Advice {
	out, err := w.AdviceChecked(d)
	if err != nil {
		panic(err)
	}
	return out
}

// AdviceChecked builds the application's @ControllerAdvice beans. An
// advice method whose return value is not written as a body (Spring
// resolves a String as a view name) cannot be honoured, and advice
// reaches every operation of the controllers it selects: registration
// fails, naming the method.
func (w *World) AdviceChecked(d *web.MVCDump) ([]*web.Advice, error) {
	var out []*web.Advice
	for i := range d.Advice {
		a := &d.Advice[i]
		if a.Handlers == nil {
			// One of Spring's own (ProblemDetailsExceptionHandler), which
			// web.Config.ProblemDetails stands for.
			continue
		}
		if err := a.ReturnRefusal(); err != nil {
			return nil, fmt.Errorf("advice %s: %w", a.Class, err)
		}
		out = append(out, &web.Advice{
			Class: a.Class, Order: a.Order, BasePackages: a.Packages(),
			AssignableTypes: a.AssignableTypes, Annotations: a.Annotations,
			Handlers: w.handlers(d, a.Handlers),
		})
	}
	return out, nil
}

// Register registers every mapping of the dump. A mapping the pack
// cannot convert is registered without a handler and noted in Refused.
func (w *World) Register(app *web.App, d *web.MVCDump) {
	if w.Refused == nil {
		w.Refused = map[string]error{}
	}
	controllers := map[string]*web.Controller{}
	refusedController := map[string]error{}
	for class, hs := range d.Controllers {
		types := d.ControllerTypes[class]
		ctl := &web.Controller{Class: class, Assignable: types.Assignable, Annotations: types.Annotations}
		// A controller's own @ExceptionHandler that cannot be honoured
		// is reachable from every operation of the controller: they all
		// stay on Java.
		if err := d.ControllerReturnRefusal(class); err != nil {
			refusedController[class] = err
		} else {
			ctl.Handlers = w.handlers(d, hs)
		}
		controllers[class] = ctl
	}
	for i := range d.Routes {
		r := &d.Routes[i]
		route := &web.Route{
			Method: r.Method, Controller: controllers[r.Controller],
			Methods: r.Methods, Paths: r.Paths, Params: r.Params, Headers: r.Headers,
			Consumes: r.Consumes, Produces: r.Produces, Cors: r.Cors.Config(),
			Returns: r.Returns,
		}
		for j := range r.Parameters {
			// What may read the body through a converter: @RequestBody and
			// @RequestPart, and the entity types. One such parameter names
			// its type for the witness's facts; several, or any other
			// reader, leave the type unknown (web.BodyAny).
			if p := r.Parameters[j]; p.Annotation(requestBody) != nil || p.Annotation("org.springframework.web.bind.annotation.RequestPart") != nil || bodyEntities[raw(p.Type)] {
				if route.BodyType == "" && p.Annotation(requestBody) != nil {
					route.BodyType = p.Type
				} else {
					route.BodyType = web.BodyAny
				}
			}
			if a := r.Parameters[j].Annotation(requestBody); a != nil && (!a.Bool("required") || raw(r.Parameters[j].Type) == "java.util.Optional") {
				route.BodyOptional = true
			}
		}
		var handler func(c *web.Ctx)
		err := r.ReturnRefusal(d)
		if err == nil {
			err = refusedController[r.Controller]
		}
		if err == nil {
			handler, err = w.handler(r)
		}
		if err != nil {
			w.Refused[Key(r.Method)] = err
			handler = nil
		}
		route.Handler = handler
		// A mapping that produces or consumes XML is registered without
		// its handler and refused by name: Spring's choice among
		// mappings needs it.
		if err := app.Register(route); err != nil {
			w.Refused[Key(r.Method)] = err
		}
	}
}

const (
	bindPkg       = "org.springframework.web.bind.annotation."
	requestBody   = bindPkg + "RequestBody"
	pathVariable  = bindPkg + "PathVariable"
	requestParam  = bindPkg + "RequestParam"
	requestHeader = bindPkg + "RequestHeader"
	cookieValue   = bindPkg + "CookieValue"
	dateTimeFmt   = "org.springframework.format.annotation.DateTimeFormat"
	valid         = "jakarta.validation.Valid"
	validated     = "org.springframework.validation.annotation.Validated"
)

// handler is the adapter the generator emits for one mapping: bind the
// arguments, call the method, apply @ResponseStatus, write the result.
func (w *World) handler(r *web.MVCRoute) (h func(c *web.Ctx), err error) {
	defer func() {
		// A converter or descriptor the pack refuses by name.
		if p := recover(); p != nil {
			e, ok := p.(error)
			if !ok {
				panic(p)
			}
			h, err = nil, e
		}
	}()
	impl := w.Methods[Key(r.Method)]
	if impl == nil {
		panic("webtest: no implementation of " + r.Method)
	}
	args := make([]func(c *web.Ctx) any, len(r.Parameters))
	for i := range r.Parameters {
		if args[i], err = w.argument(i, &r.Parameters[i]); err != nil {
			return nil, err
		}
	}
	write, err := w.writer(r.Returns)
	if err != nil {
		return nil, err
	}
	// The constraints on the parameters themselves, which the
	// method-validation proxy checks once every argument is bound.
	key := Key(r.Method)
	validation, err := web.BuildMethodValidation(key[strings.LastIndexByte(key, '.')+1:], r.MethodValidation, w.ValidatorArgs)
	if err != nil {
		return nil, err
	}
	return func(c *web.Ctx) {
		a := make([]any, len(args))
		for i, bind := range args {
			a[i] = bind(c)
		}
		if validation != nil {
			validation.Check(c, a)
		}
		v := impl(c, a)
		if r.ResponseStatus != nil {
			c.ResponseStatus(r.ResponseStatus.Code, r.ResponseStatus.Reason)
		}
		write(c, v)
	}, nil
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (w *World) argument(index int, p *web.MVCParameter) (func(c *web.Ctx) any, error) {
	if a := p.Annotation(requestBody); a != nil {
		return w.body(index, p, a)
	}
	type binder func(c *web.Ctx, p *web.Param, conv *web.Converter) any
	var bind binder
	var ann *web.MVCAnnotation
	for class, b := range map[string]binder{
		pathVariable: web.PathVariable, requestParam: web.RequestParam, requestHeader: web.RequestHeader, cookieValue: web.CookieValue,
	} {
		if a := p.Annotation(class); a != nil {
			bind, ann = b, a
		}
	}
	if ann == nil {
		if p.Type == "jakarta.servlet.http.HttpServletRequest" {
			return func(c *web.Ctx) any {
				if in := c.ServletIn(); in != nil {
					return in
				}
				req, _ := c.Servlet()
				return req
			}, nil
		}
		if p.Type == "jakarta.servlet.http.HttpServletResponse" {
			return func(c *web.Ctx) any {
				if out := c.ServletOut(); out != nil {
					return out
				}
				_, res := c.Servlet()
				return res
			}, nil
		}
		if p.Type == "org.springframework.web.util.UriComponentsBuilder" {
			// The builder Spring passes is for the servlet mapping: the
			// mirror takes the request's base URL.
			return func(c *web.Ctx) any {
				req, _ := c.Servlet()
				base := req.GetScheme() + "://" + req.GetServerName()
				if port := req.GetServerPort(); port != 80 && port != 443 {
					base += fmt.Sprintf(":%d", port)
				}
				return base
			}, nil
		}
		return nil, fmt.Errorf("web: not implemented: a parameter of type %s without a binding annotation", p.Type)
	}
	name := ann.String("name")
	if name == "" {
		name = ann.String("value")
	}
	param := &web.Param{Name: name, Required: ann.Bool("required"), Type: p.QualifiedType, Descriptor: p.TypeDescriptor}
	if name == "" {
		param.Name = p.Name
	}
	if dv, ok := ann.Attributes["defaultValue"].(string); ok && dv != web.DefaultNone {
		param.Default = &dv
	}
	generic := norm(p.Type)
	if ann.Type == requestParam && raw(generic) == "java.util.Map" {
		return func(c *web.Ctx) any {
			m := w.JDK.NewMap("java.util.LinkedHashMap")
			for _, kv := range web.ParamMap(c) {
				w.JDK.Put(m, kv[0], kv[1])
			}
			return m
		}, nil
	}
	if p.NestedTypeDescriptor != nil {
		param.Descriptor = *p.NestedTypeDescriptor
	}
	conv, wrap, err := w.converter(generic, p)
	if err != nil {
		return nil, err
	}
	return func(c *web.Ctx) any { return wrap(bind(c, param, conv)) }, nil
}

func same(v any) any { return v }

var scalars = map[string]*web.Converter{
	"java.lang.String": web.String,
	"int":              web.Int, "java.lang.Integer": web.IntBox,
	"long": web.Long, "java.lang.Long": web.LongBox,
	"short": web.Short, "java.lang.Short": web.ShortBox,
	"byte": web.Byte, "java.lang.Byte": web.ByteBox,
	"double": web.Double, "java.lang.Double": web.DoubleBox,
	"float": web.Float, "java.lang.Float": web.FloatBox,
	"boolean": web.Bool, "java.lang.Boolean": web.BoolBox,
}

var temporals = map[string]json.Kind{
	"java.time.LocalDate": json.KindLocalDate, "java.time.LocalTime": json.KindLocalTime,
	"java.time.LocalDateTime": json.KindLocalDateTime, "java.time.Instant": json.KindInstant,
}

// converter is the conversion to a parameter's type, and the wrapping
// of its result in the Java value the method takes.
func (w *World) converter(generic string, p *web.MVCParameter) (*web.Converter, func(any) any, error) {
	if conv, ok := scalars[generic]; ok {
		return conv, same, nil
	}
	switch generic {
	case "java.math.BigDecimal":
		return web.BigDecimal(w.JDK), same, nil
	case "java.math.BigInteger":
		return web.BigInteger(w.JDK), same, nil
	case "java.util.UUID":
		return web.UUID(w.JDK), same, nil
	}
	if constants, ok := w.Enums[generic]; ok {
		return web.Enum(constants), same, nil
	}
	if kind, ok := temporals[generic]; ok {
		var format *web.DateFormat
		if a := p.Annotation(dateTimeFmt); a != nil {
			format = &web.DateFormat{Pattern: a.String("pattern")}
			if iso := a.String("iso"); iso != "NONE" {
				format.ISO = iso
			}
			if format.Pattern == "" && format.ISO == "" {
				return nil, nil, fmt.Errorf("web: not implemented: @DateTimeFormat by style")
			}
		}
		// Temporal panics on a format the pack refuses; handler recovers it.
		return web.Temporal(w.JDK, kind, format), same, nil
	}
	if elem, ok := strings.CutSuffix(generic, "[]"); ok {
		conv, _, err := w.converter(elem, p)
		if err != nil {
			return nil, nil, err
		}
		build := w.Arrays[elem]
		if build == nil {
			return nil, nil, fmt.Errorf("web: no array builder for %s[]", elem)
		}
		return web.ArrayOf(conv, build), same, nil
	}
	switch raw(generic) {
	case "java.util.List", "java.util.Collection":
		conv, _, err := w.converter(typeArg(generic), p)
		if err != nil {
			return nil, nil, err
		}
		return web.ListOf(conv), func(v any) any {
			elems, ok := v.([]any)
			if !ok {
				return v
			}
			list := w.JDK.NewCollection("java.util.ArrayList")
			for _, e := range elems {
				w.JDK.Add(list, e)
			}
			return list
		}, nil
	case "java.util.Optional":
		conv, _, err := w.converter(typeArg(generic), p)
		if err != nil {
			return nil, nil, err
		}
		return web.Optional(conv), func(v any) any { return w.JDK.NewOptional(v, v != nil) }, nil
	}
	return nil, nil, fmt.Errorf("web: not implemented: conversion of a request value to %s", generic)
}

func (w *World) body(index int, p *web.MVCParameter, a *web.MVCAnnotation) (func(c *web.Ctx) any, error) {
	arg := &web.BodyArg{Required: a.Bool("required"), Index: index}
	generic := norm(p.Type)
	optional := raw(generic) == "java.util.Optional"
	if optional {
		generic = typeArg(generic)
		arg.Required = false
	}
	if generic != "java.lang.String" {
		arg.Type = w.Type(generic)
		if arg.Type == nil {
			return nil, fmt.Errorf("web: the witness does not describe the body type %s", generic)
		}
		if arg.Type.Unreadable != nil {
			return nil, arg.Type.Unreadable
		}
	}
	if p.Annotation(valid) != nil || p.Annotation(validated) != nil {
		class := raw(generic)
		arg.Valid = w.Validators[class]
		if arg.Valid == nil {
			return nil, fmt.Errorf("web: no validator for %s", class)
		}
		arg.Name = lowerFirst(class[strings.LastIndexAny(class, ".$")+1:])
	}
	return func(c *web.Ctx) any {
		v := web.RequestBody(c, arg)
		switch {
		case optional:
			return w.JDK.NewOptional(v, v != nil)
		case arg.Type == nil && v == nil:
			return web.NullString
		}
		return v
	}, nil
}

const entity = "org.springframework.http.ResponseEntity"

// writer is how a method's return value reaches the response.
func (w *World) writer(returns string) (func(c *web.Ctx, v any), error) {
	generic := norm(returns)
	describe := func(java string) (*json.Type, error) {
		t := w.Type(java)
		if t != nil && t.Unwritable != nil {
			return nil, t.Unwritable
		}
		return t, nil
	}
	switch {
	case generic == "void":
		return func(*web.Ctx, any) {}, nil
	case generic == "java.lang.String":
		return func(c *web.Ctx, v any) { c.Text(v.(string)) }, nil
	case generic == "org.springframework.http.ProblemDetail":
		return func(c *web.Ctx, v any) {
			p, _ := v.(*web.ProblemDetail)
			c.Problem(p)
		}, nil
	case raw(generic) == entity:
		// The body type is the type argument; unknown ones (a wildcard,
		// Void, String) are written by their runtime class.
		t, err := describe(typeArg(generic))
		if err != nil {
			return nil, err
		}
		return func(c *web.Ctx, v any) {
			e, _ := v.(*web.ResponseEntity)
			c.Entity(e, t)
		}, nil
	}
	t, err := describe(generic)
	if err != nil {
		return nil, err
	}
	return func(c *web.Ctx, v any) { c.Body(t, v) }, nil
}

// bodyEntities are the parameter types Spring fills by reading the body
// through the converters.
var bodyEntities = map[string]bool{
	"org.springframework.http.HttpEntity":    true,
	"org.springframework.http.RequestEntity": true,
}
