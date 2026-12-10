// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package webjava binds rt/web to the Java runtime (rt/java) and to
// servlet filters written against rt/security's servlet interfaces.
// rt/web itself imports neither; a generated service wires them here.
package webjava

import (
	"context"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
)

// Java is the web.Java of rt/java: its throwables, its threads, and
// the JDK exceptions Spring MVC raises.
func Java() *web.Java {
	return &web.Java{
		Throwable: func(v any) (class, message string, cause any, ok bool) {
			t := java.Caught(v)
			if t == nil {
				return "", "", nil, false
			}
			var c any
			if inner := t.GetCause(); inner != nil {
				c = inner
			}
			return java.GetClass(t).GetName(), t.GetMessage(), c, true
		},
		New: func(class, message string) any {
			switch class {
			case "java.lang.IllegalStateException":
				return java.NewIllegalStateException(message)
			case "java.lang.IllegalArgumentException":
				return java.NewIllegalArgumentException(message)
			}
			return nil
		},
		NewThread: func(ctx context.Context) any { return java.NewThread(ctx, "http-nio-exec") },
	}
}

// request and response make rt/web's servlet objects satisfy
// rt/security's interfaces: the two methods whose results are
// interfaces of that package need the conversion Go does not do by
// itself; every other method is rt/web's own.
type request struct{ *web.ServletRequest }

func (r request) GetSession(create bool) security.HttpSession {
	if s := r.ServletRequest.GetSession(create); s != nil {
		return s
	}
	return nil
}

type response struct{ *web.ServletResponse }

func (r response) GetWriter() security.PrintWriter { return r.ServletResponse.GetWriter() }

var (
	_ security.HttpServletRequest  = request{}
	_ security.HttpServletResponse = response{}
)

// Request and Response give a handler the servlet objects as
// rt/security's interfaces, for translated code that takes an
// HttpServletRequest or HttpServletResponse parameter.
func Request(c *web.Ctx) security.HttpServletRequest {
	req, _ := c.Servlet()
	return request{req}
}

func Response(c *web.Ctx) security.HttpServletResponse {
	_, res := c.Servlet()
	return response{res}
}

// Hook runs servlet filters in front of rt/web's dispatcher, in order:
// springSecurityFilterChain first, then the application's Filter beans,
// as Boot registers them. The request and response the last filter
// passes on reach the dispatcher.
func Hook(filters ...security.Filter) web.FilterHook {
	return func(th any, rq *web.ServletRequest, rs *web.ServletResponse, next func(request, response any)) {
		thread := th.(*java.Thread)
		var run func(i int, q security.HttpServletRequest, s security.HttpServletResponse)
		run = func(i int, q security.HttpServletRequest, s security.HttpServletResponse) {
			if i == len(filters) {
				next(q, s)
				return
			}
			filters[i].DoFilter(thread, q, s, security.FilterChainFunc(func(_ *java.Thread, q security.HttpServletRequest, s security.HttpServletResponse) {
				run(i+1, q, s)
			}))
		}
		run(0, request{rq}, response{rs})
	}
}

// ---- what model templates need of rt/java

// RequestURL is HttpServletRequest.getRequestURL(): a StringBuffer.
func RequestURL(request security.HttpServletRequest) *java.StringBuilder {
	return java.NewStringBuilderString(web.RequestURL(request))
}

// FieldErrors is BindingResult.getFieldErrors(): a java.util.List.
func FieldErrors(r *web.BindingResult) java.List {
	list := java.NewArrayList()
	for _, e := range r.GetFieldErrors() {
		list.Add(e)
	}
	return list
}

// SpringException is one of Spring MVC's own exceptions as translated
// code sees it: a Java throwable with the class Spring raises, around
// rt/web's value. Exception handlers declared for Exception or
// Throwable are handed these.
type SpringException struct {
	java.Exception
	class *java.Class
	// Of is rt/web's exception.
	Of web.Exception
}

func (e *SpringException) Class_() *java.Class { return e.class }

// MethodArgumentNotValidException is
// org.springframework.web.bind.MethodArgumentNotValidException.
type MethodArgumentNotValidException struct{ SpringException }

// GetBindingResult is getBindingResult().
func (e *MethodArgumentNotValidException) GetBindingResult() *web.BindingResult {
	return e.Of.(*web.MethodArgumentNotValidException).GetBindingResult()
}

func spring(target *SpringException, self any, of web.Exception) {
	target.SetSelf(self)
	target.InitM(of.GetMessage())
	target.class = java.JDKClass(of.JavaClass())
	target.Of = of
	if cause, ok := of.GetCause().(java.Throwable); ok {
		target.InitCause(cause)
	}
}

// Throwable is the Java throwable of a value rt/web hands an exception
// handler: an application or JDK throwable as it is, one of rt/web's
// own exceptions wrapped. It returns nil for anything else.
func Throwable(ex any) java.Throwable {
	switch x := ex.(type) {
	case java.Throwable:
		return x
	case *web.MethodArgumentNotValidException:
		e := &MethodArgumentNotValidException{}
		spring(&e.SpringException, e, x)
		return e
	case web.Exception:
		e := &SpringException{}
		spring(e, e, x)
		return e
	}
	return nil
}
