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
